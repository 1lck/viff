//go:build linux

package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"viff/internal/domain"
)

// maxInotifyDirs caps how many directories one repository watch registers so a
// giant monorepo cannot exhaust fs.inotify.max_user_watches for the whole
// desktop session. Exceeding the cap falls back cleanly to bounded polling.
const maxInotifyDirs = 8192

const inotifyMask = unix.IN_ATTRIB |
	unix.IN_CLOSE_WRITE |
	unix.IN_CREATE |
	unix.IN_DELETE |
	unix.IN_DELETE_SELF |
	unix.IN_MODIFY |
	unix.IN_MOVE_SELF |
	unix.IN_MOVED_FROM |
	unix.IN_MOVED_TO

type linuxWatch struct {
	repo     domain.Repo
	fd       int
	wakeR    int
	wakeW    int
	debounce *debouncer
	changed  func(meta, overflow bool)

	mu             sync.Mutex
	wdPaths        map[int]string
	pathWDs        map[string]int
	backup         *pollWatcher
	backupWorktree bool

	closing atomic.Bool
	wg      sync.WaitGroup
	once    sync.Once
}

// Watch reports changes in the working tree and Git directories of repo using
// Linux inotify, coalescing bursts before waking the workspace. If inotify is
// unavailable or the directory tree exceeds maxInotifyDirs / kernel watch
// limits, Watch falls back to bounded polling.
func Watch(repo domain.Repo, changed func(meta, overflow bool)) (Watcher, error) {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return startPolling(repo, 5*time.Second, 6, changed), err
	}
	var pipeFDs [2]int
	if err := unix.Pipe2(pipeFDs[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		_ = unix.Close(fd)
		return startPolling(repo, 5*time.Second, 6, changed), err
	}

	resolved := repo
	if real, err := filepath.EvalSymlinks(repo.Root); err == nil {
		resolved.Root = real
	}
	if real, err := filepath.EvalSymlinks(repo.MetaDir); err == nil && repo.MetaDir != "" {
		resolved.MetaDir = real
	}
	if real, err := filepath.EvalSymlinks(repo.CommonDir); err == nil && repo.CommonDir != "" {
		resolved.CommonDir = real
	}

	w := &linuxWatch{
		repo:     resolved,
		fd:       fd,
		wakeR:    pipeFDs[0],
		wakeW:    pipeFDs[1],
		debounce: newDebouncer(250*time.Millisecond, changed),
		changed:  changed,
		wdPaths:  make(map[int]string),
		pathWDs:  make(map[string]int),
	}

	for _, r := range uniqueWatchRoots(resolved, false) {
		if err := w.addTree(r); err != nil {
			w.debounce.close()
			_ = unix.Close(w.fd)
			_ = unix.Close(w.wakeR)
			_ = unix.Close(w.wakeW)
			return startPolling(repo, 5*time.Second, 6, changed), err
		}
	}

	w.backup = startPolling(resolved, 30*time.Second, 0, changed)
	w.wg.Add(1)
	go w.loop()
	return w, nil
}

func (w *linuxWatch) skipDir(dir string) bool {
	p := filepath.ToSlash(dir)
	for _, meta := range []string{w.repo.MetaDir, w.repo.CommonDir} {
		if meta == "" {
			continue
		}
		m := filepath.ToSlash(meta)
		if strings.HasPrefix(p, m+"/") {
			rel := strings.TrimPrefix(p, m+"/")
			if rel == "objects" || strings.HasPrefix(rel, "objects/") ||
				rel == "lfs" || strings.HasPrefix(rel, "lfs/") ||
				rel == "logs" || strings.HasPrefix(rel, "logs/") {
				return true
			}
		}
	}
	return false
}

func (w *linuxWatch) addTree(root string) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if w.closing.Load() {
			return filepath.SkipAll
		}
		if err != nil {
			if p == root {
				return err
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if w.skipDir(p) {
			return filepath.SkipDir
		}
		return w.addDir(p)
	})
}

func (w *linuxWatch) addDir(dir string) error {
	dir = filepath.Clean(dir)
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.pathWDs[dir]; ok {
		return nil
	}
	if len(w.pathWDs) >= maxInotifyDirs {
		return errors.New("inotify directory budget exceeded; polling")
	}
	wd, err := unix.InotifyAddWatch(w.fd, dir, inotifyMask)
	if err != nil {
		return err
	}
	if old, ok := w.wdPaths[wd]; ok && old != dir {
		delete(w.pathWDs, old)
	}
	w.wdPaths[wd] = dir
	w.pathWDs[dir] = wd
	return nil
}

// unwatchTree removes watches for dir and any watched descendants when a
// directory is moved away, keeping wdPaths and pathWDs consistent if dir is
// later recreated or moved outside the repository.
func (w *linuxWatch) unwatchTree(dir string) {
	dir = filepath.Clean(dir)
	prefix := dir + string(filepath.Separator)
	var toRemove []int
	w.mu.Lock()
	for p, wd := range w.pathWDs {
		if p == dir || strings.HasPrefix(p, prefix) {
			delete(w.pathWDs, p)
			delete(w.wdPaths, wd)
			toRemove = append(toRemove, wd)
		}
	}
	w.mu.Unlock()
	for _, wd := range toRemove {
		_, _ = unix.InotifyRmWatch(w.fd, uint32(wd))
	}
}

func (w *linuxWatch) removeWD(wd int) {
	w.mu.Lock()
	if p, ok := w.wdPaths[wd]; ok {
		delete(w.wdPaths, wd)
		delete(w.pathWDs, p)
	}
	w.mu.Unlock()
}

func (w *linuxWatch) dirForWD(wd int) (string, bool) {
	w.mu.Lock()
	p, ok := w.wdPaths[wd]
	w.mu.Unlock()
	return p, ok
}

// promoteBackupPolling switches the 30s metadata-only safety poller to the
// bounded 5s/30s worktree+metadata fallback if runtime directory growth
// hits maxInotifyDirs or ENOSPC.
func (w *linuxWatch) promoteBackupPolling() {
	if w.closing.Load() {
		return
	}
	w.mu.Lock()
	if w.closing.Load() || w.backupWorktree {
		w.mu.Unlock()
		return
	}
	old := w.backup
	w.backup = startPolling(w.repo, 5*time.Second, 6, w.changed)
	w.backupWorktree = true
	w.mu.Unlock()
	if old != nil {
		old.Close()
	}
}

func (w *linuxWatch) loop() {
	defer w.wg.Done()
	pollFDs := []unix.PollFd{
		{Fd: int32(w.fd), Events: unix.POLLIN},
		{Fd: int32(w.wakeR), Events: unix.POLLIN},
	}
	// Aligned backing slice so InotifyEvent pointer casts satisfy checkptr.
	aligned := make([]uint64, 4096)
	buf := unsafe.Slice((*byte)(unsafe.Pointer(&aligned[0])), len(aligned)*8)
	for !w.closing.Load() {
		_, err := unix.Poll(pollFDs, -1)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil || pollFDs[1].Revents != 0 || w.closing.Load() {
			return
		}
		if pollFDs[0].Revents&unix.POLLIN == 0 {
			continue
		}
		for !w.closing.Load() {
			n, rerr := unix.Read(w.fd, buf)
			if n > 0 {
				w.parseEvents(buf[:n])
			}
			if errors.Is(rerr, unix.EAGAIN) {
				break
			}
			if errors.Is(rerr, unix.EINTR) {
				continue
			}
			if rerr != nil || n == 0 {
				return
			}
		}
	}
}

func (w *linuxWatch) parseEvents(buf []byte) {
	offset := 0
	for offset+unix.SizeofInotifyEvent <= len(buf) && !w.closing.Load() {
		raw := (*unix.InotifyEvent)(unsafe.Pointer(&buf[offset]))
		offset += unix.SizeofInotifyEvent
		nameEnd := offset + int(raw.Len)
		if nameEnd > len(buf) {
			break
		}
		nameBytes := buf[offset:nameEnd]
		offset = nameEnd

		if raw.Mask&unix.IN_Q_OVERFLOW != 0 {
			w.debounce.event(true, true)
			continue
		}
		if raw.Mask&unix.IN_IGNORED != 0 {
			w.removeWD(int(raw.Wd))
			continue
		}
		dir, ok := w.dirForWD(int(raw.Wd))
		if !ok {
			continue
		}
		name := strings.TrimRight(string(nameBytes), "\x00")
		full := dir
		if name != "" {
			full = filepath.Join(dir, name)
		}
		if raw.Mask&unix.IN_ISDIR != 0 {
			if raw.Mask&(unix.IN_MOVED_FROM|unix.IN_DELETE) != 0 {
				w.unwatchTree(full)
			}
			if raw.Mask&(unix.IN_CREATE|unix.IN_MOVED_TO) != 0 && !w.skipDir(full) {
				if err := w.addTree(full); err != nil {
					w.promoteBackupPolling()
					w.debounce.event(true, true)
				} else if entries, rerr := os.ReadDir(full); rerr == nil && len(entries) > 0 {
					_, meta := classify(w.repo, full)
					w.debounce.event(meta, false)
				}
			}
		}
		if relevant, meta := classify(w.repo, full); relevant {
			w.debounce.event(meta, false)
		}
	}
}

func (w *linuxWatch) Close() {
	w.once.Do(func() {
		w.closing.Store(true)
		w.debounce.close()
		_, _ = unix.Write(w.wakeW, []byte{1})
		w.wg.Wait()
		_ = unix.Close(w.fd)
		_ = unix.Close(w.wakeR)
		_ = unix.Close(w.wakeW)
		w.mu.Lock()
		backup := w.backup
		w.backup = nil
		w.mu.Unlock()
		if backup != nil {
			backup.Close()
		}
	})
}

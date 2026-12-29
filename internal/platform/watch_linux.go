//go:build linux

package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	backup   *pollWatcher

	mu      sync.Mutex
	wdPaths map[int]string
	pathWDs map[string]int

	wg   sync.WaitGroup
	once sync.Once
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
		wdPaths:  make(map[int]string),
		pathWDs:  make(map[string]int),
	}

	roots := []string{resolved.Root}
	for _, d := range []string{resolved.MetaDir, resolved.CommonDir} {
		if d != "" && !strings.HasPrefix(filepath.Clean(d)+"/", filepath.Clean(resolved.Root)+"/") {
			roots = append(roots, d)
		}
	}
	for _, r := range roots {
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
	w.wdPaths[wd] = dir
	w.pathWDs[dir] = wd
	return nil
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

func (w *linuxWatch) loop() {
	defer w.wg.Done()
	pollFDs := []unix.PollFd{
		{Fd: int32(w.fd), Events: unix.POLLIN},
		{Fd: int32(w.wakeR), Events: unix.POLLIN},
	}
	buf := make([]byte, 32<<10)
	for {
		_, err := unix.Poll(pollFDs, -1)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return
		}
		if pollFDs[1].Revents != 0 {
			return
		}
		if pollFDs[0].Revents&unix.POLLIN == 0 {
			continue
		}
		for {
			n, rerr := unix.Read(w.fd, buf)
			if n > 0 {
				w.parseEvents(buf[:n])
			}
			if errors.Is(rerr, unix.EAGAIN) || errors.Is(rerr, unix.EINTR) {
				if errors.Is(rerr, unix.EAGAIN) {
					break
				}
				continue
			}
			if rerr != nil {
				return
			}
			if n == 0 {
				break
			}
		}
	}
}

func (w *linuxWatch) parseEvents(buf []byte) {
	offset := 0
	for offset+unix.SizeofInotifyEvent <= len(buf) {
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
		if raw.Mask&unix.IN_ISDIR != 0 && raw.Mask&(unix.IN_CREATE|unix.IN_MOVED_TO) != 0 {
			if !w.skipDir(full) {
				if err := w.addTree(full); err != nil {
					w.debounce.event(true, true)
				} else if entries, rerr := os.ReadDir(full); rerr == nil && len(entries) > 0 {
					// Files created inside a brand-new directory before its watch
					// descriptor attached must still trigger a refresh.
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
		w.debounce.close()
		_, _ = unix.Write(w.wakeW, []byte{1})
		w.wg.Wait()
		_ = unix.Close(w.fd)
		_ = unix.Close(w.wakeR)
		_ = unix.Close(w.wakeW)
		if w.backup != nil {
			w.backup.Close()
		}
	})
}

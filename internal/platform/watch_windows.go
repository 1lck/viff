//go:build windows

package platform

import (
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"viff/internal/domain"
	"viff/internal/wslpath"
)

const winNotifyFilter = windows.FILE_NOTIFY_CHANGE_FILE_NAME |
	windows.FILE_NOTIFY_CHANGE_DIR_NAME |
	windows.FILE_NOTIFY_CHANGE_ATTRIBUTES |
	windows.FILE_NOTIFY_CHANGE_SIZE |
	windows.FILE_NOTIFY_CHANGE_LAST_WRITE |
	windows.FILE_NOTIFY_CHANGE_CREATION

type winDirHandle struct {
	root    string
	dirH    windows.Handle
	ioEvent windows.Handle
}

type windowsWatch struct {
	repo     domain.Repo
	debounce *debouncer
	stopEv   windows.Handle
	dirs     []winDirHandle
	backup   *pollWatcher
	wg       sync.WaitGroup
	once     sync.Once
}

// Watch reports changes in the working tree and Git directories of repo using
// ReadDirectoryChangesW on native Windows file systems. WSL repositories
// (\\wsl.localhost\...) keep bounded 5-second polling so open directory
// handles do not pin or hammer the 9P redirector (ADR 0038).
func Watch(repo domain.Repo, changed func(meta, overflow bool)) (Watcher, error) {
	if wslpath.Is(repo.Root) {
		return startPolling(repo, 5*time.Second, 1, changed), nil
	}

	stopEv, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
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

	roots := []string{resolved.Root}
	for _, d := range []string{resolved.MetaDir, resolved.CommonDir} {
		if d != "" && !strings.HasPrefix(strings.ToLower(filepath.Clean(d))+`\`, strings.ToLower(filepath.Clean(resolved.Root))+`\`) {
			roots = append(roots, d)
		}
	}

	var dirs []winDirHandle
	cleanupHandles := func() {
		for _, dh := range dirs {
			_ = windows.CloseHandle(dh.ioEvent)
			_ = windows.CloseHandle(dh.dirH)
		}
		_ = windows.CloseHandle(stopEv)
	}

	for _, r := range roots {
		pathPtr, err := windows.UTF16PtrFromString(r)
		if err != nil {
			cleanupHandles()
			return startPolling(repo, 5*time.Second, 6, changed), err
		}
		// FILE_SHARE_DELETE is essential so Git operations and temporary directory
		// cleanup are never blocked while the watch handle is open.
		dirH, err := windows.CreateFile(
			pathPtr,
			windows.FILE_LIST_DIRECTORY,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
			nil,
			windows.OPEN_EXISTING,
			windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED,
			0,
		)
		if err != nil {
			cleanupHandles()
			return startPolling(repo, 5*time.Second, 6, changed), err
		}
		ioEv, err := windows.CreateEvent(nil, 0, 0, nil)
		if err != nil {
			_ = windows.CloseHandle(dirH)
			cleanupHandles()
			return startPolling(repo, 5*time.Second, 6, changed), err
		}
		dirs = append(dirs, winDirHandle{root: r, dirH: dirH, ioEvent: ioEv})
	}

	w := &windowsWatch{
		repo:     resolved,
		debounce: newDebouncer(250*time.Millisecond, changed),
		stopEv:   stopEv,
		dirs:     dirs,
		backup:   startPolling(resolved, 30*time.Second, 0, changed),
	}
	for _, dh := range w.dirs {
		w.wg.Add(1)
		go w.watchDir(dh)
	}
	return w, nil
}

func (w *windowsWatch) watchDir(dh winDirHandle) {
	defer w.wg.Done()
	// 64 KiB aligned buffer for FILE_NOTIFY_INFORMATION entries.
	aligned := make([]uint64, 8192)
	buf := unsafe.Slice((*byte)(unsafe.Pointer(&aligned[0])), len(aligned)*8)
	handles := []windows.Handle{dh.ioEvent, w.stopEv}

	for {
		var ov windows.Overlapped
		ov.HEvent = dh.ioEvent
		err := windows.ReadDirectoryChanges(
			dh.dirH,
			&buf[0],
			uint32(len(buf)),
			true,
			winNotifyFilter,
			nil,
			&ov,
			0,
		)
		if err != nil && err != windows.ERROR_IO_PENDING {
			w.debounce.event(true, true)
			return
		}

		sig, werr := windows.WaitForMultipleObjects(handles, false, windows.INFINITE)
		if werr != nil || sig != windows.WAIT_OBJECT_0 {
			_ = windows.CancelIoEx(dh.dirH, &ov)
			var transferred uint32
			_ = windows.GetOverlappedResult(dh.dirH, &ov, &transferred, true)
			return
		}

		var n uint32
		gerr := windows.GetOverlappedResult(dh.dirH, &ov, &n, false)
		if gerr == windows.ERROR_NOTIFY_ENUM_DIR || (gerr == nil && n == 0) {
			w.debounce.event(true, true)
			continue
		}
		if gerr != nil {
			if gerr == windows.ERROR_OPERATION_ABORTED {
				return
			}
			w.debounce.event(true, true)
			return
		}
		w.parseBuffer(dh.root, buf[:n])
	}
}

func (w *windowsWatch) parseBuffer(root string, buf []byte) {
	offset := uint32(0)
	const headerSize = uint32(unsafe.Sizeof(windows.FileNotifyInformation{}))
	for offset+headerSize <= uint32(len(buf)) {
		info := (*windows.FileNotifyInformation)(unsafe.Pointer(&buf[offset]))
		nameBytes := info.FileNameLength
		nameStart := offset + 12 // NextEntryOffset (4) + Action (4) + FileNameLength (4)
		if nameStart+nameBytes > uint32(len(buf)) {
			break
		}
		if nameBytes >= 2 {
			u16 := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[nameStart])), nameBytes/2)
			rel := windows.UTF16ToString(u16)
			full := filepath.Join(root, rel)
			if relevant, meta := classify(w.repo, full); relevant {
				w.debounce.event(meta, false)
			}
		}
		if info.NextEntryOffset == 0 {
			break
		}
		offset += info.NextEntryOffset
	}
}

func (w *windowsWatch) Close() {
	w.once.Do(func() {
		w.debounce.close()
		_ = windows.SetEvent(w.stopEv)
		for _, dh := range w.dirs {
			_ = windows.CancelIoEx(dh.dirH, nil)
		}
		w.wg.Wait()
		for _, dh := range w.dirs {
			_ = windows.CloseHandle(dh.ioEvent)
			_ = windows.CloseHandle(dh.dirH)
		}
		_ = windows.CloseHandle(w.stopEv)
		if w.backup != nil {
			w.backup.Close()
		}
	})
}

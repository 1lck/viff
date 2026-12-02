//go:build darwin

package main

import (
	"os"
	"runtime"
	"sync"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

var mainGoroutineStayedOnOSMainThread bool

// TestMain runs on the same initial goroutine as package main's init functions.
// Before app.RunApplication is reached, startup I/O and goroutine scheduling
// must not migrate that goroutine off macOS's main OS thread (M0), otherwise
// Cocoa/Viva calls that dispatch_sync to dispatch_get_main_queue() deadlock
// (issue #109).
func TestMain(m *testing.M) {
	mainGoroutineStayedOnOSMainThread = verifyMainGoroutineStaysOnInitialOSThread()
	os.Exit(m.Run())
}

func currentOSThreadID() uintptr {
	tid, _, errno := syscall.Syscall(unix.SYS_THREAD_SELFID, 0, 0, 0)
	if errno != 0 {
		return 0
	}
	return tid
}

func verifyMainGoroutineStaysOnInitialOSThread() bool {
	initialTID := currentOSThreadID()
	if initialTID == 0 {
		return false
	}
	prev := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(prev)
	if currentOSThreadID() != initialTID {
		return false
	}

	// With GOMAXPROCS(1), if the main goroutine is not locked to M0, parking on
	// <-ready lets a worker goroutine reuse M0 and lock it, forcing the Go
	// runtime to resume the main goroutine on a different OS thread.
	for range 8 {
		ready := make(chan struct{})
		release := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			close(ready)
			<-release
		}()
		<-ready
		stayed := currentOSThreadID() == initialTID
		close(release)
		wg.Wait()
		if !stayed || currentOSThreadID() != initialTID {
			return false
		}
	}
	return true
}

func TestMainGoroutineLockedToOSMainThread(t *testing.T) {
	if !mainGoroutineStayedOnOSMainThread {
		t.Fatal("main goroutine migrated off initial macOS OS thread before RunApplication; call runtime.LockOSThread() in init()")
	}
}

//go:build windows

package windows

import (
	"runtime"
	"sync/atomic"
	"testing"
)

// Losing the thread between OpenClipboard and CloseClipboard drops the copy
// and leaves the clipboard locked for every application. This checks the
// thread itself and never opens the clipboard.
func TestClipboardWorkStaysOnOneThread(t *testing.T) {
	currentThread := kernel32.NewProc("GetCurrentThreadId")
	sleep := kernel32.NewProc("Sleep")
	// With every scheduler slot busy, a goroutine that returns from a blocking
	// call has to wait for one and usually resumes on another thread.
	var stop atomic.Bool
	defer stop.Store(true)
	for range 2 * runtime.GOMAXPROCS(0) {
		go func() {
			for !stop.Load() {
			}
		}()
	}
	if err := onOneThread(func() error {
		start, _, _ := currentThread.Call()
		for step := range 20 {
			sleep.Call(2)
			if now, _, _ := currentThread.Call(); now != start {
				t.Errorf("moved from thread %d to %d at step %d", start, now, step)
				break
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

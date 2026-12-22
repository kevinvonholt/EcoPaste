//go:build windows

package windows

import (
	"errors"
	"fmt"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	// vkMenuMask is an unassigned key. Sending it while Win is down tells the
	// shell the key was part of a chord, so releasing Win does not open Start.
	vkMenuMask = 0xE8

	// winVRepeatLimit is the longest gap, in milliseconds, between two repeats
	// of one held key. A later V is a new press whose predecessor's release
	// went to another desktop, such as the lock screen or a UAC prompt.
	winVRepeatLimit = 2500

	winVStartTimeout = 2 * time.Second
	winVStopTimeout  = 500 * time.Millisecond
)

var (
	winVKeyboardHookProc = syscall.NewCallback(winVHookProc)
	activeWinV           atomic.Pointer[WinVTakeover]
)

// WinVTakeover answers an exact Win+V in place of the shell, which reserves
// the combination and refuses it to RegisterHotKey. Every other key, V with
// any other modifier included, reaches its application unchanged.
type WinVTakeover struct {
	system  winVSystem
	onPress func()

	stopped  atomic.Bool
	threadID atomic.Uint32
	done     chan struct{}

	// The panel's keyboard hook reads the pressed state from its own thread.
	held     atomic.Bool
	lastDown atomic.Uint32
	// leaked is confined to the hook thread: an application saw this V go
	// down before Win joined it, so it must see the release as well.
	leaked bool
}

// winVSystem is the part of Win32 that affects the user's desktop. Tests
// replace it so they never install a hook or send input.
type winVSystem struct {
	install   func() (uintptr, error)
	uninstall func(hook uintptr)
	modifiers func() uint32
	maskWin   func()
}

// StartWinVTakeover installs the takeover and runs onPress once per press.
// onPress runs on the hook thread and must return at once: Windows drops a
// low-level hook that keeps the system's input waiting.
func StartWinVTakeover(onPress func()) (*WinVTakeover, error) {
	return startWinVTakeover(onPress, winVSystem{
		install:   installWinVHook,
		uninstall: func(hook uintptr) { unhookWindowsHookExPanel.Call(hook) },
		modifiers: func() uint32 { return modifierMask(asyncModifierBits()) },
		maskWin:   sendMenuMask,
	})
}

func startWinVTakeover(onPress func(), system winVSystem) (*WinVTakeover, error) {
	if onPress == nil {
		return nil, errors.New("Win+V takeover has no action")
	}
	t := &WinVTakeover{system: system, onPress: onPress, done: make(chan struct{})}
	ready := make(chan error, 1)
	go t.run(ready)
	timer := time.NewTimer(winVStartTimeout)
	defer timer.Stop()
	select {
	case err := <-ready:
		if err != nil {
			return nil, err
		}
		return t, nil
	case <-timer.C:
		t.Stop()
		return nil, errors.New("Win+V hook thread did not start")
	}
}

// run owns the hook: Windows delivers a low-level hook's calls to the message
// loop of the thread that installed it.
func (t *WinVTakeover) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)
	var msg [16]uintptr // MSG is 48 bytes on x64; keep a pointer-aligned buffer.
	// PostThreadMessage fails until the thread has a message queue.
	peekMessagePanel.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 0)
	thread, _, _ := getCurrentThreadIdPanel.Call()
	t.threadID.Store(uint32(thread))
	if t.stopped.Load() {
		ready <- errors.New("Win+V takeover stopped before it started")
		return
	}
	activeWinV.Store(t)
	defer activeWinV.CompareAndSwap(t, nil)
	hook, err := t.system.install()
	if err != nil {
		ready <- err
		return
	}
	defer t.system.uninstall(hook)
	ready <- nil
	for {
		result, _, _ := getMessagePanel.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
		if int32(result) <= 0 {
			return
		}
		translateMessagePanel.Call(uintptr(unsafe.Pointer(&msg[0])))
		dispatchMessagePanel.Call(uintptr(unsafe.Pointer(&msg[0])))
	}
}

// Stop returns Win+V to Windows. It is safe to call more than once.
func (t *WinVTakeover) Stop() {
	if t == nil || !t.stopped.CompareAndSwap(false, true) {
		return
	}
	if thread := t.threadID.Load(); thread != 0 {
		postThreadMessagePanel.Call(uintptr(thread), wmQuit, 0, 0)
	}
	timer := time.NewTimer(winVStopTimeout)
	defer timer.Stop()
	select {
	case <-t.done:
	case <-timer.C:
	}
}

func installWinVHook() (uintptr, error) {
	instance, _, _ := getModuleHandlePanel.Call(0)
	hook, _, err := setWindowsHookExPanel.Call(whKeyboardLL, winVKeyboardHookProc, instance, 0)
	if hook == 0 {
		return 0, fmt.Errorf("install Win+V keyboard hook: %w", err)
	}
	return hook, nil
}

func winVHookProc(nCode, wParam, lParam uintptr) uintptr {
	if int32(nCode) >= 0 {
		if t := activeWinV.Load(); t != nil {
			if keyboard := (*kbdLLHookStruct)(hookPointer(lParam)); keyboard != nil && t.handle(wParam, keyboard) {
				return 1
			}
		}
	}
	return nextHook(nCode, wParam, lParam)
}

// handle reports whether the event belongs to the takeover and must not reach
// any application. Injected keys are left alone so EcoPaste's own Ctrl+V and
// the output of key remappers never trigger it.
func (t *WinVTakeover) handle(message uintptr, keyboard *kbdLLHookStruct) bool {
	if keyboard.vkCode != vkV || keyboard.flags&llkhfInjected != 0 || t.stopped.Load() {
		return false
	}
	switch message {
	case wmKeyDown, wmSysKeyDown:
		if t.repeats(keyboard) {
			t.lastDown.Store(keyboard.time)
			return true
		}
		t.held.Store(false)
		// The live state is read instead of tracking modifiers here: a release
		// on the lock screen never reaches a hook and would leave Win stuck,
		// turning every typed V into a press.
		if t.system.modifiers() != panelModWin {
			t.leaked = true
			return false
		}
		t.lastDown.Store(keyboard.time)
		t.held.Store(true)
		t.system.maskWin()
		t.onPress()
		return true
	case wmKeyUp, wmSysKeyUp:
		leaked := t.leaked
		t.leaked = false
		return t.held.Swap(false) && !leaked
	}
	return false
}

// repeats reports whether a V going down continues the press already taken.
func (t *WinVTakeover) repeats(keyboard *kbdLLHookStruct) bool {
	return t.held.Load() && keyboard.time-t.lastDown.Load() <= winVRepeatLimit
}

// winVOwnsKey reports whether the event continues a Win+V press the takeover
// already answered. The panel opened by that press installs its hook later and
// therefore sees the key first; without this check a V still held after Win is
// released would be typed into the search field.
func winVOwnsKey(keyboard *kbdLLHookStruct, down bool) bool {
	t := activeWinV.Load()
	if t == nil || t.stopped.Load() || keyboard.vkCode != vkV || keyboard.flags&llkhfInjected != 0 {
		return false
	}
	if down {
		return t.repeats(keyboard)
	}
	return t.held.Load()
}

func sendMenuMask() {
	var inputs [2]panelInput
	for index := range inputs {
		inputs[index].typ = inputKeyboard
		key := (*panelKeyboardInput)(unsafe.Pointer(&inputs[index].data[0]))
		key.vk = vkMenuMask
		if index == 1 {
			key.flags = keyeventfKeyUp
		}
	}
	sendInputPanel.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
}

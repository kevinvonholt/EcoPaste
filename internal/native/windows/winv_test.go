//go:build windows

package windows

import (
	"errors"
	"testing"
	"time"
)

// winVKeys feeds synthetic hook events to a takeover that has no hook, so the
// tests never listen to or type on the real desktop.
type winVKeys struct {
	t        *testing.T
	takeover *WinVTakeover
	mods     uint32
	clock    uint32
	masks    int
	presses  int
}

func newWinVKeys(t *testing.T) *winVKeys {
	t.Helper()
	k := &winVKeys{t: t, clock: 1000}
	k.takeover = &WinVTakeover{
		system: winVSystem{
			modifiers: func() uint32 { return modifierMask(k.mods) },
			maskWin:   func() { k.masks++ },
		},
		onPress: func() { k.presses++ },
	}
	return k
}

func (k *winVKeys) send(message uintptr, vk, flags uint32) bool {
	k.clock += 30
	return k.takeover.handle(message, &kbdLLHookStruct{vkCode: vk, flags: flags, time: k.clock})
}

func (k *winVKeys) expect(message uintptr, swallowed bool, presses int) {
	k.t.Helper()
	if got := k.send(message, vkV, 0); got != swallowed || k.presses != presses {
		k.t.Fatalf("message %#x swallowed = %v with %d presses, want %v with %d", message, got, k.presses, swallowed, presses)
	}
}

func TestWinVAnswersOnlyTheExactChord(t *testing.T) {
	for _, tc := range []struct {
		name string
		mods uint32
		want bool
	}{
		{"left Win", panelSideWinL, true},
		{"right Win", panelSideWinR, true},
		{"both Win keys", panelSideWinL | panelSideWinR, true},
		{"typing", 0, false},
		{"Shift", panelSideShiftL, false},
		{"Ctrl", panelSideCtrlL, false},
		{"Alt", panelSideAltL, false},
		{"Win+left Shift", panelSideWinL | panelSideShiftL, false},
		{"Win+right Shift", panelSideWinR | panelSideShiftR, false},
		{"Win+Ctrl", panelSideWinL | panelSideCtrlR, false},
		{"Win+Alt", panelSideWinL | panelSideAltR, false},
		{"Win+Ctrl+Shift", panelSideWinL | panelSideCtrlL | panelSideShiftL, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k := newWinVKeys(t)
			k.mods = tc.mods
			presses := 0
			if tc.want {
				presses = 1
			}
			k.expect(wmKeyDown, tc.want, presses)
			k.expect(wmKeyUp, tc.want, presses)
			if k.masks != presses {
				t.Fatalf("Start menu masks = %d, want %d", k.masks, presses)
			}
		})
	}
}

func TestWinVIgnoresOtherKeysAndInjectedInput(t *testing.T) {
	k := newWinVKeys(t)
	k.mods = panelSideWinL
	for _, vk := range []uint32{'C', 'B', 0x5B, 0x5C, vkMenuMask} {
		if k.send(wmKeyDown, vk, 0) || k.send(wmKeyUp, vk, 0) {
			t.Fatalf("key %#x was swallowed", vk)
		}
	}
	if k.send(wmKeyDown, vkV, llkhfInjected) || k.send(wmKeyUp, vkV, llkhfInjected) {
		t.Fatal("injected V was swallowed")
	}
	if k.presses != 0 || k.masks != 0 {
		t.Fatalf("presses = %d, masks = %d, want none", k.presses, k.masks)
	}
	// An injected Ctrl+V in the middle of a held press must not end it.
	k.expect(wmKeyDown, true, 1)
	if k.send(wmKeyUp, vkV, llkhfInjected) {
		t.Fatal("injected release was swallowed")
	}
	k.expect(wmKeyDown, true, 1)
	k.expect(wmKeyUp, true, 1)
}

func TestWinVHeldKeyPressesOnceAndNeverTypes(t *testing.T) {
	k := newWinVKeys(t)
	k.mods = panelSideWinL
	k.expect(wmKeyDown, true, 1)
	k.expect(wmKeyDown, true, 1)
	// Win is released first while V keeps repeating.
	k.mods = 0
	k.expect(wmKeyDown, true, 1)
	k.expect(wmKeyUp, true, 1)
	// The next V is ordinary typing, and the next chord presses again.
	k.expect(wmKeyDown, false, 1)
	k.expect(wmKeyUp, false, 1)
	k.mods = panelSideWinR
	k.expect(wmKeyDown, true, 2)
	k.expect(wmKeyUp, true, 2)
	if k.masks != 2 {
		t.Fatalf("Start menu masks = %d, want one per press", k.masks)
	}
}

func TestWinVReleaseReachesTheAppThatSawVGoDown(t *testing.T) {
	k := newWinVKeys(t)
	k.expect(wmKeyDown, false, 0)
	k.mods = panelSideWinL
	k.expect(wmKeyDown, true, 1)
	k.expect(wmKeyUp, false, 1)
	k.expect(wmKeyDown, true, 2)
	k.expect(wmKeyUp, true, 2)
}

func TestWinVMissedReleaseDoesNotEatTyping(t *testing.T) {
	k := newWinVKeys(t)
	k.mods = panelSideWinL
	k.expect(wmKeyDown, true, 1)
	// The release went to the lock screen.
	k.mods = 0
	k.clock += winVRepeatLimit
	k.expect(wmKeyDown, false, 1)
	k.expect(wmKeyUp, false, 1)

	// The system tick count wraps after 49 days.
	k.clock = ^uint32(0) - 40
	k.mods = panelSideWinL
	k.expect(wmKeyDown, true, 2)
	k.expect(wmKeyDown, true, 2)
	k.expect(wmKeyUp, true, 2)
}

func TestWinVStoppedTakeoverPassesEverything(t *testing.T) {
	k := newWinVKeys(t)
	k.mods = panelSideWinL
	k.takeover.stopped.Store(true)
	k.expect(wmKeyDown, false, 0)
	k.expect(wmKeyUp, false, 0)
}

func TestPanelHookLeavesHeldWinVToTheTakeover(t *testing.T) {
	k := newWinVKeys(t)
	event := func(vk, flags uint32) *kbdLLHookStruct {
		return &kbdLLHookStruct{vkCode: vk, flags: flags, time: k.clock + 30}
	}
	if winVOwnsKey(event(vkV, 0), true) {
		t.Fatal("V is owned without an active takeover")
	}
	activeWinV.Store(k.takeover)
	t.Cleanup(func() { activeWinV.Store(nil) })
	if winVOwnsKey(event(vkV, 0), true) || winVOwnsKey(event(vkV, 0), false) {
		t.Fatal("ordinary V is owned before a press")
	}
	k.mods = panelSideWinL
	k.expect(wmKeyDown, true, 1)
	k.mods = 0
	if !winVOwnsKey(event(vkV, 0), true) || !winVOwnsKey(event(vkV, 0), false) {
		t.Fatal("the held V would be typed into the search field")
	}
	if winVOwnsKey(event('A', 0), true) || winVOwnsKey(event(vkV, llkhfInjected), true) {
		t.Fatal("another key or injected input is owned by the press")
	}
	late := event(vkV, 0)
	late.time += winVRepeatLimit
	if winVOwnsKey(late, true) {
		t.Fatal("a new V is owned by a press whose release was missed")
	}
	k.expect(wmKeyUp, true, 1)
	if winVOwnsKey(event(vkV, 0), true) {
		t.Fatal("V stays owned after its release")
	}
}

func TestWinVTakeoverLifecycle(t *testing.T) {
	const hook = 42
	type call struct {
		name   string
		thread uintptr
	}
	calls := make(chan call, 4)
	record := func(name string) {
		thread, _, _ := getCurrentThreadIdPanel.Call()
		calls <- call{name, thread}
	}
	system := winVSystem{
		install: func() (uintptr, error) {
			record("install")
			return hook, nil
		},
		uninstall: func(got uintptr) {
			if got != hook {
				t.Errorf("uninstalled hook %d, want %d", got, hook)
			}
			record("uninstall")
		},
		modifiers: func() uint32 { return 0 },
		maskWin:   func() {},
	}
	for range 3 {
		takeover, err := startWinVTakeover(func() {}, system)
		if err != nil {
			t.Fatal(err)
		}
		if activeWinV.Load() != takeover {
			t.Fatal("started takeover is not active")
		}
		started := time.Now()
		takeover.Stop()
		takeover.Stop()
		if elapsed := time.Since(started); elapsed >= winVStopTimeout {
			t.Fatalf("stop took %v; the hook thread did not answer", elapsed)
		}
		installed, uninstalled := <-calls, <-calls
		if installed.name != "install" || uninstalled.name != "uninstall" || installed.thread != uninstalled.thread {
			t.Fatalf("calls = %+v, %+v, want install and uninstall on one thread", installed, uninstalled)
		}
		if activeWinV.Load() != nil {
			t.Fatal("stopped takeover is still active")
		}
	}
	var none *WinVTakeover
	none.Stop()
}

func TestWinVTakeoverReportsInstallFailure(t *testing.T) {
	refused := errors.New("refused")
	takeover, err := startWinVTakeover(func() {}, winVSystem{
		install:   func() (uintptr, error) { return 0, refused },
		uninstall: func(uintptr) { t.Error("uninstalled a hook that was never installed") },
	})
	if takeover != nil || !errors.Is(err, refused) {
		t.Fatalf("takeover = %v, error = %v, want the install failure", takeover, err)
	}
	if _, err := startWinVTakeover(nil, winVSystem{}); err == nil {
		t.Fatal("takeover without an action was accepted")
	}
}

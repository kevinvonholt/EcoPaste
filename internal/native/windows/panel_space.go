//go:build windows

package windows

import (
	"sync"
	"time"
)

const (
	vkSpace = 0x20
	// Windows waits at most a second before it repeats a held key, so a key
	// down later than this after the last one is a new press whose release
	// the hook never saw, as happens across the secure desktop.
	panelSpaceRepeatGap = 1500 * time.Millisecond
)

// PanelSpace is the physical state of the Space key. ID changes with every
// press but not with auto-repeats, and is 0 while no panel intercepts the
// keyboard. For is how long the press lasted, so far while it is held.
type PanelSpace struct {
	ID   uint64
	Held bool
	For  time.Duration
}

// spaceTracker follows Space on the keyboard hook thread. The hook swallows
// the key, so GetAsyncKeyState never reports it while the panel owns input.
type spaceTracker struct {
	mu       sync.Mutex
	id       uint64
	held     bool
	pressed  time.Time
	lastDown time.Time
	released time.Time
}

var panelSpace spaceTracker

func (t *spaceTracker) record(down bool, at time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !down {
		if t.held {
			t.held = false
			t.released = at
		}
		return
	}
	if !t.held || at.Sub(t.lastDown) > panelSpaceRepeatGap {
		t.id++
		t.held = true
		t.pressed = at
	}
	t.lastDown = at
}

// reset drops a press whose release went to another panel session.
func (t *spaceTracker) reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.held {
		t.held = false
		t.released = t.lastDown
	}
}

func (t *spaceTracker) state(now time.Time) PanelSpace {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.id == 0 {
		return PanelSpace{}
	}
	end := t.released
	if t.held {
		end = now
	}
	return PanelSpace{ID: t.id, Held: t.held, For: end.Sub(t.pressed)}
}

// PanelSpaceState reads the Space key for the visible panel. Without the
// panel hook the keys arrive as normal input and the system state is right.
func PanelSpaceState() PanelSpace {
	if p := activePanelFocus.Load(); p != nil && !p.ended.Load() {
		return panelSpace.state(time.Now())
	}
	state, _, _ := getAsyncKeyState.Call(vkSpace)
	return PanelSpace{Held: state&keyDownMask != 0}
}

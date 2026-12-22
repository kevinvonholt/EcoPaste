//go:build windows

package windows

import (
	"testing"
	"time"
)

func TestSpaceTrackerSeparatesPressesFromRepeats(t *testing.T) {
	var space spaceTracker
	start := time.Unix(100, 0)
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }

	if got := space.state(start); got != (PanelSpace{}) {
		t.Fatalf("untouched key = %+v", got)
	}
	space.record(true, at(0))
	for _, ms := range []int{500, 530, 560} {
		space.record(true, at(ms))
	}
	if got := space.state(at(600)); got != (PanelSpace{ID: 1, Held: true, For: 600 * time.Millisecond}) {
		t.Fatalf("held key = %+v", got)
	}
	space.record(false, at(620))
	if got := space.state(at(5000)); got != (PanelSpace{ID: 1, For: 620 * time.Millisecond}) {
		t.Fatalf("released key = %+v", got)
	}
	space.record(true, at(5000))
	if got := space.state(at(5010)); got.ID != 2 || !got.Held || got.For != 10*time.Millisecond {
		t.Fatalf("second press = %+v", got)
	}
}

func TestSpaceTrackerRecoversFromMissedRelease(t *testing.T) {
	var space spaceTracker
	start := time.Unix(100, 0)
	space.record(true, start)
	space.record(true, start.Add(panelSpaceRepeatGap+time.Millisecond))
	if got := space.state(start.Add(2 * time.Second)); got.ID != 2 {
		t.Fatalf("a press after a missed release was read as a repeat: %+v", got)
	}

	space.reset()
	if got := space.state(start.Add(3 * time.Second)); got.Held {
		t.Fatalf("a new panel session kept the old press: %+v", got)
	}
	space.record(true, start.Add(1600*time.Millisecond))
	if got := space.state(start.Add(1700 * time.Millisecond)); got.ID != 3 || !got.Held {
		t.Fatalf("first press of a new panel session = %+v", got)
	}
}

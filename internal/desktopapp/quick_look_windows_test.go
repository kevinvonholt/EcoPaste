//go:build windows

package desktopapp

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// revealRig runs a quickLookReveal against a window that takes its new size
// only when the test says so, and keeps posted and delayed work until run.
type revealRig struct {
	quickLookReveal
	size    core.Size
	placed  core.Size
	pending []func()
	events  []string
}

func newRevealRig() *revealRig {
	rig := &revealRig{placed: core.Size{Width: 1920, Height: 1032}}
	log := func(event string) func() { return func() { rig.events = append(rig.events, event) } }
	rig.quickLookReveal = quickLookReveal{
		place:   func() (core.Size, bool) { return rig.placed, true },
		sized:   func(size core.Size) bool { return rig.size == size },
		present: log("show"),
		conceal: log("hide"),
		clear:   log("clear"),
		later:   func(_ time.Duration, run func()) { rig.pending = append(rig.pending, run) },
		post:    func(run func()) { rig.pending = append(rig.pending, run) },
	}
	return rig
}

func (r *revealRig) run() {
	pending := r.pending
	r.pending = nil
	for _, run := range pending {
		run()
	}
}

func (r *revealRig) drain(t *testing.T) {
	t.Helper()
	for range 2 * quickLookSizeRetries {
		if len(r.pending) == 0 {
			return
		}
		r.run()
	}
	t.Fatal("the reveal never settled")
}

func (r *revealRig) want(t *testing.T, events ...string) {
	t.Helper()
	if !slices.Equal(r.events, events) {
		t.Fatalf("window events = %v, want %v", r.events, events)
	}
}

func TestQuickLookRevealWaitsForTheMonitorSize(t *testing.T) {
	rig := newRevealRig()
	rig.show()
	rig.run()
	rig.run()
	rig.want(t)
	rig.size = rig.placed
	rig.run()
	rig.want(t)
	rig.run()
	rig.want(t, "show")
}

func TestQuickLookRevealShowsWithoutTheReportedSize(t *testing.T) {
	rig := newRevealRig()
	rig.show()
	rig.drain(t)
	rig.want(t, "show")

	rig = newRevealRig()
	rig.place = func() (core.Size, bool) { return core.Size{}, false }
	rig.show()
	rig.drain(t)
	rig.want(t, "show")
}

func TestQuickLookRevealDropsStaleRequests(t *testing.T) {
	rig := newRevealRig()
	rig.show()
	rig.hide()
	rig.size = rig.placed
	rig.drain(t)
	rig.want(t, "hide", "clear")

	// A second image opened before the first window work ran shows once, and
	// the emptying of the first must not wipe it.
	rig = newRevealRig()
	rig.size = rig.placed
	rig.show()
	rig.hide()
	rig.show()
	rig.drain(t)
	rig.want(t, "hide", "show")

	rig.show()
	rig.hide()
	rig.drain(t)
	rig.want(t, "hide", "show", "hide", "clear")
}

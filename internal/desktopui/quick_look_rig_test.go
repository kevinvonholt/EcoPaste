package desktopui

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// quickLookHistory answers each row with its own image, and holds the previews
// of the ids in block until release is closed, whether or not they were
// cancelled, as a slow backend that ignores its context would.
type quickLookHistory struct {
	*fakeHistory
	mu       sync.Mutex
	failures map[string]error
	block    map[string]chan struct{}
	started  chan string
}

func (h *quickLookHistory) Preview(ctx context.Context, id string) (presentation.HistoryPreview, error) {
	h.mu.Lock()
	failure, release := h.failures[id], h.block[id]
	h.mu.Unlock()
	if release != nil {
		h.started <- id
		<-release
	}
	if failure != nil {
		return presentation.HistoryPreview{}, failure
	}
	for _, item := range h.items {
		if item.ID == id && item.ImagePath != "" {
			return presentation.HistoryPreview{
				Enabled: true, Kind: item.Kind, Title: "Image Preview",
				ImagePath: "C:/images/" + id + ".png", ImageBytes: 12_345,
				ImageWidth: item.ImageWidth, ImageHeight: item.ImageHeight,
			}, nil
		}
	}
	return presentation.HistoryPreview{Enabled: true, Kind: "text", Title: "Text Preview", Text: "body of " + id}, nil
}

func (h *quickLookHistory) fail(id string, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.failures == nil {
		h.failures = map[string]error{}
	}
	h.failures[id] = err
}

// fakeSpace plays the native Space tracker.
type fakeSpace struct {
	clock *core.ManualClock
	id    uint64
	held  bool
	down  time.Time
	up    time.Time
}

func (s *fakeSpace) state() SpacePress {
	if s.id == 0 {
		return SpacePress{}
	}
	end := s.up
	if s.held {
		end = s.clock.Now()
	}
	return SpacePress{ID: s.id, Held: s.held, For: end.Sub(s.down)}
}

func (s *fakeSpace) press() {
	s.id++
	s.held, s.down = true, s.clock.Now()
}

func (s *fakeSpace) release() { s.held, s.up = false, s.clock.Now() }

type quickLookRig struct {
	*nsgotest.App
	t       *testing.T
	history *quickLookHistory
	clock   *core.ManualClock
	space   *fakeSpace
	viewer  *QuickLook
	shown   int
	hidden  int
	closed  int
	visible *core.Signal[bool]
	active  *core.Signal[bool]
}

func quickLookItems() []presentation.HistoryItem {
	return []presentation.HistoryItem{
		{ID: "settings", Kind: "image", Title: "Settings", ImagePath: "C:/thumbs/settings.png", ImageWidth: 484, ImageHeight: 448, CanDelete: true, DeleteConfirm: true},
		{ID: "tall", Kind: "image", Title: "Tall", ImagePath: "C:/thumbs/tall.png", ImageWidth: 600, ImageHeight: 9000},
		{ID: "note", Kind: "text", Title: "Plain text"},
		{ID: "files", Kind: "files", Title: "Files", Files: []presentation.HistoryFile{{Name: "a.txt"}, {Name: "b.txt"}}},
	}
}

// startQuickLook puts the panel and the viewer in one test surface. On Windows
// they are two windows, but the panel's gets every key either way.
func startQuickLook(t *testing.T, configure func(*quickLookRig, *Model)) *quickLookRig {
	t.Helper()
	clock := core.NewManualClock(time.Unix(1000, 0))
	rig := &quickLookRig{
		t:       t,
		clock:   clock,
		space:   &fakeSpace{clock: clock},
		history: &quickLookHistory{fakeHistory: &fakeHistory{items: quickLookItems()}, started: make(chan string, 8)},
	}
	var panel func(*core.Scope) core.Node
	rig.App = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		if panel == nil {
			rig.visible = core.NewSignal(cx, true)
			rig.active = core.NewSignal(cx, true)
			rig.viewer = NewQuickLook(cx, func() { rig.shown++ }, func() { rig.hidden++ })
			model := Model{
				History: rig.history, QuickLook: rig.viewer, SpacePress: rig.space.state,
				PanelVisible: rig.visible, PanelActive: rig.active, OnHide: func() { rig.closed++ },
			}
			if configure != nil {
				configure(rig, &model)
			}
			panel = ClipboardPanel(model)
		}
		return core.View{
			Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)},
			Children: []core.Node{
				core.View{
					Style:    core.Style{Width: core.Pt(420), Height: core.Pt(612)},
					Children: []core.Node{panel(cx)},
				},
				core.View{
					Style: core.Style{
						Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0),
						Width: core.Pct(100), Height: core.Pct(100), PointerEvents: core.PointerEventsBoxNone,
					},
					Children: []core.Node{core.Dynamic(rig.viewer.View)},
				},
			},
		}
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Clock(clock), nsgotest.Size(1280, 720))
	rig.WaitFor("id:history-row-settings", 2*time.Second)
	rig.waitSearchFocus("panel open")
	return rig
}

func (r *quickLookRig) state() *panelState { return r.viewer.panel.GetUntracked() }

func (r *quickLookRig) do(run func()) {
	r.t.Helper()
	r.state().scope.Post(run)
	r.Settle()
}

func (r *quickLookRig) isOpen() bool { return r.Exists("id:quick-look") }

func (r *quickLookRig) waitSearchFocus(context string) {
	r.t.Helper()
	waitForSearchFocus(r.t, r.App, context)
}

func (r *quickLookRig) searchFocused() bool { return r.Find("id:history-search").Focused }

func (r *quickLookRig) selected() string { return r.state().selectedID.GetUntracked() }

// tap presses Space for less than the hold delay. The empty search field
// receives it as typed text, as it does from Windows.
func (r *quickLookRig) tap() {
	r.t.Helper()
	r.space.press()
	r.sendSpace()
	r.pass(60 * time.Millisecond)
	r.space.release()
	r.pass(2 * quickLookPollInterval)
}

func (r *quickLookRig) sendSpace() {
	r.t.Helper()
	if r.searchFocused() {
		r.Type("id:history-search", " ")
	} else {
		r.Key("space")
	}
	r.Settle()
}

func (r *quickLookRig) pass(d time.Duration) {
	r.t.Helper()
	for step := quickLookPollInterval; d > 0; d -= step {
		r.clock.Advance(min(step, d))
		r.Settle()
	}
}

func (r *quickLookRig) open(id string) {
	r.t.Helper()
	r.do(func() { r.state().selectRow(id) })
	r.tap()
	r.WaitFor("id:quick-look", 2*time.Second)
	r.waitPicture(id)
}

func (r *quickLookRig) waitPicture(id string) {
	r.t.Helper()
	r.WaitUntil(2*time.Second, func() bool { return r.pictureURI() == fileURI("C:/images/"+id+".png") })
}

func (r *quickLookRig) pictureURI() string {
	for _, id := range []string{"quick-look-smooth", "quick-look-sharp"} {
		if len(r.Query("id:"+id)) > 0 {
			return r.FindMounted("id:" + id).Image.Source.URI
		}
	}
	return ""
}

func waitStarted(t *testing.T, rig *quickLookRig, want string) {
	t.Helper()
	select {
	case got := <-rig.history.started:
		if got != want {
			t.Fatalf("preview of %q started, want %q", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("preview of %q never started", want)
	}
}

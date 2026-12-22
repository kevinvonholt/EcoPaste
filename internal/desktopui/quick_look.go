package desktopui

import (
	"log/slog"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// quickLookHoldDelay separates a tap of Space, which leaves the viewer
	// open, from a hold, which closes it on release.
	quickLookHoldDelay    = 350 * time.Millisecond
	quickLookPollInterval = 16 * time.Millisecond
	// quickLookScrollAll is more pages than any image has.
	quickLookScrollAll = 1e6
)

// SpacePress is the physical state of the Space key. ID changes with every
// press but not with auto-repeats, and is 0 when the platform cannot tell
// them apart. For is how long the press lasted, so far while it is held.
type SpacePress struct {
	ID   uint64
	Held bool
	For  time.Duration
}

// QuickLook connects the panel to the window its host shows the original-size
// image viewer in. The panel decides when the viewer is open and keeps
// keyboard ownership; the host only places, shows and hides the window.
type QuickLook struct {
	show  func()
	hide  func()
	scope *core.Scope
	panel *core.Signal[*panelState]
}

// NewQuickLook returns a viewer whose window show reveals and hide conceals.
// Both may run while the window still has work from an earlier call pending.
func NewQuickLook(app *core.Scope, show, hide func()) *QuickLook {
	return &QuickLook{show: show, hide: hide, panel: core.NewSignal[*panelState](app, nil)}
}

// quickLookKey identifies one attempt at showing one image, so callbacks of
// an image the viewer left behind can be told from the current one's.
type quickLookKey struct {
	id      string
	path    string
	attempt int
}

type quickLookImage struct {
	key    quickLookKey
	width  int
	height int
	bytes  int64
	failed bool
}

type quickLookLoad struct {
	key    quickLookKey
	pixels core.Size
	sharp  bool
	failed bool
}

type quickLookState struct {
	host    *QuickLook
	open    *core.Signal[bool]
	actual  *core.Signal[bool]
	attempt *core.Signal[int]
	load    *core.Signal[quickLookLoad]

	vertical   *core.Ref
	horizontal *core.Ref
	offset     core.Point
	panOffset  core.Point
	panStart   core.Point

	pointerOpenedAt time.Time
	restoreSearch   bool
	handledSpace    uint64
	spaceWatch      func() bool
}

func newQuickLookState(cx *core.Scope, host *QuickLook) *quickLookState {
	return &quickLookState{
		host:       host,
		open:       core.NewSignal(cx, false),
		actual:     core.NewSignal(cx, false),
		attempt:    core.NewSignal(cx, 0),
		load:       core.NewSignal(cx, quickLookLoad{}),
		vertical:   new(core.Ref),
		horizontal: new(core.Ref),
	}
}

func quickLookRow(row presentation.HistoryRow) bool {
	return row.Kind == "image" || (row.Kind == "files" && row.ImagePath != "")
}

func (s *panelState) canQuickLook(id string) bool {
	index, ok := s.rowPosition(id)
	return ok && s.quickLook.host != nil && quickLookRow(s.rows.Get()[index])
}

// openQuickLook shows row id at its original size. The panel gives up the
// focused control while the viewer covers it, so typing cannot reach a field
// the user no longer sees and Enter pastes instead of pressing a row.
func (s *panelState) openQuickLook(id string, pointer bool) {
	v := s.quickLook
	if v.open.Get() || s.shortcutBlocked() || !s.canQuickLook(id) {
		return
	}
	s.cancelPendingClick()
	switch {
	case s.selectedID.Get() != id:
		s.selectRow(id)
	case s.previewCancel == nil && s.quickLookImage().needsPreview():
		s.reloadQuickLookPreview(id)
	}
	if s.previewOpen.Get() {
		s.clearPreviewSelection()
		s.previewAnchorOff.Set(false)
		s.previewOpen.Set(false)
	}
	s.hoveredID.Set("")
	v.restoreSearch = v.spaceWatch != nil && v.restoreSearch ||
		s.query.Get() == "" || s.searchRef.HoldsFocus()
	s.stopSpaceWatch()
	if focused := core.FocusedRef(s.scope); focused != nil {
		focused.Blur()
	}
	v.pointerOpenedAt = time.Time{}
	if pointer {
		v.pointerOpenedAt = s.scope.Now()
	}
	v.attempt.Set(v.attempt.Get() + 1)
	v.offset = core.Point{}
	v.open.Set(true)
	v.host.show()
}

// dismissQuickLook closes the viewer and leaves focus to the action that owns
// the next surface.
func (s *panelState) dismissQuickLook() {
	v := s.quickLook
	s.stopSpaceWatch()
	if !v.open.Get() {
		return
	}
	v.open.Set(false)
	v.actual.Set(false)
	v.load.Set(quickLookLoad{})
	v.host.hide()
}

// closeQuickLook returns to the panel and to the search field the viewer took
// the keyboard from. While Space is still down the field stays unfocused,
// because its auto-repeats would type into the query.
func (s *panelState) closeQuickLook() {
	v := s.quickLook
	if !v.open.Get() {
		return
	}
	s.dismissQuickLook()
	if !v.restoreSearch {
		return
	}
	if !s.spacePress().Held {
		s.restoreSearchFocus()
		return
	}
	s.watchSpace(func(time.Duration) {
		if !s.shortcutBlocked() && !s.previewOpen.Get() {
			s.restoreSearchFocus()
		}
	})
}

// pressQuickLookBackdrop ignores the second click of a double click on the
// button that opened the viewer, which lands on the backdrop.
func (s *panelState) pressQuickLookBackdrop() {
	opened := s.quickLook.pointerOpenedAt
	if !opened.IsZero() && s.scope.Now().Sub(opened) < singleClickDelay {
		return
	}
	s.closeQuickLook()
}

// quickLookSelectionMoved keeps the viewer on the selected image, starting
// over at Fit, and closes it when the selection reaches anything else.
func (s *panelState) quickLookSelectionMoved() {
	v := s.quickLook
	if !v.open.Get() {
		return
	}
	if !s.canQuickLook(s.selectedID.Get()) {
		s.closeQuickLook()
		return
	}
	v.actual.Set(false)
	v.load.Set(quickLookLoad{})
	v.offset = core.Point{}
}

func (s *panelState) spacePress() SpacePress {
	if s.model.SpacePress == nil {
		return SpacePress{}
	}
	return s.model.SpacePress()
}

// pressSpace is the one action behind Space in the list and in the empty
// search field, which reports every auto-repeat as another typed space.
func (s *panelState) pressSpace() {
	v := s.quickLook
	press := s.spacePress()
	if press.ID != 0 {
		if press.ID == v.handledSpace {
			return
		}
		v.handledSpace = press.ID
	}
	if s.shortcutBlocked() {
		return
	}
	wasOpen := v.open.Get()
	s.togglePreview()
	if wasOpen || !v.open.Get() || s.model.SpacePress == nil {
		return
	}
	s.watchSpace(func(held time.Duration) {
		if held >= quickLookHoldDelay {
			s.closeQuickLook()
		}
	})
}

// watchSpace runs released once the current press of Space ends. Polling
// stands in for the key's release, which never reaches a panel that does not
// own the OS focus.
func (s *panelState) watchSpace(released func(held time.Duration)) {
	s.stopSpaceWatch()
	v := s.quickLook
	press := s.spacePress()
	started := s.scope.Now().Add(-press.For)
	var poll func()
	schedule := func() {
		s.scope.Run(func() {
			v.spaceWatch = s.scope.AfterFunc(quickLookPollInterval, poll)
		})
	}
	poll = func() {
		if v.spaceWatch == nil {
			return
		}
		now := s.spacePress()
		if now.ID == press.ID && now.Held {
			schedule()
			return
		}
		v.spaceWatch = nil
		held := s.scope.Now().Sub(started)
		if now.ID == press.ID && now.For > 0 {
			held = now.For
		}
		released(held)
	}
	schedule()
}

func (s *panelState) stopSpaceWatch() {
	if stop := s.quickLook.spaceWatch; stop != nil {
		s.quickLook.spaceWatch = nil
		stop()
	}
}

// quickLookImage is the selected row's image as far as it is known: the row
// already has its dimensions while the preview request is still running.
func (s *panelState) quickLookImage() quickLookImage {
	id := s.selectedID.Get()
	image := quickLookImage{key: quickLookKey{id: id, attempt: s.quickLook.attempt.Get()}}
	if row, ok := s.selectedRow(); ok {
		image.width, image.height = row.ImageWidth, row.ImageHeight
	}
	loaded := s.previewLoaded.Get()
	if loaded.id != id {
		return image
	}
	preview := s.preview.Get()
	image.key.path = preview.ImagePath
	image.failed = loaded.failed || preview.ImagePath == ""
	image.bytes = preview.ImageBytes
	if preview.ImageWidth > 0 && preview.ImageHeight > 0 {
		image.width, image.height = preview.ImageWidth, preview.ImageHeight
	}
	return image
}

func (i quickLookImage) needsPreview() bool { return i.failed || i.key.path == "" }

func (s *panelState) reloadQuickLookPreview(id string) {
	s.previewLoaded.Set(previewLoad{})
	s.loadPreview(id)
}

func (s *panelState) retryQuickLook() {
	v := s.quickLook
	if !v.open.Get() {
		return
	}
	v.attempt.Set(v.attempt.Get() + 1)
	v.load.Set(quickLookLoad{})
	s.reloadQuickLookPreview(s.selectedID.Get())
}

// currentQuickLookLoad returns what is known about image key's pixels, and
// false for an image the viewer no longer shows.
func (s *panelState) currentQuickLookLoad(key quickLookKey) (quickLookLoad, bool) {
	v := s.quickLook
	if !v.open.Get() || s.quickLookImage().key != key {
		return quickLookLoad{}, false
	}
	if load := v.load.Get(); load.key == key {
		return load, true
	}
	return quickLookLoad{key: key}, true
}

func (s *panelState) quickLookLoaded(key quickLookKey, pixels core.Size, sharp bool) {
	load, current := s.currentQuickLookLoad(key)
	if !current {
		return
	}
	load.pixels = pixels
	load.sharp = load.sharp || sharp
	s.quickLook.load.Set(load)
}

func (s *panelState) quickLookLoadFailed(key quickLookKey, err error) {
	load, current := s.currentQuickLookLoad(key)
	if !current {
		return
	}
	slog.Error("load original image", "module", "desktopui.quicklook", "error", err)
	load.failed = true
	s.quickLook.load.Set(load)
}

func (s *panelState) quickLookLayout() quickLookLayout {
	v := s.quickLook
	if v.host == nil || v.host.scope == nil {
		return quickLookLayout{}
	}
	env := v.host.scope.Env()
	image := s.quickLookImage()
	pixels := core.Size{Width: core.Points(image.width), Height: core.Points(image.height)}
	if load := v.load.Get(); load.key == image.key && load.pixels.Width > 0 && load.pixels.Height > 0 {
		pixels = load.pixels
	}
	return layoutQuickLook(env.Window(), float64(env.PixelRatio()), pixels, v.actual.Get())
}

func (s *panelState) setQuickLookActual(actual bool) {
	v := s.quickLook
	if !v.open.Get() || v.actual.Get() == actual || (actual && !s.quickLookLayout().HasActual) {
		return
	}
	if !actual {
		// Leaving 1:1 unmounts the unscaled layer, which loads again next time.
		load := v.load.Get()
		load.sharp = false
		v.load.Set(load)
	}
	v.offset = core.Point{}
	v.actual.Set(actual)
}

// scrollQuickLookPages scrolls an image taller than the viewer and reports
// whether there was one, so the keys otherwise keep moving the selection.
func (s *panelState) scrollQuickLookPages(pages float64) bool {
	v := s.quickLook
	if !v.open.Get() {
		return false
	}
	layout := s.quickLookLayout()
	if layout.Image.Size.Height <= layout.Body.Size.Height {
		return false
	}
	step := core.Points(pages) * layout.Body.Size.Height * 0.9
	s.scrollQuickLookTo(core.Point{X: v.offset.X, Y: v.offset.Y + step})
	return true
}

func (s *panelState) scrollQuickLookTo(at core.Point) {
	v := s.quickLook
	layout := s.quickLookLayout()
	at.X = min(max(at.X, 0), max(layout.Image.Size.Width-layout.Body.Size.Width, 0))
	at.Y = min(max(at.Y, 0), max(layout.Image.Size.Height-layout.Body.Size.Height, 0))
	if at == v.offset {
		return
	}
	v.offset = at
	v.horizontal.ScrollTo(core.Point{X: at.X}, false)
	v.vertical.ScrollTo(core.Point{Y: at.Y}, false)
}

func (s *panelState) panQuickLook(event core.PanEvent) {
	v := s.quickLook
	switch event.Phase {
	case core.GestureBegan:
		v.panOffset, v.panStart = v.offset, event.PagePosition
	case core.GestureChanged:
		s.scrollQuickLookTo(core.Point{
			X: v.panOffset.X + v.panStart.X - event.PagePosition.X,
			Y: v.panOffset.Y + v.panStart.Y - event.PagePosition.Y,
		})
	}
}

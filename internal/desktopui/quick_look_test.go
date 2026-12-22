package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

func TestQuickLookOpensSettingsScreenshotAndReturns(t *testing.T) {
	rig := startQuickLook(t, nil)
	rig.open("settings")
	if rig.shown != 1 || rig.state().previewOpen.GetUntracked() {
		t.Fatalf("window shown %d times, popover open %v", rig.shown, rig.state().previewOpen.GetUntracked())
	}
	rig.Load("id:quick-look-sharp", core.Size{Width: 484, Height: 448})
	picture := rig.FindMounted("id:quick-look-sharp")
	if picture.Frame.Size != (core.Size{Width: 484, Height: 448}) || picture.Image.Sampling != core.ImageSamplingNearest {
		t.Fatalf("settings screenshot drawn at %+v with sampling %v", picture.Frame.Size, picture.Image.Sampling)
	}
	if got, want := rig.Find("id:quick-look-meta").Text, "484 × 448 · "+presentation.FormatBytes(12_345)+" · 100%"; got != want {
		t.Fatalf("meta = %q, want %q", got, want)
	}
	if rig.searchFocused() {
		t.Fatal("the covered search field kept the keyboard")
	}

	rig.Key("escape")
	if rig.isOpen() || rig.hidden != 1 || rig.closed != 0 {
		t.Fatalf("Escape: open %v, window hidden %d, panel closed %d", rig.isOpen(), rig.hidden, rig.closed)
	}
	if rig.selected() != "settings" {
		t.Fatalf("Escape moved the selection to %q", rig.selected())
	}
	rig.waitSearchFocus("closing the viewer")

	rig.Key("escape")
	if rig.closed != 1 {
		t.Fatalf("second Escape closed the panel %d times", rig.closed)
	}
}

func TestQuickLookEnterPastesOnce(t *testing.T) {
	rig := startQuickLook(t, nil)
	rig.open("tall")
	rig.Key("enter")
	waitForPaste(t, rig.history.fakeHistory, "tall")
	rig.Settle()
	if rig.isOpen() || rig.history.pasteCalls != 1 {
		t.Fatalf("Enter: open %v, pasted %d times", rig.isOpen(), rig.history.pasteCalls)
	}
}

func TestQuickLookSpaceTapStaysAndHoldPeeks(t *testing.T) {
	rig := startQuickLook(t, nil)
	rig.tap()
	if !rig.isOpen() {
		t.Fatal("a tap in the empty search field did not open the viewer")
	}
	rig.pass(time.Second)
	if !rig.isOpen() {
		t.Fatal("the viewer closed after a tap")
	}
	rig.tap()
	if rig.isOpen() {
		t.Fatal("a second tap did not close the viewer")
	}
	rig.waitSearchFocus("closing with Space")

	rig.space.press()
	rig.sendSpace()
	rig.pass(quickLookHoldDelay + 50*time.Millisecond)
	if !rig.isOpen() {
		t.Fatal("the viewer closed while Space was held")
	}
	rig.space.release()
	rig.pass(2 * quickLookPollInterval)
	if rig.isOpen() {
		t.Fatal("releasing a held Space left the viewer open")
	}
	if got := rig.Find("id:history-search").Text; got != "" {
		t.Fatalf("Space reached the search query: %q", got)
	}
}

func TestQuickLookIgnoresSpaceRepeats(t *testing.T) {
	rig := startQuickLook(t, nil)
	rig.space.press()
	rig.do(rig.state().pressSpace)
	for range 5 {
		rig.do(func() { searchChange(rig.state())(" ") })
		rig.do(rig.state().pressSpace)
	}
	if !rig.isOpen() || rig.shown != 1 {
		t.Fatalf("repeats toggled the viewer: open %v, shown %d", rig.isOpen(), rig.shown)
	}

	// Closing with Escape while Space is down must not hand the repeats to
	// the search field.
	rig.Key("escape")
	if rig.isOpen() || rig.searchFocused() {
		t.Fatalf("Escape during a hold: open %v, search focused %v", rig.isOpen(), rig.searchFocused())
	}
	rig.space.release()
	rig.pass(2 * quickLookPollInterval)
	rig.waitSearchFocus("releasing Space")
	if rig.isOpen() || rig.shown != 1 {
		t.Fatal("releasing Space reopened the viewer")
	}
}

func TestQuickLookLeavesTypedSpacesAlone(t *testing.T) {
	rig := startQuickLook(t, nil)
	rig.Type("id:history-search", "s")
	rig.space.press()
	rig.Type("id:history-search", " ")
	rig.space.release()
	if got := rig.Find("id:history-search").Text; got != "s " || rig.isOpen() {
		t.Fatalf("space in a query: text %q, viewer open %v", got, rig.isOpen())
	}
	rig.do(func() { rig.state().setQuery("") })
	rig.pass(searchDebounce)

	rig.Key("mod+m")
	rig.WaitFor("id:note-editor-input", 2*time.Second)
	rig.space.press()
	rig.Type("id:note-editor-input", "a b")
	rig.space.release()
	if rig.isOpen() || rig.shown != 0 {
		t.Fatal("a space in the note editor opened the viewer")
	}
}

func TestQuickLookKeepsPopoverForTextAndFiles(t *testing.T) {
	rig := startQuickLook(t, nil)
	for _, id := range []string{"note", "files"} {
		rig.do(func() { rig.state().selectRow(id) })
		rig.tap()
		rig.WaitFor("id:history-preview", 2*time.Second)
		if rig.isOpen() || rig.shown != 0 {
			t.Fatalf("%s opened the image viewer", id)
		}
		rig.Key("escape")
		rig.WaitForGone("id:history-preview", 2*time.Second)
	}
}

func TestQuickLookBackdropClosesOnlyTheViewer(t *testing.T) {
	rig := startQuickLook(t, nil)
	rig.open("settings")
	rig.Press("id:quick-look-meta")
	rig.Press("id:quick-look-image")
	if !rig.isOpen() {
		t.Fatal("a click inside the card closed the viewer")
	}
	rig.PressAt("id:quick-look", core.Point{X: 4, Y: 4})
	if rig.isOpen() || rig.closed != 0 {
		t.Fatalf("backdrop: open %v, panel closed %d", rig.isOpen(), rig.closed)
	}
}

func TestQuickLookButtonIsIsolatedFromTheRow(t *testing.T) {
	rig := startQuickLook(t, func(rig *quickLookRig, _ *Model) {
		rig.history.panelOptions.Behavior = presentation.PanelBehavior{SingleClick: true, DoubleClick: true, Paste: true}
		rig.history.dragFiles = map[string][]string{"settings": {"C:/images/settings.png"}}
	})
	if rig.Exists("id:history-quick-look-tall") {
		t.Fatal("an unselected row shows the button")
	}
	rig.Hover("id:history-row-tall")
	rig.WaitFor("id:history-quick-look-tall", 2*time.Second)
	rig.Hover("id:history-quick-look-tall")
	rig.WaitFor("id:history-quick-look-tall", 2*time.Second)

	rig.Press("id:history-quick-look-settings")
	rig.WaitFor("id:quick-look", 2*time.Second)
	// The second click of a double click lands on the backdrop.
	rig.PressAt("id:quick-look", core.Point{X: 4, Y: 4})
	if !rig.isOpen() {
		t.Fatal("double-clicking the button closed the viewer again")
	}
	rig.pass(singleClickDelay + 50*time.Millisecond)
	time.Sleep(singleClickDelay + 50*time.Millisecond)
	rig.Settle()
	history := rig.history.fakeHistory
	history.mu.Lock()
	pastes, copies := history.pasteCalls, history.copyCalls
	history.mu.Unlock()
	if pastes != 0 || copies != 0 {
		t.Fatalf("the button pasted %d and copied %d times", pastes, copies)
	}
	dragsFiles := func(selector string) bool {
		for v := rig.FindMounted(selector); v != nil; v = v.Parent {
			if v.Props.DragFiles != nil {
				return true
			}
		}
		return false
	}
	if !dragsFiles("id:history-row-settings") {
		t.Fatal("the row itself no longer drags its files")
	}
	if dragsFiles("id:history-quick-look-settings") {
		t.Fatal("dragging the button would drag the row's files")
	}
	rig.PressAt("id:quick-look", core.Point{X: 4, Y: 4})
	if rig.isOpen() {
		t.Fatal("the backdrop stayed blocked after the double-click time")
	}
}

func TestQuickLookButtonCancelsPendingRowClick(t *testing.T) {
	rig := startQuickLook(t, func(rig *quickLookRig, _ *Model) {
		rig.history.panelOptions.Behavior = presentation.PanelBehavior{SingleClick: true, Paste: true}
	})
	rig.do(func() {
		rig.state().clickRow("settings", 1)
		rig.state().openQuickLook("settings", true)
	})
	if !rig.isOpen() || rig.state().pendingClick != nil {
		t.Fatalf("open %v, pending click %v", rig.isOpen(), rig.state().pendingClick)
	}
}

func TestQuickLookZoomAndScrollToBottom(t *testing.T) {
	rig := startQuickLook(t, nil)
	rig.open("tall")
	fit := rig.FindMounted("id:quick-look-image").Frame.Size
	body := rig.FindMounted("id:quick-look-body").Frame.Size
	if fit.Height > body.Height || rig.Exists("id:quick-look-sharp") {
		t.Fatalf("Fit shows %+v in %+v", fit, body)
	}
	rig.Key("mod+=")
	picture := rig.FindMounted("id:quick-look-image").Frame.Size
	if picture != (core.Size{Width: 600, Height: 9000}) {
		t.Fatalf("1:1 shows the image at %+v", picture)
	}
	if rig.FindMounted("id:quick-look-smooth").Style.Opacity != 1 {
		t.Fatal("the scaled picture went away before the unscaled one loaded")
	}
	rig.Load("id:quick-look-sharp", core.Size{Width: 600, Height: 9000})
	if rig.FindMounted("id:quick-look-smooth").Style.Opacity != 0 {
		t.Fatal("the scaled picture still shows under the unscaled one")
	}

	rig.Key("pagedown")
	if offset := rig.FindMounted("id:quick-look-scroll").Offset.Y; offset <= 0 || rig.selected() != "tall" {
		t.Fatalf("Page Down: offset %v, selected %q", offset, rig.selected())
	}
	rig.Key("end")
	bottom := rig.FindMounted("id:quick-look-scroll")
	if want := 9000 - bottom.Frame.Size.Height; bottom.Offset.Y != want {
		t.Fatalf("End scrolled to %v, want the bottom at %v", bottom.Offset.Y, want)
	}
	rig.Key("home")
	if offset := rig.FindMounted("id:quick-look-scroll").Offset.Y; offset != 0 {
		t.Fatalf("Home scrolled to %v", offset)
	}

	rig.DoublePress("id:quick-look-image")
	if rig.state().quickLook.actual.GetUntracked() {
		t.Fatal("double-clicking the image did not return to Fit")
	}
	rig.Press("id:quick-look-actual")
	if !rig.state().quickLook.actual.GetUntracked() {
		t.Fatal("the 1:1 button did nothing")
	}
}

func TestQuickLookPansAndScrollsAtActualSize(t *testing.T) {
	rig := startQuickLook(t, nil)
	rig.open("tall")
	rig.Key("mod+=")
	rig.DragAt("id:quick-look-image", core.Point{X: 300, Y: 400}, core.Point{Y: -120})
	dragged := rig.FindMounted("id:quick-look-scroll").Offset.Y
	if dragged <= 0 || !rig.isOpen() || !rig.state().quickLook.actual.GetUntracked() {
		t.Fatalf("dragging up: offset %v, open %v", dragged, rig.isOpen())
	}
	rig.ScrollTo("id:quick-look-scroll", core.Point{Y: 500})
	if offset := rig.FindMounted("id:quick-look-scroll").Offset.Y; offset != 500 {
		t.Fatalf("scrolling left the offset at %v", offset)
	}
	// Dragging continues from where the wheel or scroll bar left the image.
	rig.DragAt("id:quick-look-image", core.Point{X: 300, Y: 600}, core.Point{Y: 50})
	if offset := rig.FindMounted("id:quick-look-scroll").Offset.Y; offset < 440 || offset >= 500 {
		t.Fatalf("dragging down from 500 scrolled to %v", offset)
	}
	rig.DragAt("id:quick-look-image", core.Point{X: 300, Y: 600}, core.Point{Y: 600})
	if offset := rig.FindMounted("id:quick-look-scroll").Offset.Y; offset != 0 {
		t.Fatalf("dragging past the top scrolled to %v", offset)
	}
}

func TestQuickLookArrowResetsAndClosesOnOtherContent(t *testing.T) {
	rig := startQuickLook(t, nil)
	rig.open("tall")
	rig.Key("mod+=")
	rig.Key("end")
	rig.do(func() {
		rig.state().quickLookLoadFailed(rig.state().quickLookImage().key, errors.New("broken"))
	})
	rig.WaitFor("id:quick-look-failure", 2*time.Second)

	rig.Key("up")
	rig.waitPicture("settings")
	v := rig.state().quickLook
	if rig.selected() != "settings" || v.actual.GetUntracked() || rig.Exists("id:quick-look-failure") {
		t.Fatalf("after Up: selected %q, 1:1 %v, failure %v", rig.selected(), v.actual.GetUntracked(), rig.Exists("id:quick-look-failure"))
	}
	if offset := rig.FindMounted("id:quick-look-scroll").Offset; offset != (core.Point{}) {
		t.Fatalf("the next image kept scroll offset %+v", offset)
	}
	if rig.shown != 1 {
		t.Fatalf("switching images showed the window %d times", rig.shown)
	}

	rig.Key("down")
	rig.Key("down")
	if rig.isOpen() || rig.selected() != "note" || rig.state().previewOpen.GetUntracked() {
		t.Fatalf("on text: open %v, selected %q", rig.isOpen(), rig.selected())
	}
}

func TestQuickLookNeverShowsStaleImages(t *testing.T) {
	rig := startQuickLook(t, nil)
	rig.open("settings")
	stale := rig.state().quickLookImage().key
	release := make(chan struct{})
	rig.history.mu.Lock()
	rig.history.block = map[string]chan struct{}{"tall": release}
	rig.history.mu.Unlock()

	rig.Key("down")
	waitStarted(t, rig, "tall")
	if uri := rig.pictureURI(); uri != "" {
		t.Fatalf("the viewer shows %s while the next image loads", uri)
	}
	rig.do(func() { rig.state().quickLookLoaded(stale, core.Size{Width: 10, Height: 10}, true) })
	rig.do(func() { rig.state().quickLookLoadFailed(stale, errors.New("late failure")) })
	if rig.Exists("id:quick-look-failure") || rig.state().quickLook.load.GetUntracked() != (quickLookLoad{}) {
		t.Fatal("a callback of the previous image changed the current one")
	}

	rig.Key("escape")
	close(release)
	time.Sleep(20 * time.Millisecond)
	rig.Settle()
	if rig.isOpen() || rig.shown != 1 || rig.hidden != 1 {
		t.Fatalf("a late preview reopened the viewer: open %v, shown %d, hidden %d", rig.isOpen(), rig.shown, rig.hidden)
	}
}

func TestQuickLookRetriesFailedLoads(t *testing.T) {
	rig := startQuickLook(t, nil)
	rig.open("settings")
	first := rig.state().quickLookImage().key
	rig.do(func() { rig.state().quickLookLoadFailed(first, errors.New("decode")) })
	rig.WaitFor("text:"+i18n.T(i18n.PreviewImageFailed), 2*time.Second)
	rig.Press("id:quick-look-retry")
	rig.WaitForGone("id:quick-look-failure", 2*time.Second)
	rig.waitPicture("settings")
	if rig.state().quickLookImage().key == first {
		t.Fatal("Retry kept the failed picture mounted")
	}

	rig.Key("escape")
	rig.history.fail("tall", errors.New("database is locked"))
	rig.do(func() { rig.state().selectRow("tall") })
	rig.tap()
	rig.WaitFor("id:quick-look-failure", 2*time.Second)
	rig.history.fail("tall", nil)
	rig.Press("id:quick-look-retry")
	rig.waitPicture("tall")
	if rig.Exists("id:quick-look-failure") {
		t.Fatal("the failure stayed after a successful retry")
	}
}

func TestQuickLookClosesWithThePanel(t *testing.T) {
	cases := map[string]func(*quickLookRig){
		"hidden":     func(rig *quickLookRig) { rig.visible.Set(false) },
		"focus lost": func(rig *quickLookRig) { rig.active.Set(false) },
	}
	for name, leave := range cases {
		t.Run(name, func(t *testing.T) {
			rig := startQuickLook(t, nil)
			rig.space.press()
			rig.sendSpace()
			if !rig.isOpen() {
				t.Fatal("viewer did not open")
			}
			rig.do(func() { leave(rig) })
			if rig.isOpen() || rig.hidden != 1 || rig.state().quickLook.spaceWatch != nil {
				t.Fatalf("open %v, hidden %d, still watching Space %v", rig.isOpen(), rig.hidden, rig.state().quickLook.spaceWatch != nil)
			}
			rig.space.release()
			rig.pass(4 * quickLookPollInterval)
			if rig.isOpen() || rig.shown != 1 {
				t.Fatal("the closed panel reopened the viewer")
			}
		})
	}
}

func TestQuickLookYieldsToDialogs(t *testing.T) {
	rig := startQuickLook(t, nil)
	rig.open("settings")
	rig.Key("delete")
	rig.WaitFor("id:delete-confirm", 2*time.Second)
	if rig.isOpen() {
		t.Fatal("the delete confirmation opened under the viewer")
	}
	rig.Press("id:delete-cancel")
	rig.WaitForGone("id:delete-confirm", 2*time.Second)

	rig.open("settings")
	rig.Key("mod+k")
	rig.WaitFor("text:Ctrl+1–0", 2*time.Second)
	if rig.isOpen() {
		t.Fatal("shortcut help opened under the viewer")
	}
}

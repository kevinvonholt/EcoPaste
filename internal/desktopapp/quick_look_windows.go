//go:build windows

package desktopapp

import (
	"math"
	"time"

	"github.com/ayangweb/EcoPaste/internal/desktopui"
	nativewindows "github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	quickLookSizeInterval = 10 * time.Millisecond
	quickLookSizeRetries  = 12
)

// quickLookReveal shows the viewer window once it has the size of the monitor
// it moves to. Laying out and painting happen while it is still hidden, so a
// close or a second open can arrive before the first one shows. seq makes
// every step of an earlier request do nothing.
type quickLookReveal struct {
	seq     uint64
	place   func() (core.Size, bool)
	sized   func(core.Size) bool
	present func()
	conceal func()
	clear   func()
	later   func(time.Duration, func())
	post    func(func())
}

func (r *quickLookReveal) show() {
	r.seq++
	seq := r.seq
	size, placed := r.place()
	if !placed {
		r.presentNext(seq)
		return
	}
	r.await(seq, size, quickLookSizeRetries)
}

func (r *quickLookReveal) await(seq uint64, size core.Size, retries int) {
	if r.seq != seq {
		return
	}
	if retries > 0 && !r.sized(size) {
		r.later(quickLookSizeInterval, func() { r.await(seq, size, retries-1) })
		return
	}
	r.presentNext(seq)
}

// presentNext waits one engine pass, so the views laid out for the new size
// reach the window ahead of the paint and show commands.
func (r *quickLookReveal) presentNext(seq uint64) {
	r.post(func() {
		if r.seq == seq {
			r.present()
		}
	})
}

// hide conceals the window at once and then empties the frame it keeps, which
// would otherwise flash the last image when the next one shows.
func (r *quickLookReveal) hide() {
	r.seq++
	seq := r.seq
	r.conceal()
	r.post(func() {
		if r.seq == seq {
			r.clear()
		}
	})
}

// openQuickLookWindow opens the hidden viewer window. It never activates, like
// the panel windows, so the app the panel pastes into keeps the foreground and
// the panel keeps receiving the keys.
func openQuickLookWindow(app *core.Scope, handles *panelHandles) *desktopui.QuickLook {
	var window *desktop.Window
	var scope *core.Scope
	reveal := &quickLookReveal{
		later: func(wait time.Duration, run func()) { app.AfterFunc(wait, run) },
		post:  app.Post,
	}
	reveal.place = func() (core.Size, bool) {
		if scope == nil || handles.main == nil {
			return core.Size{}, false
		}
		work, ok := settingsWorkArea(handles.main.Frame(), desktop.Monitors(app))
		if !ok {
			return core.Size{}, false
		}
		desktop.SetWindowLevel(scope, desktop.WindowLevelFloating)
		desktop.SetWindowFrame(scope, core.WindowFrame{
			X: work.Origin.X, Y: work.Origin.Y,
			Width: work.Size.Width, Height: work.Size.Height, Move: true,
		})
		return work.Size, true
	}
	reveal.sized = func(size core.Size) bool {
		got := scope.Env().Window()
		return math.Abs(float64(got.Width-size.Width)) <= 1 && math.Abs(float64(got.Height-size.Height)) <= 1
	}
	reveal.present = func() {
		if window == nil || handles.main == nil || !handles.main.Visible() {
			return
		}
		hwnd := panelNativeHandle(window)
		nativewindows.OwnPanelWindow(hwnd, panelNativeHandle(handles.main))
		nativewindows.PaintHiddenPanelWindow(hwnd)
		window.Show()
	}
	reveal.conceal = func() {
		if window != nil {
			window.Hide()
		}
	}
	reveal.clear = func() { nativewindows.PaintHiddenPanelWindow(panelNativeHandle(window)) }

	viewer := desktopui.NewQuickLook(app, reveal.show, reveal.hide)
	window = desktop.OpenPanel(app, desktop.PanelOptions{
		Width:       core.Points(desktopui.PanelMainWidth),
		Height:      core.Points(desktopui.PanelMainHeight),
		Transparent: true,
		NoAnimation: true,
		NoActivate:  true,
	}, func(cx *core.Scope) core.Node {
		scope = cx
		return viewer.View(cx)
	})
	if window == nil {
		return nil
	}
	window.Hide()
	return viewer
}

func panelSpacePress() desktopui.SpacePress {
	return desktopui.SpacePress(nativewindows.PanelSpaceState())
}

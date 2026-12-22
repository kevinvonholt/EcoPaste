package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func panelMainRoot(cx *core.Scope, state *panelState, model Model) core.Node {
	cx.Effect(func() {
		i18n.Watch(cx)
		cx.SetTitle(i18n.T(i18n.PanelHistoryLabel))
	})
	language := i18n.Current()
	cx.Effect(func() {
		next := i18n.Watch(cx)
		if next == language {
			return
		}
		language = next
		state.resetPreview()
	})
	focused := false
	revealed := false
	active := func() bool {
		if model.PanelActive != nil {
			// A non-activating platform panel reports keyboard ownership
			// itself; the OS lifecycle may stay Active after it lost the
			// foreground for real, so it cannot be the source of truth.
			return model.PanelActive.Get()
		}
		return cx.Env().Lifecycle() == core.LifecycleActive
	}
	// The opening reset and fade belong to the window being revealed. A pinned
	// panel that loses and regains keyboard ownership stays visible the whole
	// time, so treating that focus change as a reveal replays the opacity
	// animation and reloads the list for no reason.
	cx.Effect(func() {
		visible := false
		if model.PanelVisible != nil {
			visible = model.PanelVisible.Get()
		} else {
			visible = active()
		}
		if visible {
			if revealed {
				return
			}
			revealed = true
			state.refreshDisplay()
			state.openPanel()
			state.requestPanelFadeIn(cx)
			return
		}
		if revealed {
			revealed = false
			state.fadePending = false
			state.dismissQuickLook()
		}
	})
	cx.Effect(func() {
		if active() {
			if focused {
				return
			}
			focused = true
			state.startKeyHintPolling(cx)
			// Pressing the Quick Look button also re-engages a pinned panel,
			// whose search field must not take keys the viewer covers.
			if state.searchRef != nil && !state.quickLook.open.GetUntracked() {
				state.searchRef.Focus()
			}
			return
		}
		if !focused {
			return
		}
		focused = false
		if model.PanelActive != nil || cx.Env().Lifecycle() == core.LifecycleInactive {
			state.stopKeyHintPolling()
			state.closeTransient()
			if !state.pinned.Get() {
				state.fadePending = false
				if model.OnFocusLost != nil {
					model.OnFocusLost()
				}
			}
		}
	})
	// A cold open waits for the first history page before fading in; see
	// requestPanelFadeIn. Runs the deferred fade once that page lands.
	cx.Effect(func() {
		state.settlePendingPanelFade(cx)
	})
	bindPanelShortcuts(cx, state)
	colors := ui.ColorsOf(cx)
	card := core.View{
		TestID: "panel-card",
		Style: core.Style{
			Width:     core.Pct(100),
			FlexGrow:  1,
			Direction: core.Column,
			MinWidth:  core.Pt(0),
			MinHeight: core.Pt(0),
		},
		Children: []core.Node{
			panelHeader(cx, state),
			panelListArea(cx, state),
			panelFooter(cx, state),
			panelDialogs(cx, state),
		},
	}
	// Each panel window is a transparent surface sized exactly to its rounded
	// card, and Windows draws no system shadow around a transparent panel.
	// NSGo clips view box shadows to the window rectangle, so an outer shadow
	// on the card would only show through the corner gaps between the rounded
	// card and the rectangular window bounds as dark right-angle wedges. The
	// card keeps its rounded fill and border without a clipped outer shadow.
	surfaceStyle := ui.Themed(cx, func() core.Style {
		return core.Style{
			Background:  panelCardSurface(colors.Now(), cx.Dark()),
			BorderColor: colors.Border(),
		}
	})
	surface := core.View{
		TestID: "panel-surface",
		Style: core.Style{
			Width:        core.Pct(100),
			FlexGrow:     1,
			Direction:    core.Column,
			CornerRadius: panelCardRadius,
			BorderCurve:  core.BorderCurveContinuous,
			BorderWidth:  panelSurfaceBorder,
			Overflow:     core.Hidden,
			MinWidth:     core.Pt(0),
			MinHeight:    core.Pt(0),
		},
		Desktop:   core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		StyleFunc: surfaceStyle,
		Children:  []core.Node{card},
	}
	anchor := core.View{
		TestID: "group-prompt-anchor",
		Style: core.Style{
			Position: core.Absolute,
			Right:    core.Pt(9),
			Top:      core.Pt(0),
			Width:    core.Pt(1),
			Height:   core.Pt(1),
		},
		PointerEvents: core.PointerEventsNone,
		Ref:           &state.groupPromptAnchor,
	}
	return core.View{
		TestID: "panel-root",
		Style: core.Style{
			Width:     core.Pct(100),
			Height:    core.Pct(100),
			Direction: core.Column,
			Animated:  state.panelFadeStyle,
		},
		Children: []core.Node{
			surface,
			state.notices.toasts(ui.ToastBottom, 30, "panel-notices"),
			anchor,
			panelGroupPrompt(cx, state),
		},
	}
}

func panelCapsuleRoot(cx *core.Scope, state *panelState) core.Node {
	colors := ui.ColorsOf(cx)
	fadeStyle := state.capsuleFadeStyleFor(cx)
	// The capsule window is the same size-to-content transparent panel as the
	// main card; it draws no outer shadow for the same clipped-corner reason.
	railStyle := ui.Themed(cx, func() core.Style {
		p := colors.Now()
		return core.Style{
			Background:  panelCapsuleRailSurface(p, cx.Dark()),
			BorderColor: p.Border,
		}
	})
	return core.View{
		TestID: "panel-capsule-rail",
		Style: core.Style{
			Width:        core.Pct(100),
			Height:       core.Pct(100),
			CornerRadius: panelCapsuleSurfaceRadius,
			BorderCurve:  core.BorderCurveContinuous,
			BorderWidth:  panelSurfaceBorder,
			Animated:     fadeStyle,
		},
		StyleFunc: railStyle,
		Children:  []core.Node{panelCapsules(cx, state)},
	}
}

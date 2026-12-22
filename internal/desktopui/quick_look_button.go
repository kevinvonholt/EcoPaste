package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const quickLookButtonSize = 24

// historyRowQuickLook is the button that opens the selected or hovered image
// at its original size. It must stay a sibling of the row's pressable: NSGo
// starts a file drag from the nearest ancestor that offers one, and counts a
// press inside the pressable as a click on the row.
func historyRowQuickLook(cx *core.Scope, state *panelState, item presentation.HistoryRow) core.Node {
	if state.quickLook.host == nil || !quickLookRow(item) {
		return nil
	}
	label := func() string { return i18n.T(i18n.PreviewQuickLook) }
	white := core.RGB(0xFFFFFF)
	black := core.RGB(0x000000)
	return core.Show{
		When: func() bool {
			return state.selectedID.Get() == item.ID || state.hoveredID.Get() == item.ID
		},
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				Style: core.Style{Position: core.Absolute, Right: core.Pt(0), Top: core.Pt(0)},
				Children: []core.Node{ui.Tooltip{
					TextFunc:  label,
					Placement: core.PlaceBottom,
					Trigger: base.Button{
						LabelFunc: label,
						TestID:    "history-quick-look-" + item.ID,
						NoFocus:   true,
						OnPress:   func(core.PressEvent) { state.openQuickLook(item.ID, true) },
						Style: core.Style{
							Width:          core.Pt(quickLookButtonSize),
							Height:         core.Pt(quickLookButtonSize),
							CornerRadius:   iconButtonCornerRadius,
							BorderCurve:    core.BorderCurveContinuous,
							AlignItems:     core.AlignCenter,
							JustifyContent: core.JustifyCenter,
							Background:     ui.Alpha(black, 0.55),
							Hover:          &core.Style{Background: ui.Alpha(black, 0.7)},
							Pressed:        &core.Style{Background: ui.Alpha(black, 0.82)},
						},
						Children: []core.Node{ui.IconOf(iconQuickLook, 14, func() core.Color { return white })},
					},
				}},
			}
		},
	}
}

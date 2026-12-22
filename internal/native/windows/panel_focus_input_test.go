//go:build windows

package windows

import "testing"

func TestPanelModifiersAfterOpeningHotkey(t *testing.T) {
	for _, tc := range []struct {
		name               string
		opened, held, want uint32
	}{
		{"released Alt+C", panelSideAltL, 0, 0},
		{"released Ctrl+Alt+K", panelSideCtrlL | panelSideAltL, 0, 0},
		{"released right Win", panelSideWinR, 0, 0},
		{"still holding Ctrl", panelSideCtrlL | panelSideAltL, panelSideCtrlL, panelModCtrl},
		{"still holding Alt", panelSideAltR, panelSideAltR, panelModAlt},
		{"changed sides", panelSideShiftR, panelSideShiftL, panelModShift},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := modifierMask(tc.opened)
			p := PanelFocus{modBits: tc.opened, mods: before}
			changed := p.reconcileModifiers(tc.held)
			if p.mods != tc.want || p.modBits != tc.held || changed != (before != tc.want) {
				t.Fatalf("mask=%x held=%x changed=%v", p.mods, p.modBits, changed)
			}
			p.reconcileModifiers(panelSideWinR)
			if !p.reconcileModifiers(0) || p.mods != 0 {
				t.Fatal("missed Win release after re-engaging a pinned panel")
			}
		})
	}
}

func TestSpaceForwardsAsKeyNotChar(t *testing.T) {
	if forwardsKeyAsChar(0x20) {
		t.Fatal("space must be forwarded as a key so NSGo's keymap can toggle the preview")
	}
	if isTextCandidateKey(0x20) {
		t.Fatal("space must not trigger the IME real-activation path")
	}
	for _, vk := range []uint32{'A', '1', 0xBA, 0xDC} {
		if !forwardsKeyAsChar(vk) {
			t.Fatalf("text key 0x%X stopped using direct WM_CHAR forwarding", vk)
		}
	}
}

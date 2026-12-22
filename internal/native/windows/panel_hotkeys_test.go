//go:build windows

package windows

import "testing"

func TestPanelYieldsOnlyRegisteredHotkeys(t *testing.T) {
	defer SetPanelHotKeys(nil)
	SetPanelHotKeys([]string{"control+alt+k", "ctrl+shift+enter", "f8", "ctrl+="})
	snapshot := panelHotKeys.Load()
	for _, tc := range []struct {
		vk, mods uint32
		want     bool
	}{
		{'K', panelModCtrl | panelModAlt, true}, {'K', panelModCtrl, false},
		{'K', panelModCtrl | panelModAlt | panelModShift, false},
		{0x0D, panelModCtrl | panelModShift, true}, {0x0D, 0, false},
		{0x77, 0, true}, {0xBB, panelModCtrl, true}, {'V', panelModCtrl, false},
	} {
		if snapshot.matches(tc.vk, tc.mods) != tc.want {
			t.Fatalf("wrong pass-through for %+v", tc)
		}
	}
	SetPanelHotKeys(nil)
	if panelHotKeys.Load().matches('K', panelModCtrl|panelModAlt) {
		t.Fatal("released hotkey still passed through")
	}
}

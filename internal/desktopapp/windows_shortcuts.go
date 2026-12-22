//go:build windows

package desktopapp

import (
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

// foregroundBlocksShortcuts identifies the frontmost app only when some app
// opted out. An app Windows will not identify keeps the shortcuts working.
func foregroundBlocksShortcuts(policy *sourceapp.Policy, foreground func() (id, name string)) bool {
	if !policy.HasShortcutBlocks() {
		return false
	}
	id, _ := foreground()
	return policy.BlocksShortcuts(id)
}

func startWindowsWinV(onPress func()) (func(), error) {
	takeover, err := windows.StartWinVTakeover(onPress)
	if err != nil {
		return nil, err
	}
	return takeover.Stop, nil
}

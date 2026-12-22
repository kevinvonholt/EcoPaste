//go:build windows || linux

package desktopapp

import (
	"fmt"
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
)

const winVShortcutLabel = "Win+V"

// winVStarter makes the platform answer Win+V with onPress, on any goroutine,
// until stop is called. The shell reserves Win+V on Windows, so it cannot be
// registered like the other global shortcuts.
type winVStarter func(onPress func()) (stop func(), err error)

// enableWinV gives the shell its platform's Win+V support and applies the
// stored option. The other global shortcuts keep their registration.
func (s *shell) enableWinV(start winVStarter) {
	s.startWinV = start
	if s.hotkeyOwner != nil {
		// registerWinV logs the cause; startup continues without the takeover.
		_ = s.registerWinV(s.hotkeyOwner, s.shortcuts)
	}
}

// registerWinV ties the takeover to the scope that owns the other global
// shortcuts, so recording, rebinding, a restored backup and quitting release
// all of them together. A press still queued when the owner goes away is
// dropped with it.
func (s *shell) registerWinV(owner *core.Scope, bindings settings.Shortcuts) error {
	if !bindings.WinV || s.startWinV == nil {
		return nil
	}
	action := s.guardShortcut(s.openClipboardShortcut)
	stop, err := s.startWinV(func() { owner.Post(action) })
	if err != nil {
		slog.Error("start Win+V takeover", "module", "desktopapp.hotkey", "error", err)
		return fmt.Errorf(i18n.T(i18n.ShortcutRegister), winVShortcutLabel)
	}
	owner.Run(func() { owner.Cleanup(stop) })
	return nil
}

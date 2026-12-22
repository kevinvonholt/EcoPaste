package desktopapp

import (
	"fmt"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

// winVShortcutID names the Win+V option among the changed shortcuts reported
// to the shell.
const winVShortcutID = "winV"

// applyWinV stores the Win+V option and restores the previous choice when the
// platform refuses the takeover.
func (s *desktopSettings) applyWinV(value any) error {
	enabled, ok := value.(bool)
	if !ok {
		return fmt.Errorf(i18n.T(i18n.ErrorUnknownSetting), presentation.WinVPath)
	}
	previous := s.store.Snapshot().Shortcuts.WinV
	next, err := s.store.Update(winVPatch(enabled))
	if err != nil {
		return err
	}
	if previous != enabled && s.onShortcuts != nil {
		if err := s.onShortcuts(next.Shortcuts, winVShortcutID); err != nil {
			return s.restoreWinV(enabled, previous, err)
		}
	}
	s.notifyChanged()
	return nil
}

func (s *desktopSettings) restoreWinV(rejected, previous bool, cause error) error {
	// A restored backup may have replaced the option while the platform
	// answered; its newer choice stays.
	if s.store.Snapshot().Shortcuts.WinV != rejected {
		return cause
	}
	restored, err := s.store.Update(winVPatch(previous))
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.ShortcutRestore), cause, err)
	}
	if err := s.onShortcuts(restored.Shortcuts, winVShortcutID); err != nil {
		return fmt.Errorf(i18n.T(i18n.ShortcutRestoreRegister), cause, err)
	}
	return cause
}

func winVPatch(enabled bool) map[string]any {
	return map[string]any{"shortcuts": map[string]any{"winV": enabled}}
}

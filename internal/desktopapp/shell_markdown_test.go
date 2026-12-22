//go:build windows || linux

package desktopapp

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMarkdownShortcutIsUnassignedUntilConfigured(t *testing.T) {
	app, store, config, desktopShell, toggles := newShortcutSettingsApp(t, nsgotest.HotKeyTaken("ctrl+alt+k"))
	exports := 0
	desktopShell.saveMarkdown = func() { exports++ }
	if got := store.Snapshot().Shortcuts.SaveMarkdown; got != "" {
		t.Fatalf("default Markdown shortcut = %q", got)
	}

	err := applyDesktopSetting(t, app, config, "shortcuts.saveMarkdown", "Control+Alt+K")
	if err == nil || err.Error() != i18n.Tf(i18n.ShortcutOccupied, "Control+Alt+K") {
		t.Fatalf("apply error = %v, want occupied message", err)
	}
	if got := store.Snapshot().Shortcuts.SaveMarkdown; got != "" || desktopShell.shortcuts.SaveMarkdown != "" {
		t.Fatalf("rejected shortcut was kept: stored %q, shell %q", got, desktopShell.shortcuts.SaveMarkdown)
	}
	if err := applyDesktopSetting(t, app, config, "shortcuts.saveMarkdown", "Alt+C"); err == nil {
		t.Fatal("the shortcut of another action was accepted")
	}

	if err := applyDesktopSetting(t, app, config, "shortcuts.saveMarkdown", "Control+Alt+M"); err != nil {
		t.Fatal(err)
	}
	blocked := true
	desktopShell.shortcutsBlocked = func() bool { return blocked }
	app.HotKey("ctrl+alt+m")
	if exports != 0 {
		t.Fatal("an excluded foreground application triggered a Markdown export")
	}
	blocked = false
	app.HotKey("ctrl+alt+m")
	if exports != 1 || len(toggles) != 0 {
		t.Fatalf("Markdown shortcut ran %d exports and %d panel toggles", exports, len(toggles))
	}
	app.HotKey("alt+c")
	waitToggle(t, toggles)
	if exports != 1 {
		t.Fatal("the panel shortcut exported the clipboard")
	}
}

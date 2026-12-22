//go:build windows

package desktopapp

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

func TestForegroundBlocksShortcutsOnlyForExcludedApps(t *testing.T) {
	policy := sourceapp.NewPolicy()
	policy.Apply(sourceapp.Permission{AppID: `C:\Apps\Quiet.exe`, Mode: sourceapp.ModeBlockWake, Origin: sourceapp.OriginUser})
	if foregroundBlocksShortcuts(policy, func() (string, string) {
		t.Fatal("the foreground app was looked up without an exclusion")
		return "", ""
	}) {
		t.Fatal("shortcuts are blocked without an exclusion")
	}

	policy.Apply(sourceapp.Permission{AppID: `C:\Games\Game.exe`, Mode: sourceapp.ModeBlockShortcuts, Origin: sourceapp.OriginUser})
	for id, want := range map[string]bool{
		`C:\Games\Game.exe`:         true,
		`c:\games\GAME.exe`:         true,
		`C:\Games\GameLauncher.exe`: false,
		`D:\Games\Game.exe`:         false,
		`C:\Apps\Quiet.exe`:         false,
		"":                          false,
	} {
		if got := foregroundBlocksShortcuts(policy, func() (string, string) { return id, "" }); got != want {
			t.Errorf("shortcuts blocked for %q = %v, want %v", id, got, want)
		}
	}
}

func TestWindowsSourceAppsSaveShortcutRuleWithoutTouchingCapture(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	policy := sourceapp.NewPolicy()
	apps := &windowsSourceApps{db: db, policy: policy}
	const game = `C:\Games\Game.exe`
	if err := apps.SetMode(t.Context(), game, "Game", sourceapp.ModeBlockShortcuts); err != nil {
		t.Fatal(err)
	}
	if !policy.BlocksShortcuts(game) || policy.BlocksCapture(game) || policy.BlocksWake(game) {
		t.Fatal("the live policy does not hold exactly the shortcut rule")
	}
	stored, err := db.ListSourceAppPermissions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	reloaded := sourceapp.NewPolicy()
	reloaded.Replace(stored)
	if !reloaded.BlocksShortcuts(game) || reloaded.BlocksCapture(game) {
		t.Fatalf("stored permissions = %+v", stored)
	}
}

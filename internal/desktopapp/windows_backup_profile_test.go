//go:build windows

package desktopapp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestDailyRestoreKeepsLocalIntegration(t *testing.T) {
	paths := &storage.Paths{State: t.TempDir(), Config: t.TempDir()}
	dir := filepath.Join(paths.State, storage.PendingBackupDir, "config")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{false, true} {
		local := settings.Default()
		local.General.AutoStart, local.Shortcuts.WinV = enabled, enabled
		data, err := json.Marshal(local)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(paths.Config, settings.FileName), data, 0600); err != nil {
			t.Fatal(err)
		}
		patch := map[string]any{"general": map[string]any{"autoStart": !enabled}, "shortcuts": map[string]any{"winV": !enabled, "saveMarkdown": "Control+Alt+M"}}
		incoming, err := json.Marshal(patch)
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dir, settings.FileName)
		if err := os.WriteFile(target, incoming, 0600); err != nil {
			t.Fatal(err)
		}
		if err := prepareDailySettings(paths); err != nil {
			t.Fatal(err)
		}
		out, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		var got settings.Settings
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatal(err)
		}
		if got.General.AutoStart != enabled || got.Shortcuts.WinV != enabled || got.Shortcuts.SaveMarkdown != "Control+Alt+M" {
			t.Fatal("local integration or imported shortcut lost")
		}
	}
}

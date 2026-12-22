//go:build windows

package desktopapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/ayangweb/EcoPaste/internal/atomicfile"
	"github.com/ayangweb/EcoPaste/internal/backup"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

// A history transfer must not register a second app at login or turn on
// native Win+V over a remap already in use on this machine.
func keepLocalIntegration(patch map[string]any, local settings.Settings) {
	set := func(section, field string, enabled bool) {
		values, ok := patch[section].(map[string]any)
		if !ok {
			if _, exists := patch[section]; exists {
				return
			}
			values = make(map[string]any)
			patch[section] = values
		}
		values[field] = enabled
	}
	set("general", "autoStart", local.General.AutoStart)
	set("shortcuts", "winV", local.Shortcuts.WinV)
}

// Do this before the database swap, including recovery after a restart.
// Only the extracted copy of settings is changed, never the archive.
func applyWindowsPendingImport(ctx context.Context, paths *storage.Paths) (backup.ImportResult, bool, error) {
	if core.App().ID == storage.DailyBundleID {
		if err := prepareDailySettings(paths); err != nil {
			return backup.ImportResult{}, false, err
		}
	}
	return backup.ApplyPendingImport(ctx, paths)
}

func prepareDailySettings(paths *storage.Paths) error {
	staged := filepath.Join(paths.State, storage.PendingBackupDir, "config", settings.FileName)
	data, err := os.ReadFile(staged)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var patch map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&patch); err != nil || patch == nil {
		return i18n.Error(i18n.BackupSettingsObject)
	}
	var local settings.Settings
	data, err = os.ReadFile(filepath.Join(paths.Config, settings.FileName))
	if err == nil {
		if err = json.Unmarshal(data, &local); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	keepLocalIntegration(patch, local)
	data, err = json.MarshalIndent(patch, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(staged, data, 0o644)
}

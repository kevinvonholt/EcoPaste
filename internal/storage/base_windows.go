//go:build windows

package storage

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/nsgo/core"
)

// The portable daily build must never follow the installed application's
// storage.json, even when the user has relocated the official data directory.
const DailyBundleID = "com.kevinvonholt.eco-paste.daily"

func platformBaseDir() (string, error) {
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" {
		var err error
		dir, err = os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf("resolve local application data: %w", err)
		}
	}
	id := core.App().ID
	if id != "" && (!filepath.IsLocal(id) || filepath.Base(id) != id) {
		return "", fmt.Errorf("invalid storage bundle ID %q", id)
	}
	return windowsDataBase(dir, id), nil
}

func windowsDataBase(dir, bundleID string) string {
	switch bundleID {
	case "", ReleaseBundleID, DevelopmentBundleID:
		return filepath.Join(dir, ReleaseBundleID)
	}
	return filepath.Join(dir, bundleID)
}

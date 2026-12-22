package database

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

// The rule must also fit tables whose CHECK predates combined modes.
func TestSourceAppPermissionsStoreShortcutRule(t *testing.T) {
	for _, constrained := range []bool{false, true} {
		ctx := t.Context()
		db := openTestDB(t)
		if constrained {
			if _, err := db.sql.ExecContext(ctx, `ALTER TABLE clipboard_app_permissions ADD `+modeCheck); err != nil {
				t.Fatal(err)
			}
		}
		want := sourceapp.Permission{
			AppID: `C:\Games\Game.exe`, Mode: sourceapp.ModeBlockShortcuts | sourceapp.ModeBlockCapture, Origin: sourceapp.OriginUser,
		}
		if err := db.SaveSourceAppPermission(ctx, want.AppID, want.Mode, want.Origin); err != nil {
			t.Fatal(err)
		}
		backup := openTestDB(t)
		if _, err := backup.MergeBackup(ctx, db); err != nil {
			t.Fatal(err)
		}
		for name, source := range map[string]*DB{"saved": db, "merged": backup} {
			if got, err := source.ListSourceAppPermissions(ctx); err != nil || len(got) != 1 || got[0] != want {
				t.Fatalf("%s permissions = %+v, %v, want %+v", name, got, err, want)
			}
		}
	}
}

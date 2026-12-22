package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWinVIsOffUntilChosen(t *testing.T) {
	if Default().Shortcuts.WinV {
		t.Fatal("Win+V is on by default")
	}
	// A profile written before the option existed keeps its bindings.
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(`{"shortcuts":{"openClipboard":"Alt+J","openPreference":""}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts; got != (Shortcuts{OpenClipboard: "Alt+J"}) {
		t.Fatalf("shortcuts = %+v", got)
	}

	if _, err := store.Update(map[string]any{"shortcuts": map[string]any{"winV": true}}); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Snapshot().Shortcuts; got != (Shortcuts{OpenClipboard: "Alt+J", WinV: true}) {
		t.Fatalf("reopened shortcuts = %+v", got)
	}
	if _, err := store.Update(map[string]any{"shortcuts": map[string]any{"winV": "yes"}}); err == nil {
		t.Fatal("a non-boolean option was accepted")
	}
}

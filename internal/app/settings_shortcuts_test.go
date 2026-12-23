package app

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestNormalizeShortcut(t *testing.T) {
	valid := []string{"Alt+C", "Command+Shift+K", "Control+Alt+Delete", "F5", "Alt+ArrowUp"}
	for _, value := range valid {
		if got, err := normalizeShortcut(value); err != nil || got != value {
			t.Errorf("normalizeShortcut(%q) = %q, %v", value, got, err)
		}
	}
	invalid := []string{"C", "Shift+C", "Hyper+C", "Alt+Nope", "Command+Shift+"}
	for _, value := range invalid {
		if _, err := normalizeShortcut(value); err == nil {
			t.Errorf("normalizeShortcut(%q) accepted an invalid shortcut", value)
		}
	}
	if got, err := normalizeShortcut("  "); err != nil || got != "" {
		t.Errorf("empty shortcut = %q, %v", got, err)
	}
}

func TestSettingsModelAppliesShortcutAndRejectsDuplicate(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	changed := 0
	model.onShortcutsChanged = func(string) error { changed++; return nil }
	if err := model.Apply("shortcuts.openClipboard", "Command+Shift+K"); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard; got != "Command+Shift+K" {
		t.Errorf("open clipboard = %q", got)
	}
	if changed != 1 {
		t.Errorf("changed = %d", changed)
	}
	if err := model.Apply("shortcuts.openPreference", " command+shift+k "); err == nil {
		t.Fatal("duplicate shortcut was accepted")
	}
	if err := model.Apply("shortcuts.openClipboard", ""); err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard; got != "" {
		t.Errorf("cleared shortcut = %q", got)
	}
}

func TestSettingsModelRollsBackShortcutWhenRebindFails(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	attempts := make([]string, 0, 2)
	model.onShortcutsChanged = func(changed string) error {
		if changed != "openClipboard" {
			t.Errorf("changed key = %q", changed)
		}
		current := store.Snapshot().Shortcuts.OpenClipboard
		attempts = append(attempts, current)
		if current == "Command+Shift+K" {
			return errors.New("快捷键已被占用")
		}
		return nil
	}
	before := store.Snapshot().Shortcuts.OpenClipboard
	if err := model.Apply("shortcuts.openClipboard", "Command+Shift+K"); err == nil {
		t.Fatal("rebind failure was ignored")
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard; got != before {
		t.Errorf("shortcut = %q, want rollback to %q", got, before)
	}
	if len(attempts) != 2 || attempts[0] != "Command+Shift+K" || attempts[1] != before {
		t.Errorf("rebind attempts = %v", attempts)
	}
}

func TestSettingsModelFailedShortcutKeepsNewerStoreChoice(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	attempts := 0
	model.onShortcutsChanged = func(string) error {
		attempts++
		if _, err := store.Update(map[string]any{"shortcuts": map[string]any{
			"openClipboard": "Alt+V",
		}}); err != nil {
			t.Fatal(err)
		}
		return errors.New("registration superseded")
	}
	if err := model.Apply("shortcuts.openClipboard", "Command+Shift+K"); err == nil {
		t.Fatal("superseded registration was accepted")
	}
	if got := store.Snapshot().Shortcuts.OpenClipboard; got != "Alt+V" {
		t.Fatalf("rollback overwrote the newer store choice: %q", got)
	}
	if attempts != 1 {
		t.Fatalf("stale rollback registered another binding: %d attempts", attempts)
	}
}

func markdownShortcutStore(t *testing.T) *settings.Store {
	t.Helper()
	initial := settings.Default()
	initial.Shortcuts.SaveMarkdown = "Control + Alt + M"
	initial.Shortcuts.WinV = true
	store, err := settings.OpenInitial(filepath.Join(t.TempDir(), settings.FileName), initial)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestMacShortcutTakesPrecedenceOverImportedMarkdown(t *testing.T) {
	for _, key := range []string{"openClipboard", "openPreference"} {
		t.Run(key, func(t *testing.T) {
			store := markdownShortcutStore(t)
			model := newSettingsModel(store)
			initial := store.Snapshot().Shortcuts
			for _, combo := range []string{"Alt+V", ""} {
				if err := model.Apply("shortcuts."+key, combo); err != nil {
					t.Fatal(err)
				}
				if store.Snapshot().Shortcuts.SaveMarkdown != initial.SaveMarkdown {
					t.Fatal("unrelated edit erased the imported shortcut")
				}
			}
			const combo = "control+alt+m"
			var registered string
			model.onShortcutsChanged = func(changed string) error {
				registered = changed
				if store.Snapshot().Shortcuts.SaveMarkdown != "" {
					t.Fatal("hidden shortcut still assigned at registration")
				}
				return nil
			}
			if err := model.Apply("shortcuts."+key, combo); err != nil {
				t.Fatal(err)
			}
			reopened, err := settings.Open(store.Path())
			if err != nil {
				t.Fatal(err)
			}
			got := reopened.Snapshot().Shortcuts
			if registered != key || got.Binding(key) != combo || got.SaveMarkdown != "" || !got.WinV {
				t.Fatalf("registered %q, persisted %+v", registered, got)
			}
		})
	}
}

func TestMacShortcutRollbackRestoresDisplacedMarkdown(t *testing.T) {
	store := markdownShortcutStore(t)
	before := store.Snapshot().Shortcuts
	model := newSettingsModel(store)
	taken := errors.New("shortcut taken")
	attempts := 0
	model.onShortcutsChanged = func(string) error {
		attempts++
		if attempts == 1 {
			return taken
		}
		if got := store.Snapshot().Shortcuts; got != before {
			t.Fatalf("incomplete rollback before rebind: %+v", got)
		}
		return nil
	}
	if err := model.Apply("shortcuts.openPreference", "Control+Alt+M"); !errors.Is(err, taken) {
		t.Fatalf("expected registration failure, got %v", err)
	}
	if err := store.Reload(); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 || store.Snapshot().Shortcuts != before {
		t.Fatalf("after %d attempts: %+v", attempts, store.Snapshot().Shortcuts)
	}
}

func TestMacShortcutRollbackKeepsNewerMarkdown(t *testing.T) {
	store := markdownShortcutStore(t)
	model := newSettingsModel(store)
	want := store.Snapshot().Shortcuts
	want.SaveMarkdown = "Alt+N"
	taken := errors.New("shortcut taken")
	model.onShortcutsChanged = func(string) error {
		if store.Snapshot().Shortcuts.OpenClipboard == want.OpenClipboard {
			return nil
		}
		if _, err := store.Update(map[string]any{"shortcuts": map[string]any{"saveMarkdown": want.SaveMarkdown}}); err != nil {
			t.Fatal(err)
		}
		return taken
	}
	if err := model.Apply("shortcuts.openClipboard", "Control+Alt+M"); !errors.Is(err, taken) {
		t.Fatalf("expected registration failure, got %v", err)
	}
	if got := store.Snapshot().Shortcuts; got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestMacMarkdownOnlyMergeDoesNotSupersedeNewerRegistration(t *testing.T) {
	store := markdownShortcutStore(t)
	var outcome backupMergeOutcome
	patch := map[string]any{"shortcuts": map[string]any{"saveMarkdown": "Alt+C"}}
	if _, err := store.UpdateWithShortcuts(patch, outcome.shortcuts.reconcile); err != nil {
		t.Fatal(err)
	}
	superseded := &hotKeyRegistrationError{failed: map[string]hotKeyFailure{
		"openClipboard": {combo: "Alt+C", message: "superseded"},
	}}
	attempts := 0
	err := outcome.reloadShortcuts(store, func() error {
		attempts++
		if _, err := store.Update(map[string]any{"shortcuts": map[string]any{"openClipboard": "Alt+V"}}); err != nil {
			t.Fatal(err)
		}
		return superseded
	})
	got := store.Snapshot().Shortcuts
	if !errors.Is(err, superseded) || attempts != 1 || got.OpenClipboard != "Alt+V" || got.SaveMarkdown != "" {
		t.Fatalf("stale rollback: %v, attempts %d, shortcuts %+v", err, attempts, got)
	}
}

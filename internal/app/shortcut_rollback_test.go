package app

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMacShortcutRollbackPreservesOtherEdit(t *testing.T) {
	app, keys, model := newHotKeyTestApp(t, nsgotest.HotKeyTaken("command+shift+k"))
	want := keys.store.Snapshot().Shortcuts
	want.OpenPreference = "Alt+P"
	model.onShortcutsChanged = func(key string) error {
		// Simulate an independent settings merge while registration is pending.
		if keys.store.Snapshot().Shortcuts.OpenClipboard == "Command+Shift+K" {
			patch := map[string]any{"shortcuts": map[string]any{"openPreference": want.OpenPreference}}
			if _, err := keys.store.Update(patch); err != nil {
				return err
			}
		}
		return keys.reloadChanged(key)
	}
	err := runSettingsWorker(t, app, func() error {
		return model.Apply("shortcuts.openClipboard", "Command+Shift+K")
	})
	if err == nil {
		t.Fatal("taken shortcut was accepted")
	}
	checkSavedShortcuts(t, keys.store, want)
	for _, key := range []string{"alt+c", "alt+p"} {
		if got := probeHotKey(t, app, keys, key); got != desktop.HotKeyTaken {
			t.Fatalf("%s was not registered after rollback: %v", key, got)
		}
	}
}

func TestBackupMergeRollsBackOnlyFailedMarkdownReplacement(t *testing.T) {
	const combo = "Control+Alt+M"
	const markdown = "Control + Alt + M"
	for _, tc := range []struct {
		name, panel, preference string
		taken                   []string
		active                  string
		want                    settings.Shortcuts
	}{
		{
			"unrelated failure", combo, "Alt+X", []string{"alt+x"}, "control+alt+m",
			settings.Shortcuts{OpenClipboard: combo, OpenPreference: "Alt+X"},
		},
		{
			"replacement failed", combo, "Alt+P", []string{"control+alt+m"}, "alt+p",
			settings.Shortcuts{OpenClipboard: "Alt+C", OpenPreference: "Alt+P", SaveMarkdown: markdown},
		},
		{
			"old combination reassigned", combo, "Alt+C", []string{"control+alt+m"}, "alt+c",
			settings.Shortcuts{OpenPreference: "Alt+C", SaveMarkdown: markdown},
		},
		{
			"both failed with replacement second", "Alt+C", combo, []string{"alt+c", "control+alt+m"}, "alt+x",
			settings.Shortcuts{OpenClipboard: "Alt+C", OpenPreference: "Alt+X", SaveMarkdown: markdown},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, keys, _ := newHotKeyTestApp(t, nsgotest.HotKeyTaken(tc.taken...))
			store := keys.store
			if _, err := store.Update(map[string]any{"shortcuts": map[string]any{"saveMarkdown": markdown}}); err != nil {
				t.Fatal(err)
			}
			var outcome backupMergeOutcome
			patch := map[string]any{"shortcuts": map[string]any{"openClipboard": tc.panel, "openPreference": tc.preference}}
			if _, err := store.UpdateWithShortcuts(patch, outcome.shortcuts.reconcile); err != nil {
				t.Fatal(err)
			}
			err := runSettingsWorker(t, app, func() error {
				return outcome.reloadShortcuts(store, keys.reload)
			})
			if _, ok := err.(*hotKeyRegistrationError); !ok {
				t.Errorf("want the original registration warning without a restore failure, got %v", err)
			}
			checkSavedShortcuts(t, store, tc.want)
			if got := probeHotKey(t, app, keys, tc.active); got != desktop.HotKeyTaken {
				t.Fatalf("%s was not registered after merge: %v", tc.active, got)
			}
		})
	}
}

func checkSavedShortcuts(t *testing.T, store *settings.Store, want settings.Shortcuts) {
	t.Helper()
	if got := store.Snapshot().Shortcuts; got != want {
		t.Fatalf("in memory: got %+v, want %+v", got, want)
	}
	reopened, err := settings.Open(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Snapshot().Shortcuts; got != want {
		t.Fatalf("on disk: got %+v, want %+v", got, want)
	}
}

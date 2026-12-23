package app

import (
	"errors"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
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

const importedMarkdown = "Control + Alt + M"

// Exercise the merge worker's settings and reload steps with a Windows
// Markdown binding present before the import.
func mergeShortcutPatch(t *testing.T, app *nsgotest.App, keys *hotKeySet, patch map[string]any) backupMergeOutcome {
	t.Helper()
	seed := map[string]any{"shortcuts": map[string]any{"saveMarkdown": importedMarkdown}}
	if _, err := keys.store.Update(seed); err != nil {
		t.Fatal(err)
	}
	var outcome backupMergeOutcome
	if _, err := keys.store.UpdateWithShortcuts(map[string]any{"shortcuts": patch}, outcome.shortcuts.reconcile); err != nil {
		t.Fatal(err)
	}
	outcome.hotKeysErr = runSettingsWorker(t, app, func() error {
		return outcome.reloadShortcuts(keys.store, keys.reload)
	})
	return outcome
}

func TestBackupMergeRollsBackOnlyFailedMarkdownReplacement(t *testing.T) {
	previous := i18n.Current()
	t.Cleanup(func() { i18n.SetLanguage(string(previous)) })
	i18n.SetLanguage("en-US")
	const combo = "Control+Alt+M"
	for _, tc := range []struct {
		name, panel, preference string
		taken                   []string
		active                  string
		want                    settings.Shortcuts
		warning                 string
	}{
		{
			"unrelated failure", combo, "Alt+X", []string{"alt+x"}, "control+alt+m",
			settings.Shortcuts{OpenClipboard: combo, OpenPreference: "Alt+X"},
			"Alt+X is already in use.",
		},
		{
			"replacement failed", combo, "Alt+P", []string{"control+alt+m"}, "alt+p",
			settings.Shortcuts{OpenClipboard: "Alt+C", OpenPreference: "Alt+P", SaveMarkdown: importedMarkdown},
			"Control+Alt+M is already in use.",
		},
		{
			"old combination reassigned", combo, "Alt+C", []string{"control+alt+m"}, "alt+c",
			settings.Shortcuts{OpenPreference: "Alt+C", SaveMarkdown: importedMarkdown},
			"Control+Alt+M is already in use.\nOpen Clipboard has no shortcut.",
		},
		{
			"old settings combination reassigned", "Alt+X", combo, []string{"control+alt+m"}, "alt+x",
			settings.Shortcuts{OpenClipboard: "Alt+X", SaveMarkdown: importedMarkdown},
			"Control+Alt+M is already in use.\nOpen Settings has no shortcut.",
		},
		{
			"both failed with replacement first", combo, "Alt+P", []string{"control+alt+m", "alt+p"}, "alt+c",
			settings.Shortcuts{OpenClipboard: "Alt+C", OpenPreference: "Alt+P", SaveMarkdown: importedMarkdown},
			"Control+Alt+M is already in use.\nAlt+P is already in use.",
		},
		{
			"both failed with replacement second", "Alt+C", combo, []string{"alt+c", "control+alt+m"}, "alt+x",
			settings.Shortcuts{OpenClipboard: "Alt+C", OpenPreference: "Alt+X", SaveMarkdown: importedMarkdown},
			"Alt+C is already in use.\nControl+Alt+M is already in use.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, keys, _ := newHotKeyTestApp(t, nsgotest.HotKeyTaken(tc.taken...))
			outcome := mergeShortcutPatch(t, app, keys, map[string]any{
				"openClipboard": tc.panel, "openPreference": tc.preference,
			})
			err := outcome.hotKeysErr
			if _, ok := errors.AsType[*hotKeyRegistrationError](err); !ok {
				t.Fatalf("missing registration warning, got %v", err)
			}
			if got := err.Error(); got != tc.warning {
				t.Errorf("warning = %q, want %q", got, tc.warning)
			}
			if got, want := outcome.message(), tc.warning+"\n"+mergeSummary(outcome.result); got != want {
				t.Errorf("merge notice = %q, want %q", got, want)
			}
			checkSavedShortcuts(t, keys.store, tc.want)
			if got := probeHotKey(t, app, keys, tc.active); got != desktop.HotKeyTaken {
				t.Fatalf("%s was not registered after merge: %v", tc.active, got)
			}
		})
	}
}

func TestBackupMergeShortcutWarningMixedFailures(t *testing.T) {
	previous := i18n.Current()
	t.Cleanup(func() { i18n.SetLanguage(string(previous)) })
	i18n.SetLanguage("zh-CN")
	app, keys, _ := newHotKeyTestApp(t, nsgotest.HotKeyTaken("alt+c"), nsgotest.HotKeyUnsupported("control+alt+m"))
	outcome := mergeShortcutPatch(t, app, keys, map[string]any{
		"openClipboard": "Control+Alt+M", "openPreference": "Alt+C",
	})
	const warning = "无法注册快捷键 Control+Alt+M。\n快捷键 Alt+C 已被占用。\n“打开剪贴板”未设置快捷键。"
	if got, want := outcome.message(), warning+"\n"+mergeSummary(outcome.result); got != want {
		t.Fatalf("merge notice = %q, want %q", got, want)
	}
	checkSavedShortcuts(t, keys.store, settings.Shortcuts{OpenPreference: "Alt+C", SaveMarkdown: importedMarkdown})
}

func TestBackupMergeShortcutWarningRetry(t *testing.T) {
	previous := i18n.Current()
	t.Cleanup(func() { i18n.SetLanguage(string(previous)) })
	i18n.SetLanguage("en-US")
	for _, tc := range []struct {
		name    string
		patch   map[string]any
		taken   []string
		warning string
	}{
		{
			"same key after Markdown-only rollback",
			map[string]any{"saveMarkdown": "Alt+X"},
			[]string{"alt+x"},
			"Alt+X is already in use.",
		},
		{
			"both imported shortcuts and previous shortcut taken",
			map[string]any{"openClipboard": "Control+Alt+M", "openPreference": "Alt+P"},
			[]string{"control+alt+m", "alt+p", "alt+c"},
			"Control+Alt+M is already in use.\nAlt+P is already in use.\nCouldn’t restore Alt+C.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, keys, _ := newHotKeyTestApp(t, nsgotest.HotKeyTaken(tc.taken...))
			outcome := mergeShortcutPatch(t, app, keys, tc.patch)
			if got, want := outcome.message(), tc.warning+"\n"+mergeSummary(outcome.result); got != want {
				t.Errorf("merge notice = %q, want %q", got, want)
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

package app

import (
	"context"
	"errors"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestBackupMergeLongShortcutWarnings(t *testing.T) {
	previous := i18n.Current()
	t.Cleanup(func() { i18n.SetLanguage(string(previous)) })
	const modifiers = "Control+Alt+Shift+Command+"
	for _, tc := range []struct {
		language, panel, preference, title, warning string
	}{
		{"en-US", "Control+Alt+M", modifiers + "V",
			"Backup merged\nCouldn’t update Open at Login",
			"⌃⌥M is already in use.\n⌃⌥⇧⌘V is already in use.\nOpen Clipboard has no shortcut."},
		{"zh-CN", modifiers + "ArrowRight", modifiers + "ArrowLeft",
			"备份已合并\n登录时启动设置未生效",
			"快捷键 ⌃⌥⇧⌘→ 已被占用。\n快捷键 ⌃⌥⇧⌘← 已被占用。\n“打开剪贴板”未设置快捷键。"},
	} {
		t.Run(tc.language, func(t *testing.T) {
			i18n.SetLanguage(tc.language)
			app, keys, _ := newHotKeyTestApp(t, nsgotest.HotKeyTaken(
				registrationShortcut(tc.panel), registrationShortcut(tc.preference)))
			// The import gives the previous panel key to Open Settings, so
			// rolling back the failed panel registration leaves it unassigned.
			if _, err := keys.store.Update(map[string]any{"shortcuts": map[string]any{"openClipboard": tc.preference}}); err != nil {
				t.Fatal(err)
			}
			outcome := mergeShortcutPatch(t, app, keys, map[string]any{
				"openClipboard": tc.panel, "openPreference": tc.preference, "saveMarkdown": tc.panel,
			})
			if got, want := outcome.message(), tc.warning+"\n"+mergeSummary(outcome.result); got != want {
				t.Errorf("merge notice = %q, want %q", got, want)
			}
			if got := outcome.title(); got != i18n.T(i18n.BackupMergedDoneTitle) {
				t.Errorf("spurious login warning: %q", got)
			}
			outcome.autostartErr = errors.New("denied")
			if got := outcome.title(); got != tc.title {
				t.Errorf("combined warning title = %q, want %q", got, tc.title)
			}
			want := tc.warning + "\n" + i18n.T(i18n.BackupAutostartFailed) + "denied\n" + mergeSummary(outcome.result)
			if got := outcome.message(); got != want {
				t.Errorf("combined warning = %q, want %q", got, want)
			}
			checkSavedShortcuts(t, keys.store, settings.Shortcuts{OpenPreference: tc.preference, SaveMarkdown: importedMarkdown})
		})
	}
}

func TestBackupMergeLoginFailurePrecedesCounts(t *testing.T) {
	outcome := backupMergeOutcome{autostartErr: errors.New("denied")}
	want := i18n.T(i18n.BackupAutostartFailed) + "denied\n" + mergeSummary(outcome.result)
	if got := outcome.message(); got != want {
		t.Errorf("login failure notice = %q, want %q", got, want)
	}
}

func TestBackupMergeShortcutRetryTimeout(t *testing.T) {
	previous := i18n.Current()
	t.Cleanup(func() { i18n.SetLanguage(string(previous)) })
	i18n.SetLanguage("en-US")
	store := markdownShortcutStore(t)
	var outcome backupMergeOutcome
	patch := map[string]any{"shortcuts": map[string]any{"openClipboard": "Control+Alt+M", "openPreference": "Alt+C"}}
	if _, err := store.UpdateWithShortcuts(patch, outcome.shortcuts.reconcile); err != nil {
		t.Fatal(err)
	}
	taken := &hotKeyRegistrationError{failed: map[string]hotKeyFailure{
		"openClipboard": {combo: "Control+Alt+M", message: "⌃⌥M is already in use."},
	}}
	err := outcome.reloadShortcuts(store, func() error {
		if store.Snapshot().Shortcuts.OpenClipboard == "" {
			return context.DeadlineExceeded
		}
		return taken
	})
	const want = "⌃⌥M is already in use.\nOpen Clipboard has no shortcut.\nShortcut check timed out."
	if !errors.Is(err, taken) || err.Error() != want {
		t.Errorf("retry warning = %v, want %q", err, want)
	}
}

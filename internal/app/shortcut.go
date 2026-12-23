package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// normalizeShortcut validates one recorded shortcut and returns it in the
// stored form. An empty value disables the binding.
func normalizeShortcut(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", nil
	}
	parts := strings.Split(trimmed, "+")
	key := parts[len(parts)-1]
	if key == "" {
		return "", errors.New(i18n.T(i18n.ShortcutMissingKey))
	}
	primary := strings.ToLower(key)
	if len(parts) == 1 {
		if shortcut.IsSupportedKey(primary) && shortcut.IsStandaloneKey(primary) {
			return trimmed, nil
		}
		return "", errors.New(i18n.T(i18n.ShortcutMissingModifier))
	}
	if !shortcut.IsSupportedKey(primary) {
		return "", fmt.Errorf(i18n.T(i18n.ShortcutUnsupportedKey), key)
	}
	hasPrimaryModifier := false
	for _, modifier := range parts[:len(parts)-1] {
		name := strings.ToLower(strings.TrimSpace(modifier))
		if !shortcut.IsModifier(name) {
			return "", fmt.Errorf(i18n.T(i18n.ShortcutUnsupportedMod), modifier)
		}
		if name != "shift" {
			hasPrimaryModifier = true
		}
	}
	if !hasPrimaryModifier && !shortcut.IsStandaloneKey(primary) {
		return "", errors.New(i18n.T(i18n.ShortcutNeedsPrimaryMod))
	}
	return trimmed, nil
}

// applyShortcut persists one global shortcut and asks the app to rebind.
func (m *settingsModel) applyShortcut(path string, value any) error {
	m.shortcutMu.Lock()
	defer m.shortcutMu.Unlock()
	text, _ := value.(string)
	combo, err := normalizeShortcut(text)
	if err != nil {
		return err
	}
	key, other := "openClipboard", "openPreference"
	if path == "shortcuts.openPreference" {
		key, other = other, key
	}
	if combo != "" && shortcut.Same(combo, m.store.Snapshot().Shortcuts.Binding(other)) {
		return errors.New(i18n.T(i18n.ShortcutInUse))
	}
	var change shortcutChange
	patch := map[string]any{"shortcuts": map[string]any{key: combo}}
	if _, err := m.store.UpdateWithShortcuts(patch, change.reconcile); err != nil {
		return fmt.Errorf(i18n.T(i18n.ShortcutSave), err)
	}
	if m.onShortcutsChanged == nil {
		return nil
	}
	reload := func() error { return m.onShortcutsChanged(key) }
	if err := reload(); err != nil {
		return change.rollback(m.store, key, err, reload)
	}
	return nil
}

type shortcutChange struct {
	before, after settings.Shortcuts
	displacedBy   string
}

// macOS cannot edit or register the Windows Markdown binding. Preserve it
// unless the resulting profile assigns its key to a visible action.
func (c *shortcutChange) reconcile(before settings.Shortcuts, next *settings.Shortcuts) {
	c.before = before
	c.displacedBy = next.BindingConflict("saveMarkdown")
	if c.displacedBy != "" {
		next.SaveMarkdown = ""
	}
	c.after = *next
}

// Roll back only the failed binding. An independent edit can commit while
// registration waits on the main thread, so compare and restore atomically.
func (c shortcutChange) rollback(store *settings.Store, key string, err error, reload func() error) error {
	restored := false
	saved, rollbackErr := store.UpdateWithShortcuts(map[string]any{}, func(current settings.Shortcuts, next *settings.Shortcuts) {
		if current.Binding(key) != c.after.Binding(key) {
			return
		}
		// A merge may have reassigned the old combination. Leave the failed
		// action unassigned in that case so the new owner keeps its binding.
		restore := func(action string, binding *string) {
			*binding = c.before.Binding(action)
			if next.BindingConflict(action) != "" {
				*binding = ""
			}
		}
		switch key {
		case "openClipboard":
			restore(key, &next.OpenClipboard)
		case "openPreference":
			restore(key, &next.OpenPreference)
		}
		if c.displacedBy == key && current.SaveMarkdown == "" {
			restore("saveMarkdown", &next.SaveMarkdown)
		}
		restored = *next != current
	})
	if rollbackErr != nil {
		return fmt.Errorf(i18n.T(i18n.ShortcutRestore), err, rollbackErr)
	}
	if !restored {
		return err
	}
	rollbackErr = reload()
	if c.after.Binding(key) != "" && saved.Shortcuts.Binding(key) == "" && store.Snapshot().Shortcuts.Binding(key) == "" {
		action := i18n.SettingsOpenClipboard
		if key == "openPreference" {
			action = i18n.SettingsOpenPreference
		}
		err = fmt.Errorf("%w\n%s", err, i18n.Tf(i18n.ShortcutUnassigned, i18n.T(action)))
	}
	if retry, ok := errors.AsType[*hotKeyRegistrationError](rollbackErr); ok {
		original, _ := errors.AsType[*hotKeyRegistrationError](err)
		if message := retry.warning(original, key); message != "" {
			return fmt.Errorf("%w\n%s", err, message)
		}
		return err
	}
	if errors.Is(rollbackErr, context.DeadlineExceeded) {
		return fmt.Errorf("%w\n%s", err, i18n.T(i18n.ShortcutRetryTimeout))
	}
	if rollbackErr != nil {
		return fmt.Errorf("%w\n%s%v", err, i18n.T(i18n.BackupShortcutFailed), rollbackErr)
	}
	return err
}

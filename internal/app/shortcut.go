package app

import (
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
	return change.registerOrRestore(m.store, func() error { return m.onShortcutsChanged(key) })
}

type shortcutChange struct {
	before, after     settings.Shortcuts
	displacedMarkdown bool
}

// macOS cannot edit or register the Windows Markdown binding. Preserve it
// unless the resulting profile assigns its key to a visible action.
func (c *shortcutChange) reconcile(before settings.Shortcuts, next *settings.Shortcuts) {
	c.before = before
	c.displacedMarkdown = next.MarkdownConflicts()
	if c.displacedMarkdown {
		next.SaveMarkdown = ""
	}
	c.after = *next
}

func (c shortcutChange) registerOrRestore(store *settings.Store, reload func() error) error {
	err := reload()
	if err == nil {
		return nil
	}
	// Registration may have waited on the main thread while another edit
	// or backup took ownership. Compare and restore under the same lock.
	restored := false
	_, rollbackErr := store.UpdateWithShortcuts(map[string]any{}, func(current settings.Shortcuts, next *settings.Shortcuts) {
		if current.OpenClipboard != c.after.OpenClipboard || current.OpenPreference != c.after.OpenPreference {
			return
		}
		next.OpenClipboard = c.before.OpenClipboard
		next.OpenPreference = c.before.OpenPreference
		if c.displacedMarkdown && current.SaveMarkdown == "" {
			next.SaveMarkdown = c.before.SaveMarkdown
		}
		restored = *next != current
	})
	if rollbackErr != nil {
		return fmt.Errorf(i18n.T(i18n.ShortcutRestore), err, rollbackErr)
	}
	if !restored {
		return err
	}
	if rollbackErr := reload(); rollbackErr != nil {
		return fmt.Errorf(i18n.T(i18n.ShortcutRestoreRegister), err, rollbackErr)
	}
	return err
}

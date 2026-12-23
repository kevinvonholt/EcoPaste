package app

import (
	"context"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

type hotKeyBinding struct {
	id     string
	key    string
	handle *desktop.HotKey
}

func (k *hotKeySet) register(request *hotKeyRequest) {
	if err := request.ctx.Err(); err != nil {
		request.done(err)
		return
	}
	if k.closed {
		request.done(context.Canceled)
		return
	}
	k.cancelPending(context.Canceled)
	k.release()
	keys := k.applyStored()
	k.pending = request
	var owner *core.Scope
	k.app.Run(func() { owner = k.app.Child() })
	k.owner = owner
	owner.Run(func() {
		bindings := make([]hotKeyBinding, 0, 2)
		for _, binding := range []struct {
			id, key string
			action  func()
		}{
			{"openClipboard", keys.OpenClipboard, k.togglePanel},
			{"openPreference", keys.OpenPreference, k.openSettings},
		} {
			if binding.key == "" || binding.action == nil {
				continue
			}
			handle := desktop.RegisterHotKey(owner, registrationShortcut(binding.key), k.action(owner, binding.action))
			bindings = append(bindings, hotKeyBinding{id: binding.id, key: binding.key, handle: handle})
		}
		owner.Effect(func() {
			if _, pending := hotKeyResult(bindings, request.changed); pending {
				return
			}
			// Finish under the app owner so releasing a paused registration never
			// disposes the effect while it is still running.
			k.app.Post(func() { k.registrationFinished(owner, request, bindings) })
		})
	})
}

// A hotkey owns only its registration. Windows and their subscriptions belong
// to the app even when a shortcut opened them immediately before recording.
func (k *hotKeySet) action(owner *core.Scope, action func()) func() {
	return func() {
		if !k.closed && !k.suspended && k.owner == owner {
			k.app.Run(action)
		}
	}
}

func (k *hotKeySet) registrationFinished(owner *core.Scope, request *hotKeyRequest, bindings []hotKeyBinding) {
	if k.pending != request || k.owner != owner {
		return
	}
	err, pending := hotKeyResult(bindings, request.changed)
	if pending {
		return
	}
	if canceled := request.ctx.Err(); canceled != nil {
		err = canceled
		k.release()
	}
	k.pending = nil
	if k.suspended {
		k.release()
	}
	request.done(err)
}

// Keep each reason with its action so rollback can report a failed retry
// without repeating the other action's warning.
type hotKeyRegistrationError struct {
	failed map[string]hotKeyFailure
}

type hotKeyFailure struct {
	combo, message string
}

func (e *hotKeyRegistrationError) Error() string {
	return e.warning(nil, "")
}

// A full retry can fail on an unchanged binding again. Only add new
// combinations, identifying the previous shortcut if its restore failed.
func (e *hotKeyRegistrationError) warning(previous *hotKeyRegistrationError, restored string) string {
	var messages []string
	for _, id := range []string{"openClipboard", "openPreference"} {
		failure, failed := e.failed[id]
		if !failed {
			continue
		}
		if previous != nil {
			if first, ok := previous.failed[id]; ok && shortcut.Same(first.combo, failure.combo) {
				continue
			}
		}
		message := failure.message
		if id == restored {
			message = i18n.Tf(i18n.ShortcutRestoreShort, macos.ShortcutNoticeLabel(failure.combo))
		}
		messages = append(messages, message)
	}
	return strings.Join(messages, "\n")
}

func hotKeyResult(bindings []hotKeyBinding, changed string) (error, bool) {
	var result *hotKeyRegistrationError
	pending := false
	for _, binding := range bindings {
		state := binding.handle.State()
		pending = pending || state == desktop.HotKeyPending
		if changed != "" && binding.id != changed {
			continue
		}
		var reason i18n.Key
		switch state {
		case desktop.HotKeyTaken:
			reason = i18n.ShortcutOccupiedShort
			if changed != "" {
				reason = i18n.ShortcutOccupied
			}
		case desktop.HotKeyUnsupported:
			reason = i18n.ShortcutRegisterShort
			if changed != "" {
				reason = i18n.ShortcutRegister
			}
		default:
			continue
		}
		if result == nil {
			result = &hotKeyRegistrationError{failed: make(map[string]hotKeyFailure)}
		}
		label := binding.key
		if changed == "" {
			label = macos.ShortcutNoticeLabel(binding.key)
		}
		result.failed[binding.id] = hotKeyFailure{combo: binding.key, message: i18n.Tf(reason, label)}
	}
	if result == nil {
		return nil, pending
	}
	return result, pending
}

// NSGo already normalizes modifiers; its key vocabulary uses direction names
// while the current settings contract uses Arrow names.
func registrationShortcut(value string) string {
	return shortcut.NSGoKey(value)
}

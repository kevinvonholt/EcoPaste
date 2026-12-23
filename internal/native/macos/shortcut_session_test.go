//go:build darwin

package macos

import "testing"

func TestFormatShortcutGlyphs(t *testing.T) {
	cases := map[string]string{
		"Command+C":           "⌘ C",
		"Control+Alt+Shift+K": "⌃⌥⇧ K",
		"Alt+ArrowUp":         "⌥ ↑",
		"F5":                  "F5",
		"":                    "",
	}
	for value, want := range cases {
		if got := formatShortcutGlyphs(value); got != want {
			t.Errorf("formatShortcutGlyphs(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestShortcutNoticeLabel(t *testing.T) {
	for input, want := range map[string]string{
		"Control+Alt+Shift+Command+V":           "⌃⌥⇧⌘V",
		"Control+Alt+Shift+Command+ArrowLeft":   "⌃⌥⇧⌘←",
		"control + ALT + Shift + Command + F12": "⌃⌥⇧⌘F12",
		"Alt+Space":                             "⌥Space",
		"Win+V":                                 "Win+V",
		"Command+UnknownKey":                    "Command+UnknownKey",
	} {
		if got := ShortcutNoticeLabel(input); got != want {
			t.Errorf("ShortcutNoticeLabel(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestShortcutRecordingDisplayShowsModifiersBeforeKey(t *testing.T) {
	var recording shortcutRecording
	recording.updateModifiers([]string{"command"})
	if got := recording.display(); got != "⌘" {
		t.Fatalf("modifier display = %q", got)
	}
	recording.press("C")
	if got := recording.display(); got != "⌘ C" {
		t.Fatalf("combo display = %q", got)
	}
}

func TestShortcutRecordingDisplayAcceptsKeyBeforeModifier(t *testing.T) {
	var recording shortcutRecording
	recording.press("C")
	if got := recording.display(); got != "C" {
		t.Fatalf("key display = %q", got)
	}
	recording.updateModifiers([]string{"alt"})
	if got := recording.display(); got != "⌥ C" {
		t.Fatalf("key-first combo display = %q", got)
	}
}

func TestShortcutRecordingDisplayAfterRelease(t *testing.T) {
	var recording shortcutRecording
	recording.press("C")
	recording.release("C")
	if got := recording.display(); got != "" {
		t.Fatalf("display after release = %q", got)
	}
}

//go:build windows

package windows

import (
	"strconv"
	"strings"
	"sync/atomic"
)

type panelChord struct{ key, mods uint32 }
type panelBindings []panelChord

var panelHotKeys atomic.Pointer[panelBindings]

// SetPanelHotKeys publishes only shortcuts successfully registered with
// Windows. Parse names outside the low-level hook and replace the whole set.
func SetPanelHotKeys(keys []string) {
	var next panelBindings
	for _, key := range keys {
		if chord, ok := parsePanelChord(key); ok {
			next = append(next, chord)
		}
	}
	panelHotKeys.Store(&next)
}

func (b *panelBindings) matches(key, mods uint32) bool {
	if b == nil {
		return false
	}
	for _, chord := range *b {
		if chord.key == key && chord.mods == mods {
			return true
		}
	}
	return false
}

// Registered NSGo hotkeys use Win32 virtual keys, independent of the
// foreground app's text input language.
func parsePanelChord(key string) (panelChord, bool) {
	parts := strings.Split(strings.ToLower(key), "+")
	var c panelChord
	for _, mod := range parts[:len(parts)-1] {
		switch mod {
		case "control", "ctrl", "mod":
			c.mods |= panelModCtrl
		case "alt":
			c.mods |= panelModAlt
		case "shift":
			c.mods |= panelModShift
		case "meta", "command":
			c.mods |= panelModWin
		default:
			return panelChord{}, false
		}
	}
	name := parts[len(parts)-1]
	switch {
	case len(name) == 1 && name[0] >= 'a' && name[0] <= 'z':
		c.key = uint32(name[0] - 'a' + 'A')
	case len(name) == 1 && name[0] >= '0' && name[0] <= '9':
		c.key = uint32(name[0])
	case strings.HasPrefix(name, "f"):
		if n, err := strconv.Atoi(name[1:]); err == nil && n >= 1 && n <= 24 {
			c.key = uint32(0x6f + n)
		}
	default:
		c.key = panelSpecialKeys[name]
	}
	return c, c.key != 0
}

var panelSpecialKeys = map[string]uint32{
	"backspace": 0x08, "tab": 0x09, "enter": 0x0D, "escape": 0x1B, "space": vkSpace,
	"pageup": 0x21, "pagedown": 0x22, "end": 0x23, "home": 0x24,
	"left": 0x25, "up": 0x26, "right": 0x27, "down": 0x28, "delete": 0x2E,
	";": 0xBA, "=": 0xBB, ",": 0xBC, "-": 0xBD, ".": 0xBE, "/": 0xBF,
	"`": 0xC0, "[": 0xDB, "\\": 0xDC, "]": 0xDD, "'": 0xDE,
}

//go:build windows

package windows

import "encoding/binary"

// Formats an application adds to a copy to keep it out of clipboard history,
// as password managers do.
const (
	// excludeFromMonitorsFormat and viewerIgnoreFormat exclude by being there;
	// their data means nothing and is often empty or zero. Windows defines the
	// first, the second is an older convention between applications.
	excludeFromMonitorsFormat = "ExcludeClipboardContentFromMonitorProcessing"
	viewerIgnoreFormat        = "Clipboard Viewer Ignore"

	// includeInHistoryFormat holds a DWORD, zero to exclude. Its sibling
	// CanUploadToCloudClipboard only concerns other devices, which EcoPaste
	// never sends history to, so it is not consulted.
	includeInHistoryFormat = "CanIncludeInClipboardHistory"
)

// openFormats reads the clipboard while it is open. available never touches
// the data, while bytes and files make an application that delays rendering
// produce it.
type openFormats interface {
	register(name string) uintptr
	available(format uintptr) bool
	bytes(format uintptr) ([]byte, bool)
	files() []string
}

type win32Formats struct{}

func (win32Formats) register(name string) uintptr { return clipboardFormat(name) }

func (win32Formats) available(format uintptr) bool {
	ok, _, _ := formatAvailable.Call(format)
	return ok != 0
}

func (win32Formats) bytes(format uintptr) ([]byte, bool) { return clipboardBytes(format) }

func (win32Formats) files() []string {
	handle, _, _ := getClipboardData.Call(cfHDrop)
	if handle == 0 {
		return nil
	}
	return readDropFiles(handle)
}

// historyExcluded reports whether the application that owns the clipboard asked
// history tools to leave this copy alone. Any request to exclude wins, and a
// marker that cannot be checked or read counts as one: missing an ordinary copy
// costs less than keeping a password. Names are registered on every call, so a
// failure is not remembered for the rest of the session.
func historyExcluded(formats openFormats) bool {
	for _, name := range []string{excludeFromMonitorsFormat, viewerIgnoreFormat} {
		if format := formats.register(name); format == 0 || formats.available(format) {
			return true
		}
	}
	format := formats.register(includeInHistoryFormat)
	if format == 0 {
		return true
	}
	if !formats.available(format) {
		return false
	}
	value, ok := formats.bytes(format)
	return !ok || len(value) < 4 || binary.LittleEndian.Uint32(value) == 0
}

//go:build windows

package desktopapp

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

// windowsInitialSettings is what a new Windows profile starts from. Profiles
// that already have a settings file keep their density thumbnails.
func windowsInitialSettings() settings.Settings {
	initial := settings.Default()
	initial.Clipboard.Display.ImagePreviewSize = settings.ImagePreviewMedium
	return initial
}

// ImagePreview returns the picture a full-width card shows for a captured
// image, rendering its cached preview on first use. It is empty for items
// without a sharper picture than their row already has.
func (h *windowsHistory) ImagePreview(ctx context.Context, id string) (string, error) {
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return "", err
	}
	if entry.Kind != database.KindImage || h.images == nil {
		return "", nil
	}
	return h.images.Preview(ctx, entry.Content, h.commitPreview)
}

// commitPreview serializes a cache write with backup restores and data
// directory moves, which replace the folder it goes to. Rendering happens
// before, so capture never waits for it.
func (h *windowsHistory) commitPreview(write func() error) error {
	if h.runtime == nil {
		return write()
	}
	h.runtime.dataMu.Lock()
	defer h.runtime.dataMu.Unlock()
	return write()
}

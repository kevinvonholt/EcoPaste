package desktopapp

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestDesktopSettingsApplyImagePreview(t *testing.T) {
	path := filepath.Join(t.TempDir(), settings.FileName)
	store, err := settings.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	config := &desktopSettings{store: store}
	if got := config.Load(); got.ImagePreviewSize != "density" || got.ImagePreviewHeight != 180 {
		t.Fatalf("default image preview = %q at %d", got.ImagePreviewSize, got.ImagePreviewHeight)
	}
	if err := config.Apply("display.imagePreviewSize", "custom"); err != nil {
		t.Fatal(err)
	}
	if err := config.Apply("display.imagePreviewHeight", "320"); err != nil {
		t.Fatal(err)
	}
	for _, value := range []any{"70", "490", "185", "tall", 320} {
		if err := config.Apply("display.imagePreviewHeight", value); err == nil || err.Error() != i18n.T(i18n.ErrorInvalidImagePreview) {
			t.Errorf("height %v error = %v", value, err)
		}
	}
	if err := config.Apply("display.imagePreviewSize", "huge"); err == nil {
		t.Error("unknown image size was accepted")
	}
	reopened, err := settings.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got := (&desktopSettings{store: reopened}).Load()
	if got.ImagePreviewSize != "custom" || got.ImagePreviewHeight != 320 || got.Density != "standard" {
		t.Fatalf("reopened image preview = %q at %d with %q density", got.ImagePreviewSize, got.ImagePreviewHeight, got.Density)
	}
}

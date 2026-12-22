package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestImagePreviewHeights(t *testing.T) {
	for _, test := range []struct {
		size   ImagePreviewSize
		custom uint32
		want   uint32
	}{
		{ImagePreviewDensity, 300, 0},
		{ImagePreviewSmall, 300, 120},
		{ImagePreviewMedium, 300, 180},
		{ImagePreviewLarge, 300, 280},
		{ImagePreviewCustom, 300, 300},
	} {
		got := Display{ImagePreviewSize: test.size, ImagePreviewHeight: test.custom}.ImageHeight()
		if got != test.want {
			t.Errorf("%s height = %d, want %d", test.size, got, test.want)
		}
	}
}

// TestExistingProfileKeepsDensityImages guards the published look: a settings
// file written before image sizes existed must not switch to large cards.
func TestExistingProfileKeepsDensityImages(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(`{"clipboard":{"display":{"density":"compact"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	initial := Default()
	initial.Clipboard.Display.ImagePreviewSize = ImagePreviewMedium
	store, err := OpenInitial(path, initial)
	if err != nil {
		t.Fatal(err)
	}
	display := store.Snapshot().Clipboard.Display
	if display.Density != DensityCompact || display.ImagePreviewSize != ImagePreviewDensity || display.ImageHeight() != 0 {
		t.Fatalf("existing profile display = %+v, want compact density images", display)
	}
}

func TestFirstRunStartsFromInitialSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", FileName)
	initial := Default()
	initial.Clipboard.Display.ImagePreviewSize = ImagePreviewMedium
	if _, err := OpenInitial(path, initial); err != nil {
		t.Fatal(err)
	}
	// The choice is stored on first run, so a later launch without an initial
	// value still sees it.
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Snapshot(); got != initial {
		t.Fatalf("reopened settings = %+v, want %+v", got, initial)
	}
}

func TestImagePreviewSettingsSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"display": map[string]any{
		"imagePreviewSize": "custom", "imagePreviewHeight": 320,
	}}}); err != nil {
		t.Fatal(err)
	}
	// Choosing a preset keeps the custom height for the next time.
	if _, err := store.Update(map[string]any{"clipboard": map[string]any{"display": map[string]any{
		"imagePreviewSize": "large",
	}}}); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	display := reopened.Snapshot().Clipboard.Display
	if display.ImagePreviewSize != ImagePreviewLarge || display.ImagePreviewHeight != 320 || display.Density != DensityStandard {
		t.Fatalf("reopened display = %+v", display)
	}
}

func TestImagePreviewRejectsInvalidValues(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	before := store.Snapshot()
	for _, patch := range []map[string]any{
		{"imagePreviewSize": "huge"},
		{"imagePreviewHeight": 70},
		{"imagePreviewHeight": 490},
		{"imagePreviewHeight": 185},
	} {
		if _, err := store.Update(map[string]any{"clipboard": map[string]any{"display": patch}}); err == nil {
			t.Errorf("invalid display patch accepted: %v", patch)
		}
	}
	for _, height := range []uint32{ImagePreviewMinHeight, ImagePreviewMaxHeight} {
		if !ValidImagePreviewHeight(height) {
			t.Errorf("boundary height %d rejected", height)
		}
	}
	if got := store.Snapshot(); got != before {
		t.Errorf("settings changed after rejected patches: %+v", got)
	}
}

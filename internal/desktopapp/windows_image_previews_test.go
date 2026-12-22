//go:build windows

package desktopapp

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestWindowsImagePreviewSizesNewAndExistingProfiles(t *testing.T) {
	open := func(path string) *windowsHistory {
		t.Helper()
		store, err := settings.OpenInitial(path, windowsInitialSettings())
		if err != nil {
			t.Fatal(err)
		}
		return &windowsHistory{store: store}
	}
	fresh := open(filepath.Join(t.TempDir(), settings.FileName)).PanelOptions().Display
	if fresh.ImagePreviewHeight != 180 || fresh.ImageMaxHeight != 64 {
		t.Errorf("new profile display = %+v, want medium image cards", fresh)
	}

	path := filepath.Join(t.TempDir(), settings.FileName)
	if err := os.WriteFile(path, []byte(`{"clipboard":{"display":{"density":"comfortable"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	history := open(path)
	if got := history.PanelOptions().Display; got.ImagePreviewHeight != 0 || got.ImageMaxHeight != 100 {
		t.Errorf("existing profile display = %+v, want its density thumbnails", got)
	}
	if _, err := history.store.Update(map[string]any{"clipboard": map[string]any{"display": map[string]any{
		"imagePreviewSize": "custom", "imagePreviewHeight": 400,
	}}}); err != nil {
		t.Fatal(err)
	}
	if got := history.PanelOptions().Display; got.ImagePreviewHeight != 400 || got.TextMaxLines != 5 {
		t.Errorf("custom display = %+v, want its own height with comfortable text", got)
	}
}

func TestWindowsImagePreviewWaitsOnlyToWrite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	images := storage.NewImageStore(t.TempDir())
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewGray(image.Rect(0, 0, 1200, 700))); err != nil {
		t.Fatal(err)
	}
	stored, err := images.StorePNG(encoded.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	picture := &database.Item{Kind: database.KindImage, Content: stored.FileName}
	note := &database.Item{Kind: database.KindText, Content: "note"}
	for _, item := range []*database.Item{picture, note} {
		if _, _, err := db.Upsert(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	runtime := &windowsClipboardRuntime{}
	history := &windowsHistory{db: db, images: images, runtime: runtime}

	// A restore or a data directory move owns the resources folder now.
	runtime.dataMu.Lock()
	type result struct {
		path string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		path, err := history.ImagePreview(ctx, picture.ID)
		done <- result{path, err}
	}()
	select {
	case got := <-done:
		t.Fatalf("preview was written during a data replacement: %+v", got)
	case <-time.After(300 * time.Millisecond):
	}
	if _, err := os.Stat(images.PreviewPath(stored.FileName)); !os.IsNotExist(err) {
		t.Fatalf("preview exists before the data lock was released: %v", err)
	}
	runtime.dataMu.Unlock()
	select {
	case got := <-done:
		if got.err != nil || got.path != images.PreviewPath(stored.FileName) {
			t.Fatalf("preview = %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("preview did not finish after the data lock was released")
	}

	if path, err := history.ImagePreview(ctx, note.ID); path != "" || err != nil {
		t.Errorf("text preview = %q, %v; want none", path, err)
	}
	if _, err := history.ImagePreview(ctx, "missing"); err == nil {
		t.Error("missing item returned a preview")
	}
}

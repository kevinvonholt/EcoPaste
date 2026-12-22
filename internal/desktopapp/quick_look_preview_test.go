//go:build windows

package desktopapp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestWindowsPreviewDescribesOriginalImage(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	history := &windowsHistory{db: db, store: store, images: storage.NewImageStore(filepath.Join(dir, "resources"))}
	ctx := context.Background()

	origin := history.images.OriginPath("shot.png")
	if err := os.MkdirAll(filepath.Dir(origin), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestPNG(t, origin, 484, 448)
	file := filepath.Join(dir, "photo.png")
	writeTestPNG(t, file, 30, 20)

	width, height := int64(484), int64(448)
	fileTypes := "f"
	cases := []struct {
		name          string
		item          *database.Item
		path          string
		width, height int
	}{
		{"image", &database.Item{Kind: database.KindImage, Content: "shot.png", Width: &width, Height: &height}, origin, 484, 448},
		{"image file", &database.Item{Kind: database.KindFiles, Content: encodeTestFilePaths([]string{file}), FileTypes: &fileTypes}, file, 30, 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := db.Upsert(ctx, tc.item); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			preview, err := history.Preview(ctx, tc.item.ID)
			if err != nil {
				t.Fatal(err)
			}
			if preview.ImagePath != tc.path || preview.ImageWidth != tc.width ||
				preview.ImageHeight != tc.height || preview.ImageBytes != info.Size() {
				t.Fatalf("preview = %q %d×%d, %d bytes", preview.ImagePath, preview.ImageWidth, preview.ImageHeight, preview.ImageBytes)
			}
		})
	}

	if err := os.Remove(origin); err != nil {
		t.Fatal(err)
	}
	preview, err := history.Preview(ctx, cases[0].item.ID)
	if err != nil || preview.ImagePath != origin || preview.ImageBytes != 0 {
		t.Fatalf("missing original = %q, %d bytes, %v", preview.ImagePath, preview.ImageBytes, err)
	}
}

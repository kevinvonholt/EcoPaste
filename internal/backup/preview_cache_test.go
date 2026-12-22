package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestExportLeavesOutImagePreviews(t *testing.T) {
	src, root := testSource(t)
	before, err := dirSize(context.Background(), src.Resources)
	if err != nil {
		t.Fatal(err)
	}
	preview := filepath.Join(storage.ImagePreviewDir(src.Resources), "a", "a.png")
	if err := os.MkdirAll(filepath.Dir(preview), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(preview, []byte("rebuildable preview"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Export(context.Background(), src, filepath.Join(root, "history"), ExportOptions{Mode: ModePlain})
	if err != nil {
		t.Fatal(err)
	}
	if result.ResourceBytes != before {
		t.Errorf("resource bytes = %d, want %d without previews", result.ResourceBytes, before)
	}
	entries := zipEntries(t, result.Path)
	if _, ok := entries["resources/clipboard-images/origin/a.png"]; !ok {
		t.Error("backup lost the original image")
	}
	for name := range entries {
		if strings.Contains(name, "/previews/") {
			t.Errorf("backup included a preview: %s", name)
		}
	}
}

package clipboard

import (
	"context"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

// TestStorageLimitDropsPreviewsBeforeHistory keeps a rebuildable cache from
// costing the user real history when both share the storage limit.
func TestStorageLimitDropsPreviewsBeforeHistory(t *testing.T) {
	ctx := context.Background()
	svc, db, images := testService(t, settings.Default().Clipboard)
	stored, err := images.StorePNG(cleanupPNGSize(t, 1200, 700))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindImage, Content: stored.FileName}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: strings.Repeat("note ", 40)}); err != nil {
		t.Fatal(err)
	}
	limit, err := svc.historyStorageBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := images.Preview(ctx, stored.FileName, func(write func() error) error { return write() })
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS == "windows" {
		locked, err := os.Open(preview)
		if err != nil {
			t.Fatal(err)
		}
		pruned, pruneErr := svc.cleanupByStorage(ctx, limit)
		if err := locked.Close(); err != nil {
			t.Fatal(err)
		}
		if pruneErr == nil || pruned.Removed != 0 {
			t.Fatalf("locked preview must defer cleanup: removed=%d err=%v", pruned.Removed, pruneErr)
		}
	}

	result, err := svc.cleanupByStorage(ctx, limit)
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed != 0 {
		t.Errorf("storage cleanup deleted %d history items to make room for previews", result.Removed)
	}
	if _, err := os.Stat(preview); !os.IsNotExist(err) {
		t.Errorf("preview survived the storage limit: %v", err)
	}
	if _, err := images.Read(stored.FileName); err != nil {
		t.Errorf("original image was removed: %v", err)
	}

	// Without previews left to drop, the limit still prunes history.
	result, err = svc.cleanupByStorage(ctx, limit-1)
	if err != nil {
		t.Fatal(err)
	}
	if result.Removed == 0 {
		t.Error("storage limit stopped pruning history")
	}
}

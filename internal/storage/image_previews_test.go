package storage

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func writeNow(write func() error) error { return write() }

// bandedPNG paints each hundred rows in its own gray, so a crop shows which
// part of the source it kept.
func bandedPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, width, height))
	for y := range height {
		shade := byte(y / 100)
		for x := range width {
			img.Pix[y*img.Stride+x] = shade
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func storeTestImage(t *testing.T, store *ImageStore, data []byte) string {
	t.Helper()
	stored, err := store.StorePNG(data)
	if err != nil {
		t.Fatal(err)
	}
	return stored.FileName
}

func TestPreviewGeometry(t *testing.T) {
	for _, test := range []struct {
		name                               string
		width, height                      int
		wantWidth, wantHeight, wantSourceY int
	}{
		{"widescreen scales down", 1920, 1080, 960, 540, 1080},
		{"narrow long screenshot is only cropped", 800, 4000, 800, 1920, 1920},
		{"long screenshot keeps a readable width", 1080, 8000, 960, 1920, 2160},
		{"exact ratio keeps every row", 1920, 3840, 960, 1920, 3840},
		{"extreme banner keeps one row", 40000, 10, 960, 1, 10},
	} {
		t.Run(test.name, func(t *testing.T) {
			width, height, source := previewGeometry(test.width, test.height)
			if width != test.wantWidth || height != test.wantHeight || source != test.wantSourceY {
				t.Fatalf("geometry = %d x %d from %d rows, want %d x %d from %d",
					width, height, source, test.wantWidth, test.wantHeight, test.wantSourceY)
			}
		})
	}
}

func TestCaptureLeavesPreviewForFirstUse(t *testing.T) {
	store := NewImageStore(t.TempDir())
	name := storeTestImage(t, store, testPNG(t, 1200, 700))
	if _, err := os.Stat(store.PreviewPath(name)); !os.IsNotExist(err) {
		t.Fatalf("capture rendered a preview: %v", err)
	}
	if _, err := os.Stat(store.ThumbPath(name)); err != nil {
		t.Fatalf("capture lost the density thumbnail: %v", err)
	}
}

func TestPreviewReusesOriginalWithinBounds(t *testing.T) {
	store := NewImageStore(t.TempDir())
	name := storeTestImage(t, store, testPNG(t, PreviewMaxWidth, PreviewMaxHeight))
	path, err := store.Preview(context.Background(), name, writeNow)
	if err != nil {
		t.Fatal(err)
	}
	if path != store.OriginPath(name) {
		t.Errorf("preview = %q, want the original", path)
	}
	if _, err := os.Stat(store.PreviewPath(name)); !os.IsNotExist(err) {
		t.Errorf("a redundant preview was written: %v", err)
	}
}

func TestPreviewRendersOnceAndKeepsOriginal(t *testing.T) {
	store := NewImageStore(t.TempDir())
	data := bandedPNG(t, 1080, 8000)
	name := storeTestImage(t, store, data)
	var writes atomic.Int32
	commit := func(write func() error) error {
		writes.Add(1)
		return write()
	}
	// Remounted rows can ask for the same picture together.
	var wait sync.WaitGroup
	for range 6 {
		wait.Go(func() {
			if path, err := store.Preview(context.Background(), name, commit); err != nil || path != store.PreviewPath(name) {
				t.Errorf("preview = %q, %v", path, err)
			}
		})
	}
	wait.Wait()
	if got := writes.Load(); got != 1 {
		t.Errorf("preview was written %d times, want once", got)
	}
	file, err := os.Open(store.PreviewPath(name))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	preview, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := preview.Bounds().Size(); got != image.Pt(960, 1920) {
		t.Fatalf("preview size = %v, want 960 x 1920", got)
	}
	// 2160 source rows are kept, so the bottom preview row is from band 21.
	for _, row := range []struct{ y, band int }{{0, 0}, {1919, 21}} {
		if got := color.GrayModel.Convert(preview.At(480, row.y)).(color.Gray).Y; int(got) != row.band {
			t.Errorf("preview row %d shows band %d, want %d", row.y, got, row.band)
		}
	}
	origin, err := store.Read(name)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(origin, data) {
		t.Error("rendering a preview changed the original")
	}
}

func TestPreviewCountsAndCleansUpWithImage(t *testing.T) {
	ctx := context.Background()
	store := NewImageStore(t.TempDir())
	name := storeTestImage(t, store, bandedPNG(t, 1200, 700))
	before, err := store.Usage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	path, err := store.Preview(ctx, name, writeNow)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	usage, err := store.Usage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	size, err := store.FileSize(name)
	if err != nil {
		t.Fatal(err)
	}
	if usage != before+info.Size() || size != usage {
		t.Errorf("usage = %d, file size = %d, want %d including the preview", usage, size, before+info.Size())
	}
	if err := store.Remove(name); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("deleting the image left its preview: %v", err)
	}

	orphan := storeTestImage(t, store, bandedPNG(t, 1300, 700))
	path, err = store.Preview(ctx, orphan, writeNow)
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := store.RemoveUnreferenced(ctx, map[string]struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); files != 3 || !os.IsNotExist(err) {
		t.Errorf("sweep removed %d files, preview error = %v; want 3 files and no preview", files, err)
	}
}

func TestPreviewOfImageDeletedDuringRenderLeavesNoFile(t *testing.T) {
	store := NewImageStore(t.TempDir())
	name := storeTestImage(t, store, bandedPNG(t, 1200, 700))
	_, err := store.Preview(context.Background(), name, func(write func() error) error {
		if err := store.Remove(name); err != nil {
			t.Fatal(err)
		}
		return write()
	})
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("error = %v, want not exist", err)
	}
	if _, err := os.Stat(store.PreviewPath(name)); !os.IsNotExist(err) {
		t.Errorf("a deleted image left a preview behind: %v", err)
	}
}

func TestPreviewFollowsRebasedStore(t *testing.T) {
	store := NewImageStore(t.TempDir())
	data := bandedPNG(t, 1200, 700)
	name := storeTestImage(t, store, data)
	oldPath := store.PreviewPath(name)
	next := t.TempDir()
	storeTestImage(t, NewImageStore(next), data)
	path, err := store.Preview(context.Background(), name, func(write func() error) error {
		store.Rebase(next)
		return write()
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(ImagePreviewDir(next), name[:2], name); path != want {
		t.Errorf("preview path = %q, want %q", path, want)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Errorf("preview was written to the old data root: %v", err)
	}
}

func TestPreviewWaitingInLineStopsWhenRowUnmounts(t *testing.T) {
	store := NewImageStore(t.TempDir())
	name := storeTestImage(t, store, bandedPNG(t, 1200, 700))
	store.previewGate <- struct{}{}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := store.Preview(ctx, name, writeNow); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want the context's", err)
	}
	<-store.previewGate
	if _, err := store.Preview(context.Background(), name, writeNow); err != nil {
		t.Fatalf("an abandoned request blocked the next one: %v", err)
	}
}

func TestPreviewCacheDropsOldestPastLimit(t *testing.T) {
	ctx := context.Background()
	store := NewImageStore(t.TempDir())
	var names []string
	for index := range 3 {
		name := storeTestImage(t, store, bandedPNG(t, 1200+index, 700))
		if _, err := store.Preview(ctx, name, writeNow); err != nil {
			t.Fatal(err)
		}
		age := time.Now().Add(time.Duration(index-10) * time.Hour)
		if err := os.Chtimes(store.PreviewPath(name), age, age); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	_, total, err := store.previewFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	store.previewLimit = total
	last := storeTestImage(t, store, bandedPNG(t, 1210, 700))
	if _, err := store.Preview(ctx, last, writeNow); err != nil {
		t.Fatal(err)
	}
	if fileExists(store.PreviewPath(names[0])) {
		t.Error("the oldest preview outlived the cache limit")
	}
	if !fileExists(store.PreviewPath(last)) || !fileExists(store.PreviewPath(names[2])) {
		t.Error("the newest previews were evicted")
	}
	if _, err := store.Preview(ctx, names[0], writeNow); err != nil {
		t.Errorf("an evicted preview was not rendered again: %v", err)
	}
	if freed, err := store.EvictPreviews(ctx, 1); err != nil || freed <= 0 {
		t.Errorf("evicted %d bytes, %v", freed, err)
	}
	for _, name := range append(names, last) {
		if !fileExists(store.OriginPath(name)) || !fileExists(store.ThumbPath(name)) {
			t.Error("eviction touched an original or thumbnail")
		}
	}
}

func TestPreviewSkipsUnsafeAndBrokenOriginals(t *testing.T) {
	store := NewImageStore(t.TempDir())
	name := storeTestImage(t, store, testPNG(t, 8, 8))
	huge, err := store.Read(name)
	if err != nil {
		t.Fatal(err)
	}
	// The IHDR data starts after the signature, chunk length and type.
	binary.BigEndian.PutUint32(huge[16:], 20000)
	binary.BigEndian.PutUint32(huge[20:], 20000)
	binary.BigEndian.PutUint32(huge[29:], crc32.ChecksumIEEE(huge[12:29]))
	if err := os.WriteFile(store.OriginPath(name), huge, 0o644); err != nil {
		t.Fatal(err)
	}
	if path, err := store.Preview(context.Background(), name, writeNow); path != "" || err != nil {
		t.Errorf("oversized preview = %q, %v; want none", path, err)
	}
	if err := os.WriteFile(store.OriginPath(name), []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if path, err := store.Preview(context.Background(), name, writeNow); path != "" || err == nil {
		t.Errorf("broken preview = %q, %v; want an error", path, err)
	}
}

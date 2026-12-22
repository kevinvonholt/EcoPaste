package storage

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"time"

	"golang.org/x/image/draw"
)

const (
	// PreviewMaxWidth and PreviewMaxHeight bound the picture a full-width list
	// card shows. The width covers the card at 250% scaling, and the height is
	// more than its tallest crop needs.
	PreviewMaxWidth  = 960
	PreviewMaxHeight = 1920

	imageDirName   = "clipboard-images"
	previewDirName = "previews"

	// previewCacheLimit bounds the preview files on disk. They are rendered
	// again on demand, so the oldest simply go first.
	previewCacheLimit = 256 << 20

	// previewMaxSourcePixels is the largest original decoded for a preview.
	// Go holds a whole decoded picture in memory, about 256 MB at this size;
	// larger ones keep their thumbnail.
	previewMaxSourcePixels = 64 << 20
)

// ImagePreviewDir returns the rebuildable preview cache under a resources
// directory, which backups leave out.
func ImagePreviewDir(resources string) string {
	return filepath.Join(resources, imageDirName, previewDirName)
}

// PreviewPath returns the absolute path of a stored image's list preview,
// whether or not it has been rendered.
func (s *ImageStore) PreviewPath(fileName string) string {
	return filepath.Join(s.rootDir(), previewDirName, shardName(fileName), fileName)
}

// Preview returns a file sharp enough for a full-width list card: the original
// when it is already within the preview bounds, else a cached preview, which is
// rendered on first use. It is empty when the original is too large to decode
// safely. Call it off the UI thread; ctx abandons a render nobody waits for.
//
// commit runs the cache write, so the caller can serialize it with work that
// replaces or moves the data root. Decoding stays outside of it.
func (s *ImageStore) Preview(ctx context.Context, fileName string, commit func(write func() error) error) (string, error) {
	if path := s.PreviewPath(fileName); fileExists(path) {
		return path, nil
	}
	origin := s.OriginPath(fileName)
	width, height, ok := ImagePixelSize(origin)
	if !ok {
		return "", fmt.Errorf("read image size: %s", fileName)
	}
	if width <= PreviewMaxWidth && height <= PreviewMaxHeight {
		return origin, nil
	}
	if int64(width)*int64(height) > previewMaxSourcePixels {
		return "", nil
	}
	select {
	case s.previewGate <- struct{}{}:
		defer func() { <-s.previewGate }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	// The row may have been remounted while its first request was rendering.
	if path := s.PreviewPath(fileName); fileExists(path) {
		return path, nil
	}
	data, err := renderPreview(ctx, origin)
	if err != nil {
		return "", err
	}
	var path string
	err = commit(func() error {
		var err error
		path, err = s.writePreview(ctx, fileName, data)
		return err
	})
	return path, err
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func (s *ImageStore) writePreview(ctx context.Context, fileName string, data []byte) (string, error) {
	path := s.PreviewPath(fileName)
	if err := writeNewFile(path, data); err != nil {
		return "", fmt.Errorf("store preview: %w", err)
	}
	// The history row may have been deleted during the render. Remove takes the
	// original first and the preview last, so either it still finds this file
	// or the original is already gone here.
	if !fileExists(s.OriginPath(fileName)) {
		_ = os.Remove(path)
		return "", fmt.Errorf("store preview: %w", os.ErrNotExist)
	}
	files, total, err := s.previewFiles(ctx)
	if err != nil {
		return path, nil
	}
	evictPreviews(files, total-s.previewLimit)
	return path, nil
}

// EvictPreviews deletes the oldest previews until at least want bytes are free
// or none are left, and returns the bytes it freed.
func (s *ImageStore) EvictPreviews(ctx context.Context, want int64) (int64, error) {
	files, total, err := s.previewFiles(ctx)
	if err != nil {
		return 0, err
	}
	freed := evictPreviews(files, want)
	if freed < min(want, total) {
		// A viewer or antivirus can keep a preview open on Windows. Defer
		// this cleanup instead of deleting history to pay for a locked cache.
		return freed, fmt.Errorf("preview cache busy: freed %d of %d bytes", freed, min(want, total))
	}
	return freed, nil
}

type previewFile struct {
	path     string
	size     int64
	modified time.Time
}

func (s *ImageStore) previewFiles(ctx context.Context) ([]previewFile, int64, error) {
	root := filepath.Join(s.rootDir(), previewDirName)
	shards, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, nil
		}
		return nil, 0, fmt.Errorf("list previews: %w", err)
	}
	var files []previewFile
	var total int64
	for _, shard := range shards {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		if !shard.IsDir() {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(root, shard.Name()))
		if err != nil {
			return nil, 0, fmt.Errorf("list preview shard: %w", err)
		}
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			files = append(files, previewFile{
				path:     filepath.Join(root, shard.Name(), entry.Name()),
				size:     info.Size(),
				modified: info.ModTime(),
			})
			total += info.Size()
		}
	}
	return files, total, nil
}

func evictPreviews(files []previewFile, want int64) int64 {
	if want <= 0 {
		return 0
	}
	slices.SortFunc(files, func(a, b previewFile) int {
		return cmp.Or(a.modified.Compare(b.modified), cmp.Compare(a.path, b.path))
	})
	var freed int64
	for _, file := range files {
		if freed >= want {
			break
		}
		// A preview that is being read right now can wait for the next pass.
		if os.Remove(file.path) == nil {
			freed += file.size
		}
	}
	return freed
}

// previewGeometry returns the preview size of a width by height picture and how
// many source rows it shows. Tall pictures keep a readable width and lose their
// bottom, which the card crops anyway.
func previewGeometry(width, height int) (targetWidth, targetHeight, sourceHeight int) {
	targetWidth = min(width, PreviewMaxWidth)
	targetHeight = max((height*targetWidth+width/2)/width, 1)
	if targetHeight <= PreviewMaxHeight {
		return targetWidth, targetHeight, height
	}
	sourceHeight = min((PreviewMaxHeight*width+targetWidth-1)/targetWidth, height)
	return targetWidth, PreviewMaxHeight, sourceHeight
}

func renderPreview(ctx context.Context, path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read image: %w", err)
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode image for preview: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bounds := source.Bounds()
	width, height, sourceHeight := previewGeometry(bounds.Dx(), bounds.Dy())
	visible := image.Rect(bounds.Min.X, bounds.Min.Y, bounds.Max.X, bounds.Min.Y+sourceHeight)
	target := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.BiLinear.Scale(target, target.Bounds(), source, visible, draw.Src, nil)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, target); err != nil {
		return nil, fmt.Errorf("encode preview: %w", err)
	}
	return encoded.Bytes(), nil
}

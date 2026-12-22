package storage

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"os"
	"testing"
)

// syntheticScreenshot draws rows of glyph-like marks on flat panels, which
// decodes and compresses like a screenshot rather than like noise.
func syntheticScreenshot(width, height int) *image.NRGBA {
	random := rand.New(rand.NewPCG(1, uint64(width*height)))
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		shade := byte(235 + (y/240)%3*6)
		for x := range width {
			img.SetNRGBA(x, y, color.NRGBA{R: shade, G: shade, B: 250, A: 255})
		}
	}
	for top := 12; top+12 < height; top += 22 {
		for left := 16; left+7 < width-random.IntN(width/2); left += 8 {
			for range 14 {
				img.SetNRGBA(left+random.IntN(6), top+random.IntN(11), color.NRGBA{R: 30, G: 30, B: 40, A: 255})
			}
		}
	}
	return img
}

func BenchmarkImagePreview(b *testing.B) {
	for _, size := range []image.Point{{X: 1920, Y: 1080}, {X: 3840, Y: 2160}, {X: 1080, Y: 12000}} {
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, syntheticScreenshot(size.X, size.Y)); err != nil {
			b.Fatal(err)
		}
		store := NewImageStore(b.TempDir())
		stored, err := store.StorePNG(encoded.Bytes())
		if err != nil {
			b.Fatal(err)
		}
		ctx := context.Background()
		b.Run(fmt.Sprintf("render/%dx%d", size.X, size.Y), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = os.Remove(store.PreviewPath(stored.FileName))
				if _, err := store.Preview(ctx, stored.FileName, writeNow); err != nil {
					b.Fatal(err)
				}
			}
			info, err := os.Stat(store.PreviewPath(stored.FileName))
			if err != nil {
				b.Fatal(err)
			}
			b.ReportMetric(float64(info.Size())/1024, "KiB/preview")
		})
		b.Run(fmt.Sprintf("cached/%dx%d", size.X, size.Y), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := store.Preview(ctx, stored.FileName, writeNow); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

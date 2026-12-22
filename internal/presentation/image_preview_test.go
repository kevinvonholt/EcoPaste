package presentation

import (
	"math"
	"testing"
)

func TestLayoutImagePreview(t *testing.T) {
	const width, maxHeight = 336, 180
	for _, test := range []struct {
		name    string
		natural Size
		want    ImagePreviewLayout
	}{
		{"wide screenshot fits whole", Size{1920, 1080}, ImagePreviewLayout{FrameHeight: 180, Fill: true}},
		{"landscape below the limit keeps its ratio", Size{1200, 400}, ImagePreviewLayout{FrameHeight: 112, Fill: true}},
		{"settings screenshot is cropped", Size{484, 448}, ImagePreviewLayout{FrameHeight: 180, Fill: true}},
		{"long screenshot is cropped", Size{1080, 12000}, ImagePreviewLayout{FrameHeight: 180, Fill: true}},
		{"icon keeps its own size", Size{64, 48}, ImagePreviewLayout{FrameHeight: 64, Picture: Size{64, 48}}},
		{"one long edge is not an icon", Size{127, 128}, ImagePreviewLayout{FrameHeight: 180, Fill: true}},
		{"six to one still fills", Size{1200, 200}, ImagePreviewLayout{FrameHeight: 56, Fill: true}},
		{"banner stays whole", Size{3280, 328}, ImagePreviewLayout{FrameHeight: 48, Picture: Size{328, 32.8}}},
		{"short banner is not enlarged", Size{200, 20}, ImagePreviewLayout{FrameHeight: 48, Picture: Size{200, 20}}},
		{"unknown size reserves the full card", Size{}, ImagePreviewLayout{FrameHeight: 180, Picture: Size{336, 180}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := LayoutImagePreview(test.natural, width, maxHeight)
			if math.Abs(got.FrameHeight-test.want.FrameHeight) > 0.01 || got.Fill != test.want.Fill ||
				math.Abs(got.Picture.Width-test.want.Picture.Width) > 0.01 ||
				math.Abs(got.Picture.Height-test.want.Picture.Height) > 0.01 {
				t.Fatalf("layout = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestLayoutImagePreviewStaysWithinCard(t *testing.T) {
	const width = 336
	for _, height := range []float64{80, 96, 120, 180, 280, 480} {
		for _, natural := range []Size{{16, 16}, {127, 127}, {20, 2000}, {2000, 20}, {770, 127}, {4000, 3000}, {1, 1}} {
			got := LayoutImagePreview(natural, width, height)
			if got.FrameHeight <= 0 || got.FrameHeight > height+0.01 {
				t.Errorf("%v at %v: frame height = %v", natural, height, got.FrameHeight)
			}
			if !got.Fill && (got.Picture.Width > width || got.Picture.Height > got.FrameHeight+0.01) {
				t.Errorf("%v at %v: picture %v leaves the %v frame", natural, height, got.Picture, got.FrameHeight)
			}
		}
	}
}

func TestImagePreviewMaxHeightCapsPinnedImages(t *testing.T) {
	for _, test := range []struct {
		height int
		pinned bool
		want   float64
	}{{280, false, 280}, {280, true, 96}, {80, true, 80}} {
		if got := ImagePreviewMaxHeight(test.height, test.pinned); got != test.want {
			t.Errorf("height %d pinned %v = %v, want %v", test.height, test.pinned, got, test.want)
		}
	}
}

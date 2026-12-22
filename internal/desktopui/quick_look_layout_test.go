package desktopui

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestQuickLookLayoutMapsPixelsAtEveryScale(t *testing.T) {
	window := core.Size{Width: 1280, Height: 720}
	for _, ratio := range []float64{1, 1.25, 1.5, 1.75, 2} {
		for _, actual := range []bool{false, true} {
			layout := layoutQuickLook(window, ratio, core.Size{Width: 484, Height: 448}, actual)
			if layout.Percent != 100 || layout.Scaled {
				t.Fatalf("ratio %v actual %v: settings screenshot shown at %d%%", ratio, actual, layout.Percent)
			}
			width := float64(layout.Image.Size.Width) * ratio
			height := float64(layout.Image.Size.Height) * ratio
			if math.Abs(width-484) > 0.01 || math.Abs(height-448) > 0.01 {
				t.Fatalf("ratio %v: 484×448 source covers %v×%v physical pixels", ratio, width, height)
			}
		}
	}
}

func TestQuickLookLayoutStaysOnPhysicalPixels(t *testing.T) {
	for _, ratio := range []float64{1, 1.25, 1.5, 1.75} {
		layout := layoutQuickLook(core.Size{Width: 1097, Height: 617}, ratio, core.Size{Width: 301, Height: 77}, true)
		for _, edge := range []core.Points{
			layout.Card.Origin.X, layout.Card.Origin.Y,
			layout.Body.Origin.X, layout.Body.Origin.Y,
			layout.Image.Origin.X, layout.Image.Origin.Y,
		} {
			pixels := float64(edge) * ratio
			if math.Abs(pixels-math.Round(pixels)) > 0.01 {
				t.Fatalf("ratio %v: edge at %v physical pixels in %+v", ratio, pixels, layout)
			}
		}
	}
}

func TestQuickLookLayoutFitsAndOverflows(t *testing.T) {
	window := core.Size{Width: 1280, Height: 720}
	cases := []struct {
		name          string
		pixels        core.Size
		overX, overY  bool
		scaled, exact bool
	}{
		{name: "small", pixels: core.Size{Width: 16, Height: 16}, exact: true},
		{name: "wide", pixels: core.Size{Width: 6000, Height: 300}, overX: true, scaled: true, exact: true},
		{name: "tall", pixels: core.Size{Width: 600, Height: 9000}, overY: true, scaled: true, exact: true},
		{name: "beyond the bitmap limit", pixels: core.Size{Width: 600, Height: quickLookMaxSide + 1}, scaled: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fit := layoutQuickLook(window, 1, tc.pixels, false)
			if fit.Image.Size.Width > fit.Body.Size.Width || fit.Image.Size.Height > fit.Body.Size.Height {
				t.Fatalf("Fit overflows the viewer: %+v", fit)
			}
			if fit.Scaled != tc.scaled || fit.HasActual != tc.exact {
				t.Fatalf("Fit = %+v", fit)
			}
			if !tc.scaled && fit.Image.Size != tc.pixels {
				t.Fatalf("Fit enlarged the image to %+v", fit.Image.Size)
			}
			actual := layoutQuickLook(window, 1, tc.pixels, true)
			if got := actual.Image.Size.Width > actual.Body.Size.Width; got != tc.overX {
				t.Fatalf("1:1 overflows sideways = %v: %+v", got, actual)
			}
			if got := actual.Image.Size.Height > actual.Body.Size.Height; got != tc.overY {
				t.Fatalf("1:1 overflows downwards = %v: %+v", got, actual)
			}
			for _, layout := range []quickLookLayout{fit, actual} {
				card := layout.Card
				if card.Origin.X < 0 || card.Origin.Y < 0 ||
					card.Origin.X+card.Size.Width > window.Width || card.Origin.Y+card.Size.Height > window.Height {
					t.Fatalf("card leaves the work area: %+v", card)
				}
			}
		})
	}
}

func TestQuickLookLayoutWithoutSize(t *testing.T) {
	layout := layoutQuickLook(core.Size{Width: 1280, Height: 720}, 1, core.Size{}, true)
	if layout.Percent != 0 || layout.HasActual || layout.Image.Size.Width <= 0 || layout.Image.Size.Height <= 0 {
		t.Fatalf("unknown size = %+v", layout)
	}
}

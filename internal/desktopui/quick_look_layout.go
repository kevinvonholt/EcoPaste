package desktopui

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	quickLookMargin        = 32
	quickLookInset         = 8
	quickLookHeaderHeight  = 48
	quickLookMinBodyWidth  = 420
	quickLookMinBodyHeight = 180
	quickLookRadius        = 12
	// quickLookMaxSide is the longest bitmap side Direct2D accepts. A longer
	// image still fits scaled down, but at 1:1 nothing would be drawn.
	quickLookMaxSide = 16384
)

// quickLookLayout places the viewer's card in its window, in points. Percent
// is how many physical pixels one source pixel covers, times a hundred.
//
// Body is relative to the card and Image to the scrolled content of the body.
type quickLookLayout struct {
	Card      core.Bounds
	Header    core.Points
	Body      core.Bounds
	Image     core.Bounds
	Pixels    core.Size
	Percent   int
	Scaled    bool
	HasActual bool
}

// layoutQuickLook sizes an image of pixels for a window with ratio physical
// pixels per point. Fit shrinks it to the window but never enlarges it, and
// actual maps each source pixel to one physical pixel. Every edge lies on a
// physical pixel, or the compositor would blend neighboring source pixels.
func layoutQuickLook(window core.Size, ratio float64, pixels core.Size, actual bool) quickLookLayout {
	if ratio <= 0 {
		ratio = 1
	}
	device := func(points float64) float64 { return math.Round(points * ratio) }
	points := func(device float64) core.Points { return core.Points(device / ratio) }

	windowWidth, windowHeight := device(float64(window.Width)), device(float64(window.Height))
	margin, inset, header := device(quickLookMargin), device(quickLookInset), device(quickLookHeaderHeight)
	maxWidth := max(windowWidth-2*(margin+inset), 1)
	maxHeight := max(windowHeight-2*margin-header-inset, 1)

	layout := quickLookLayout{Pixels: pixels}
	sourceWidth, sourceHeight := float64(pixels.Width), float64(pixels.Height)
	// Until the size is known the hidden picture fills the smallest body, so
	// it has a size to load at.
	imageWidth := min(device(quickLookMinBodyWidth), maxWidth)
	imageHeight := min(device(quickLookMinBodyHeight), maxHeight)
	if sourceWidth > 0 && sourceHeight > 0 {
		fit := min(1, maxWidth/sourceWidth, maxHeight/sourceHeight)
		layout.HasActual = max(sourceWidth, sourceHeight) <= quickLookMaxSide
		layout.Scaled = fit < 1
		scale := fit
		if actual && layout.HasActual {
			scale = 1
		}
		imageWidth = max(math.Round(sourceWidth*scale), 1)
		imageHeight = max(math.Round(sourceHeight*scale), 1)
		layout.Percent = max(int(math.Round(scale*100)), 1)
	}
	bodyWidth := min(max(imageWidth, device(quickLookMinBodyWidth)), maxWidth)
	bodyHeight := min(max(imageHeight, device(quickLookMinBodyHeight)), maxHeight)
	cardWidth := bodyWidth + 2*inset
	cardHeight := bodyHeight + header + inset

	layout.Header = points(header)
	layout.Body = core.Bounds{
		Origin: core.Point{X: points(inset), Y: points(header)},
		Size:   core.Size{Width: points(bodyWidth), Height: points(bodyHeight)},
	}
	layout.Image = core.Bounds{
		Origin: core.Point{
			X: points(math.Floor(max(bodyWidth-imageWidth, 0) / 2)),
			Y: points(math.Floor(max(bodyHeight-imageHeight, 0) / 2)),
		},
		Size: core.Size{Width: points(imageWidth), Height: points(imageHeight)},
	}
	layout.Card = core.Bounds{
		Origin: core.Point{
			X: points(math.Floor((windowWidth - cardWidth) / 2)),
			Y: points(math.Floor((windowHeight - cardHeight) / 2)),
		},
		Size: core.Size{Width: points(cardWidth), Height: points(cardHeight)},
	}
	return layout
}

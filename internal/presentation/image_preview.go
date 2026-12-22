package presentation

import "math"

const (
	// PinnedImagePreviewMaxHeight keeps pinned images from pushing the normal
	// rows out of the first screen.
	PinnedImagePreviewMaxHeight = 96

	// smallImageEdge separates icons, which stay at their own size, from
	// pictures that fill the card.
	smallImageEdge    = 128
	smallImagePadding = 16

	// ultraWideRatio marks banners that would shrink to a sliver or lose most
	// of their width when they filled the card.
	ultraWideRatio     = 6
	ultraWidePadding   = 8
	ultraWideMinHeight = 48
)

// ImagePreviewLayout is the space an image card reserves from the item's stored
// dimensions, before anything is decoded, so a loading picture never moves the
// rows around it.
type ImagePreviewLayout struct {
	// FrameHeight is the card's height; its width is the row's.
	FrameHeight float64
	// Fill covers the frame from its top edge, cropping what does not fit.
	Fill bool
	// Picture is the size of the whole picture centered in the frame when Fill
	// is unset.
	Picture Size
}

// ImagePreviewMaxHeight returns the tallest frame one card may take.
func ImagePreviewMaxHeight(height int, pinned bool) float64 {
	if pinned {
		return float64(min(height, PinnedImagePreviewMaxHeight))
	}
	return float64(height)
}

// LayoutImagePreview places a picture of natural size in a card of width up to
// maxHeight tall. Pictures fill the width and keep their top when they are too
// tall, so a long screenshot shows readable text. Icons are not enlarged and
// ultra-wide banners stay whole.
func LayoutImagePreview(natural Size, width, maxHeight float64) ImagePreviewLayout {
	if natural.Width <= 0 || natural.Height <= 0 {
		return ImagePreviewLayout{FrameHeight: maxHeight, Picture: Size{Width: width, Height: maxHeight}}
	}
	if natural.Width < smallImageEdge && natural.Height < smallImageEdge {
		picture := FitSize(natural, width-smallImagePadding, maxHeight-smallImagePadding)
		return ImagePreviewLayout{FrameHeight: picture.Height + smallImagePadding, Picture: picture}
	}
	if natural.Width/natural.Height > ultraWideRatio {
		picture := FitSize(natural, width-ultraWidePadding, maxHeight-ultraWidePadding)
		return ImagePreviewLayout{
			FrameHeight: math.Max(picture.Height+ultraWidePadding, ultraWideMinHeight),
			Picture:     picture,
		}
	}
	return ImagePreviewLayout{
		FrameHeight: math.Min(width*natural.Height/natural.Width, maxHeight),
		Fill:        true,
	}
}

package settings

import "fmt"

// ImagePreviewSize selects how tall image cards may be in the list.
type ImagePreviewSize string

const (
	// ImagePreviewDensity keeps the thumbnail size of the density preset. It is
	// the default for settings files written before this choice existed.
	ImagePreviewDensity ImagePreviewSize = "density"
	ImagePreviewSmall   ImagePreviewSize = "small"
	ImagePreviewMedium  ImagePreviewSize = "medium"
	ImagePreviewLarge   ImagePreviewSize = "large"
	ImagePreviewCustom  ImagePreviewSize = "custom"
)

const (
	imagePreviewSmallHeight  = 120
	imagePreviewMediumHeight = 180
	imagePreviewLargeHeight  = 280

	// ImagePreviewMinHeight, ImagePreviewMaxHeight and ImagePreviewHeightStep
	// bound a custom image height.
	ImagePreviewMinHeight  = 80
	ImagePreviewMaxHeight  = 480
	ImagePreviewHeightStep = 10
)

// ImageHeight returns the tallest image card the list shows, or 0 when images
// follow the density preset.
func (d Display) ImageHeight() uint32 {
	switch d.ImagePreviewSize {
	case ImagePreviewSmall:
		return imagePreviewSmallHeight
	case ImagePreviewMedium:
		return imagePreviewMediumHeight
	case ImagePreviewLarge:
		return imagePreviewLargeHeight
	case ImagePreviewCustom:
		return d.ImagePreviewHeight
	default:
		return 0
	}
}

// ValidImagePreviewHeight reports whether height is a selectable custom height.
func ValidImagePreviewHeight(height uint32) bool {
	return height >= ImagePreviewMinHeight && height <= ImagePreviewMaxHeight &&
		height%ImagePreviewHeightStep == 0
}

func validateImagePreview(d Display) error {
	if err := validateOneOf("clipboard.display.imagePreviewSize", d.ImagePreviewSize,
		ImagePreviewDensity, ImagePreviewSmall, ImagePreviewMedium, ImagePreviewLarge, ImagePreviewCustom); err != nil {
		return err
	}
	if !ValidImagePreviewHeight(d.ImagePreviewHeight) {
		return fmt.Errorf("clipboard.display.imagePreviewHeight is invalid: %d", d.ImagePreviewHeight)
	}
	return nil
}

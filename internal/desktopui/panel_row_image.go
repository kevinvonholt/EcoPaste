package desktopui

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// historyRowImageDecodeEdge caps the decoded length of an image file that was
// copied from disk. Direct2D cannot draw a bitmap longer than 16384 pixels, and
// filling a card's width with a very tall one would ask for that much.
const historyRowImageDecodeEdge = 8192

// imagePreviewModel is a history model that can supply a sharper picture than
// a row's thumbnail. Large cards use it when it is there.
type imagePreviewModel interface {
	ImagePreview(ctx context.Context, id string) (string, error)
}

// historyRowImageWidth is the width a large image card fills.
func historyRowImageWidth() float64 {
	return historyRowContentWidth() - 2*panelSurfaceBorder
}

// historyRowImageCard shows an image across the row. The frame is sized from
// the stored dimensions alone, so the row keeps its height while the picture
// loads and when it fails.
func historyRowImageCard(cx *core.Scope, state *panelState, item presentation.HistoryRow, maxHeight int) core.Node {
	layout := presentation.LayoutImagePreview(
		presentation.Size{Width: float64(item.ImageWidth), Height: float64(item.ImageHeight)},
		historyRowImageWidth(),
		presentation.ImagePreviewMaxHeight(maxHeight, item.Pinned),
	)
	source, placeholder := historyRowImageSource(cx, state, item)
	fade := 200 * time.Millisecond
	if ui.ReduceMotion(cx) {
		fade = time.Nanosecond
	}
	picture := core.Image{
		SourceFunc:   source.Get,
		Placeholder:  placeholder,
		ResizeMode:   core.Contain,
		FadeDuration: fade,
		MaxPixels:    historyRowImageDecodeEdge,
		TestID:       "history-row-image-" + item.ID,
		Style: core.Style{
			Width: core.Pt(core.Points(layout.Picture.Width)), Height: core.Pt(core.Points(layout.Picture.Height)),
			MaxWidth: core.Pct(100), FlexShrink: core.NoShrink,
		},
	}
	if layout.Fill {
		picture.ResizeMode = core.Cover
		picture.Style = core.Style{
			Width: core.Pct(100), Height: core.Pct(100),
			ObjectPosition: core.ObjectPosition{X: core.PositionCenter, Y: core.PositionStart},
		}
	}
	return core.View{
		TestID: "history-row-image-frame-" + item.ID,
		Style: core.Style{
			Width: core.Pct(100), Height: core.Pt(core.Points(layout.FrameHeight)), FlexShrink: core.NoShrink,
			Position: core.Relative, Overflow: core.Hidden,
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			CornerRadius: historyRowImageRadius, BorderCurve: core.BorderCurveContinuous,
		},
		StyleFunc: ui.Filled(ui.ColorsOf(cx).Inset),
		Children:  []core.Node{picture},
	}
}

// historyRowImageSource returns the card's picture and what shows until it
// loads. A captured image starts from its thumbnail while the model finds or
// renders the preview off the UI thread; leaving the list cancels that.
func historyRowImageSource(cx *core.Scope, state *panelState, item presentation.HistoryRow) (*core.Signal[core.ImageSource], core.ImageSource) {
	row := core.ImageSource{URI: fileURI(item.ImagePath)}
	source := core.NewSignalFunc(cx, core.ImageSource{}, core.ImageSource.Same)
	model, ok := state.model.History.(imagePreviewModel)
	if !ok || item.Kind != "image" {
		source.Set(row)
		return source, core.ImageSource{}
	}
	ctx := cx.Context()
	go func() {
		path, err := model.ImagePreview(ctx, item.ID)
		if ctx.Err() != nil {
			return
		}
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("load image card preview", "module", "desktopui.history", "error", err)
		}
		cx.Post(func() {
			if err != nil || path == "" {
				source.Set(row)
				return
			}
			source.Set(core.ImageSource{URI: fileURI(path)})
		})
	}()
	return source, row
}

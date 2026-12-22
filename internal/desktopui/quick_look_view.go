package desktopui

import (
	"fmt"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// quickLookNoFade shows a decoded picture at once; 0 is the platform's fade.
const quickLookNoFade = time.Nanosecond

// View is the content of the viewer's window: a backdrop over the monitor's
// work area with the image card in its middle. It holds nothing while closed,
// so a hidden window keeps no pixels of the last image.
func (q *QuickLook) View(cx *core.Scope) core.Node {
	preparePanelScope(cx)
	q.scope = cx
	return core.Show{
		When: func() bool {
			state := q.panel.Get()
			return state != nil && state.quickLook.open.Get()
		},
		Then: func(cx *core.Scope) core.Node {
			return quickLookBackdrop(cx, q.panel.Get())
		},
	}
}

func quickLookBackdrop(cx *core.Scope, state *panelState) core.Node {
	image := core.NewMemo(cx, state.quickLookImage)
	layout := core.NewMemo(cx, state.quickLookLayout)
	colors := ui.ColorsOf(cx)
	surface := ui.Themed(cx, func() core.Style {
		return core.Style{Background: panelCardSurface(colors.Now(), cx.Dark())}
	})
	card := core.View{
		TestID:    "quick-look-card",
		Role:      core.RoleDialog,
		LabelFunc: state.quickLookTitle,
		NoFocus:   true,
		// Taking the press keeps a click beside the image from closing the
		// viewer through the backdrop.
		OnPress: func(core.PressEvent) {},
		Style: core.Style{
			Position:     core.Absolute,
			CornerRadius: quickLookRadius,
			BorderCurve:  core.BorderCurveContinuous,
			Overflow:     core.Hidden,
		},
		StyleFunc: func() core.Style {
			style := quickLookBox(layout.Get().Card)
			style.Background = surface().Background
			return style
		},
		Children: []core.Node{
			quickLookHeader(cx, state, image, layout),
			core.View{
				TestID:    "quick-look-body",
				Style:     core.Style{Position: core.Absolute, Overflow: core.Hidden, Background: colors.Inset()},
				StyleFunc: func() core.Style { return quickLookBox(layout.Get().Body) },
				Children: []core.Node{
					// A new key rebuilds the picture, so neither the pixels
					// nor the scroll position of the last image survive.
					quickLookPictures(cx, state, image, layout),
					quickLookFailure(cx, state, image),
				},
			},
		},
	}
	return core.View{
		TestID:  "quick-look",
		NoFocus: true,
		Style: core.Style{
			Width: core.Pct(100), Height: core.Pct(100),
			Background: ui.Alpha(core.RGB(0x000000), 0.55),
		},
		OnPress:  func(core.PressEvent) { state.pressQuickLookBackdrop() },
		Children: []core.Node{card},
	}
}

func quickLookBox(box core.Bounds) core.Style {
	return core.Style{
		Left: core.Pt(box.Origin.X), Top: core.Pt(box.Origin.Y),
		Width: core.Pt(box.Size.Width), Height: core.Pt(box.Size.Height),
	}
}

func quickLookHeader(cx *core.Scope, state *panelState, image *core.Memo[quickLookImage], layout *core.Memo[quickLookLayout]) core.Node {
	colors := ui.ColorsOf(cx)
	actual := state.quickLook.actual
	return core.View{
		Style: core.Style{
			Position:   core.Absolute,
			Left:       core.Pt(0),
			Right:      core.Pt(0),
			Top:        core.Pt(0),
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Padding:    core.Edges{Left: 14, Right: quickLookInset},
			Gap:        4,
		},
		StyleFunc: func() core.Style { return core.Style{Height: core.Pt(layout.Get().Header)} },
		Children: []core.Node{
			core.View{
				Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2},
				Children: []core.Node{
					core.Text{
						ContentFunc: state.quickLookTitle,
						MaxLines:    1,
						Style:       core.Style{FontSize: previewTitleFontSize, FontWeight: ui.Bold},
						StyleFunc:   func() core.Style { return core.Style{Color: colors.Text()} },
					},
					core.Text{
						TestID:      "quick-look-meta",
						ContentFunc: func() string { return quickLookMeta(layout.Get(), image.Get().bytes) },
						MaxLines:    1,
						Style:       core.Style{FontSize: previewMetaFontSize, LineHeight: previewMetaHeight},
						StyleFunc:   func() core.Style { return core.Style{Color: colors.Muted()} },
					},
				},
			},
			quickLookZoomButton(cx, i18n.PreviewFitHint, "mod+-", pillButtonSpec{
				text:     func() string { return i18n.T(i18n.PreviewFit) },
				testID:   "quick-look-fit",
				selected: func() bool { return !actual.Get() },
				onPress:  func() { state.setQuickLookActual(false) },
			}),
			quickLookZoomButton(cx, i18n.PreviewActualSizeHint, "mod+=", pillButtonSpec{
				text:     func() string { return i18n.T(i18n.PreviewActualSize) },
				testID:   "quick-look-actual",
				selected: actual.Get,
				disabled: func() bool { return !layout.Get().HasActual },
				onPress:  func() { state.setQuickLookActual(true) },
			}),
			panelIconButton(cx, iconButtonSpec{
				icon: iconClose,
				// The window mounts hidden, where a lazily resolved icon
				// misses the first paint.
				staticIcon: true,
				label:      func() string { return i18n.T(i18n.PreviewClose) },
				tooltip:    func() string { return i18n.T(i18n.PreviewClose) + " (" + cx.KeyLabel("escape") + ")" },
				testID:     "quick-look-close",
				onPress:    state.closeQuickLook,
			}),
		},
	}
}

func quickLookZoomButton(cx *core.Scope, hint i18n.Key, key string, spec pillButtonSpec) core.Node {
	return ui.Tooltip{
		TextFunc:  func() string { return i18n.T(hint) + " (" + cx.KeyLabel(key) + ")" },
		Placement: core.PlaceBottom,
		Trigger:   pillButton(cx, spec),
	}
}

func (s *panelState) quickLookTitle() string {
	if row, ok := s.selectedRow(); ok && row.Kind == "files" && len(row.Files) > 0 && row.Files[0].Name != "" {
		return row.Files[0].Name
	}
	return i18n.T(i18n.PreviewTitleImage)
}

func quickLookMeta(layout quickLookLayout, bytes int64) string {
	var parts []string
	if layout.Percent > 0 {
		parts = append(parts, fmt.Sprintf("%d × %d", int(layout.Pixels.Width), int(layout.Pixels.Height)))
	}
	if bytes > 0 {
		parts = append(parts, presentation.FormatBytes(bytes))
	}
	if layout.Percent > 0 {
		parts = append(parts, fmt.Sprintf("%d%%", layout.Percent))
	}
	return strings.Join(parts, " · ")
}

func quickLookPictures(cx *core.Scope, state *panelState, image *core.Memo[quickLookImage], layout *core.Memo[quickLookLayout]) core.Node {
	key := core.NewMemo(cx, func() quickLookKey { return image.Get().key })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		current := key.Get()
		if current.path == "" {
			return core.View{}
		}
		return quickLookScroller(state, layout, quickLookPicture(state, current, layout))
	})
}

// quickLookScroller nests one scroll view per axis, since NSGo scrolls along
// one. The vertical one is outside, so the wheel moves a tall image.
func quickLookScroller(state *panelState, layout *core.Memo[quickLookLayout], picture core.Node) core.Node {
	v := state.quickLook
	content := func() core.Size {
		l := layout.Get()
		return core.Size{
			Width:  max(l.Image.Size.Width, l.Body.Size.Width),
			Height: max(l.Image.Size.Height, l.Body.Size.Height),
		}
	}
	return core.Scroll{
		TestID: "quick-look-scroll",
		Ref:    v.vertical,
		Style:  core.Style{Width: core.Pct(100), Height: core.Pct(100)},
		OnScroll: func(event core.ScrollEvent) {
			if !event.Stale {
				v.offset.Y = event.Offset.Y
			}
		},
		Children: []core.Node{core.Scroll{
			TestID:     "quick-look-scroll-x",
			Ref:        v.horizontal,
			Horizontal: true,
			NoShrink:   true,
			Style:      core.Style{Width: core.Pct(100)},
			StyleFunc:  func() core.Style { return core.Style{Height: core.Pt(content().Height)} },
			OnScroll: func(event core.ScrollEvent) {
				if !event.Stale {
					v.offset.X = event.Offset.X
				}
			},
			Children: []core.Node{core.View{
				Style: core.Style{FlexShrink: core.NoShrink},
				StyleFunc: func() core.Style {
					size := content()
					return core.Style{Width: core.Pt(size.Width), Height: core.Pt(size.Height)}
				},
				Children: []core.Node{picture},
			}},
		}},
	}
}

// quickLookPicture stacks a smooth layer for a scaled-down image under an
// unscaled one. Smooth decodes to about the size shown and is not decoded
// again for a slightly larger one, while nearest always keeps every source
// pixel, which 1:1 needs. The smooth layer stays until the other has loaded,
// so switching to 1:1 never shows an empty card.
func quickLookPicture(state *panelState, key quickLookKey, layout *core.Memo[quickLookLayout]) core.Node {
	v := state.quickLook
	source := core.ImageSource{URI: fileURI(key.path)}
	layer := func(testID string, sampling core.ImageSampling, visible func() bool) func(*core.Scope) core.Node {
		return func(*core.Scope) core.Node {
			return core.Image{
				TestID:       testID,
				Source:       source,
				ResizeMode:   core.Contain,
				Sampling:     sampling,
				FadeDuration: quickLookNoFade,
				LabelFunc:    func() string { return i18n.T(i18n.PreviewImageLabel) },
				Style: core.Style{
					Position: core.Absolute,
					Left:     core.Pt(0), Top: core.Pt(0),
					Width: core.Pct(100), Height: core.Pct(100),
				},
				StyleFunc: func() core.Style {
					if visible() {
						return core.Style{Opacity: core.Alpha(1)}
					}
					return core.Style{Opacity: core.Alpha(0)}
				},
				OnLoad: func(pixels core.Size) {
					state.quickLookLoaded(key, pixels, sampling == core.ImageSamplingNearest)
				},
				OnError: func(err error) { state.quickLookLoadFailed(key, err) },
			}
		}
	}
	sized := func() bool { return layout.Get().Percent > 0 }
	unscaled := func() bool { return v.actual.Get() || !layout.Get().Scaled }
	return core.View{
		TestID:    "quick-look-image",
		NoFocus:   true,
		Style:     core.Style{Position: core.Absolute},
		StyleFunc: func() core.Style { return quickLookBox(layout.Get().Image) },
		OnPress: func(event core.PressEvent) {
			if event.Clicks == 2 {
				state.setQuickLookActual(!v.actual.Get())
			}
		},
		OnPan: state.panQuickLook,
		Children: []core.Node{
			core.Show{
				When: func() bool { return layout.Get().Scaled },
				Then: layer("quick-look-smooth", core.ImageSamplingSmooth, func() bool {
					return !v.actual.Get() || !v.load.Get().sharp
				}),
			},
			core.Show{
				When: unscaled,
				Then: layer("quick-look-sharp", core.ImageSamplingNearest, sized),
			},
		},
	}
}

func quickLookFailure(cx *core.Scope, state *panelState, image *core.Memo[quickLookImage]) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{
		When: func() bool {
			current, load := image.Get(), state.quickLook.load.Get()
			return current.failed || (load.failed && load.key == current.key)
		},
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				TestID: "quick-look-failure",
				Style: core.Style{
					Position: core.Absolute,
					Left:     core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0),
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 12,
					Background: colors.Inset(),
				},
				Children: []core.Node{
					ui.Text(i18n.T(i18n.PreviewImageFailed), 13, ui.Regular, colors.Muted),
					pillButton(cx, pillButtonSpec{
						text:    func() string { return i18n.T(i18n.PreviewRetry) },
						testID:  "quick-look-retry",
						variant: pillAccent,
						onPress: state.retryQuickLook,
					}),
				},
			}
		},
	}
}

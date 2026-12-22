package desktopui

import (
	"math"
	"strconv"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	imagePreviewSizePath   = "display.imagePreviewSize"
	imagePreviewHeightPath = "display.imagePreviewHeight"

	// imagePreviewHeightDelay coalesces a held stepper button into one save.
	imagePreviewHeightDelay = 250 * time.Millisecond
)

func imagePreviewSection(cx *core.Scope, state *settingsState, values presentation.SettingsValues, output ui.Colors, disabled func() bool, apply applyFunc) core.Node {
	option := func(size settings.ImagePreviewSize, label i18n.Key) ui.Option[string] {
		return ui.Option[string]{Value: string(size), LabelFunc: func() string { return i18n.T(label) }}
	}
	rows := []core.Node{
		selectRow(i18n.T(i18n.SettingsImagePreviewSize), "", imagePreviewSizePath,
			func() string { return values.ImagePreviewSize },
			[]ui.Option[string]{
				option(settings.ImagePreviewDensity, i18n.SettingsImagePreviewDensity),
				option(settings.ImagePreviewSmall, i18n.SettingsImagePreviewSmall),
				option(settings.ImagePreviewMedium, i18n.SettingsImagePreviewMedium),
				option(settings.ImagePreviewLarge, i18n.SettingsImagePreviewLarge),
				option(settings.ImagePreviewCustom, i18n.SettingsImagePreviewCustom),
			}, disabled, apply),
	}
	if values.ImagePreviewSize == string(settings.ImagePreviewCustom) {
		rows = append(rows, ui.FormRow{
			Title:    i18n.T(i18n.SettingsImagePreviewHeight),
			Disabled: disabled,
			Control: ui.NumberInput{
				Value:          func() float64 { return float64(state.imageHeight.Get()) },
				OnChange:       state.setImageHeight,
				Min:            settings.ImagePreviewMinHeight,
				Max:            settings.ImagePreviewMaxHeight,
				Step:           settings.ImagePreviewHeightStep,
				Disabled:       disabled,
				Label:          i18n.T(i18n.SettingsImagePreviewHeight),
				IncrementLabel: i18n.T(i18n.SettingsImagePreviewHeightIncrease),
				DecrementLabel: i18n.T(i18n.SettingsImagePreviewHeightDecrease),
				Style:          core.Style{Width: core.Pt(160)},
				TestID:         "settings-display-imagePreviewHeight",
			},
		})
	}
	return settingsSection(cx, output, i18n.T(i18n.SettingsImagePreview), &settingsHelp{
		key: i18n.SettingsImagePreviewHint,
		id:  "settings-info-image-preview",
	}, rows...)
}

// setImageHeight updates the field through its own signal and saves once the
// value settles. Going through the settings values would rebuild the page and
// drop the stepper button that is being held.
func (s *settingsState) setImageHeight(value float64) {
	height := uint32(math.Round(value))
	if s.readOnly || s.model == nil || s.post == nil || height == s.imageHeight.Get() {
		return
	}
	s.imageHeight.Set(height)
	if s.imageHeightSave != nil {
		s.imageHeightSave()
	}
	// Armed from the stepper's own handler, the timer would belong to the page
	// and leaving the tab would drop the save, so the window scope owns it.
	s.scope.Run(func() {
		s.imageHeightSave = s.scope.AfterFunc(imagePreviewHeightDelay, func() {
			s.imageHeightSave = nil
			s.applyRemote(imagePreviewHeightPath, strconv.FormatUint(uint64(height), 10), func() {
				s.replaceValues(s.model.Load())
			})
		})
	})
}

// syncImageHeight takes a reloaded height unless an edit is waiting to be saved.
func (s *settingsState) syncImageHeight(values presentation.SettingsValues) {
	if s.imageHeightSave == nil {
		s.imageHeight.Set(values.ImagePreviewHeight)
	}
}

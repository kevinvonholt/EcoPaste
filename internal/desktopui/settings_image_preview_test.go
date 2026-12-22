package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type appliedSetting struct {
	path  string
	value any
}

func startImagePreviewSettings(t *testing.T, model *fakeSettings) (*nsgotest.App, chan appliedSetting) {
	t.Helper()
	applied := make(chan appliedSetting, 8)
	model.applyFn = func(path string, value any) { applied <- appliedSetting{path, value} }
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: model, Version: "2.1.0"})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-appearance")
	return app, applied
}

// waitApplied keeps the app's clock running, which the delayed save needs.
func waitApplied(t *testing.T, app *nsgotest.App, applied <-chan appliedSetting) appliedSetting {
	t.Helper()
	var got appliedSetting
	app.WaitUntil(2*time.Second, func() bool {
		select {
		case got = <-applied:
			return true
		default:
			return false
		}
	})
	return got
}

func TestSettingsImagePreviewSizeRevealsCustomHeight(t *testing.T) {
	app, applied := startImagePreviewSettings(t, &fakeSettings{values: presentation.SettingsValues{
		Density: "standard", ImagePreviewSize: "density", ImagePreviewHeight: 180,
	}})
	const size = "id:settings-display-imagePreviewSize"
	app.WaitFor(size+" >> text:"+i18n.T(i18n.SettingsImagePreviewDensity), 2*time.Second)
	if app.Exists("id:settings-display-imagePreviewHeight") {
		t.Fatal("custom height is shown for a preset")
	}
	app.Press(size)
	app.WaitFor("id:settings-display-imagePreviewSize-4", 2*time.Second)
	app.Press("id:settings-display-imagePreviewSize-4")
	if got := waitApplied(t, app, applied); got != (appliedSetting{"display.imagePreviewSize", "custom"}) {
		t.Fatalf("applied %+v", got)
	}
	app.WaitFor("text:"+i18n.T(i18n.SettingsImagePreviewHeight), 2*time.Second)
	app.WaitFor("id:settings-display-imagePreviewHeight", 2*time.Second)
}

func TestSettingsCustomImageHeightSavesSettledValueOnce(t *testing.T) {
	model := &fakeSettings{values: presentation.SettingsValues{
		Density: "standard", ImagePreviewSize: "custom", ImagePreviewHeight: 180,
	}}
	app, applied := startImagePreviewSettings(t, model)
	increase := "label:" + i18n.T(i18n.SettingsImagePreviewHeightIncrease)
	button := app.WaitFor(increase, 2*time.Second).ID
	for range 3 {
		app.Press(increase)
	}
	if got := app.WaitFor(increase, 2*time.Second).ID; got != button {
		t.Error("stepping rebuilt the button being pressed")
	}
	if got := waitApplied(t, app, applied); got != (appliedSetting{"display.imagePreviewHeight", "210"}) {
		t.Fatalf("applied %+v, want the settled height", got)
	}
	app.Advance(2 * imagePreviewHeightDelay)
	select {
	case got := <-applied:
		t.Fatalf("an intermediate height was saved too: %+v", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestSettingsCustomImageHeightSavesAfterLeavingTheTab(t *testing.T) {
	app, applied := startImagePreviewSettings(t, &fakeSettings{values: presentation.SettingsValues{
		Density: "standard", ImagePreviewSize: "custom", ImagePreviewHeight: 180,
	}})
	decrease := "label:" + i18n.T(i18n.SettingsImagePreviewHeightDecrease)
	app.WaitFor(decrease, 2*time.Second)
	app.Press(decrease)
	app.Press("id:settings-tab-general")
	if got := waitApplied(t, app, applied); got != (appliedSetting{"display.imagePreviewHeight", "170"}) {
		t.Fatalf("applied %+v, want the height chosen before the tab changed", got)
	}
}

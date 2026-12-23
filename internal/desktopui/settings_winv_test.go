package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const winVSwitch = "id:settings-shortcut-win-v"

func startWinVSettings(t *testing.T, model *fakeSettings) *nsgotest.App {
	t.Helper()
	var app *nsgotest.App
	window := Model{Settings: model, Version: "2.0.0"}
	window.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(window)(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(480, 900))
	app.WaitFor("text:"+i18n.T(i18n.SettingsOpenPreference), 2*time.Second)
	return app
}

func waitSwitch(t *testing.T, app *nsgotest.App, checked bool) {
	t.Helper()
	app.WaitUntil(2*time.Second, func() bool {
		views := app.Query(winVSwitch)
		return len(views) == 1 && views[0].Props.Checked == checked
	})
	if got := app.Find(winVSwitch).Props.Checked; got != checked {
		t.Fatalf("Win+V switch checked = %v, want %v", got, checked)
	}
}

func TestSettingsWinVRowOnlyAppearsWhereSupported(t *testing.T) {
	app := startWinVSettings(t, &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US", WinV: true}})
	if app.Exists(winVSwitch) {
		t.Fatal("the Win+V option is offered by a host that cannot answer it")
	}
}

func TestSettingsWinVSwitchAppliesAndExplainsItself(t *testing.T) {
	model := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US", WinVSupported: true}}
	applied := make(chan any, 2)
	model.applyFn = func(path string, value any) {
		if path == presentation.WinVPath {
			model.values.WinV = value == true
			applied <- value
		}
	}
	app := startWinVSettings(t, model)
	waitSwitch(t, app, false)
	if got := app.Find(winVSwitch).Props.Label; got != i18n.T(i18n.SettingsWinV) {
		t.Fatalf("switch label = %q", got)
	}
	revealSettingsInfo(t, app, "settings-info-shortcut-win-v", i18n.T(i18n.SettingsWinVHelp))
	for _, want := range []bool{true, false} {
		app.Press(winVSwitch)
		waitSwitch(t, app, want)
		select {
		case got := <-applied:
			if got != want {
				t.Fatalf("applied %v, want %v", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("the Win+V option was not applied")
		}
	}
}

func TestSettingsWinVFailureShowsReasonAndTurnsBackOff(t *testing.T) {
	model := newShortcutTestSettings()
	model.values.WinVSupported = true
	reason := i18n.Tf(i18n.ShortcutRegister, "Win+V")
	model.applyErr = errors.New(reason)
	app := startShortcutSettings(t, model)
	app.WaitFor(winVSwitch, 2*time.Second)
	app.Press(winVSwitch)
	if call := waitShortcutApply(t, model); call.path != presentation.WinVPath {
		t.Fatalf("applied %+v, want the Win+V option", call)
	}
	app.WaitFor("text:"+reason, 2*time.Second)
	waitSwitch(t, app, false)
}

func TestSettingsAppRulesOfferShortcutExclusion(t *testing.T) {
	const appID = `C:\Games\Game.exe`
	model := &fakeSettings{values: presentation.SettingsValues{
		Sort: "updatedAtDesc", Retention: "forever",
		Apps: []presentation.SettingsApp{{ID: appID, Name: "Game", Mode: sourceapp.ModeBlockCapture}},
	}}
	applied := make(chan presentation.SettingsAppSelection, 2)
	model.applyFn = func(path string, value any) {
		if selection, ok := value.(presentation.SettingsAppSelection); ok {
			model.values.Apps[0].Mode = selection.Mode
			applied <- selection
		}
	}
	app := startWinVSettings(t, model)
	app.Press("id:settings-tab-clipboard")
	app.WaitFor("id:settings-app-rules-0", 2*time.Second)
	app.Press("id:settings-app-rules-0")
	// Not capturing from the app leaves its shortcut rule available, while a
	// rule about what to capture has nothing left to decide.
	waitRuleCheckbox(t, app, "settings-app-rule-0-skipPasswords", false, true)
	waitRuleCheckbox(t, app, "settings-app-rule-0-blockShortcuts", false, false)
	app.Press("id:settings-app-rule-0-blockShortcuts")
	waitRuleCheckbox(t, app, "settings-app-rule-0-blockShortcuts", true, false)
	waitRuleCheckbox(t, app, "settings-app-rule-0-blockCapture", true, false)
	waitRuleCheckbox(t, app, "settings-app-rule-0-blockWake", false, false)
	select {
	case got := <-applied:
		if got.ID != appID || got.Mode != sourceapp.ModeBlockCapture|sourceapp.ModeBlockShortcuts {
			t.Fatalf("applied = %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the shortcut rule was not applied")
	}
	panel := app.Find("id:settings-app-rule-0-blockShortcuts")
	for panel.Props.Role != core.RoleDialog && panel.Parent != nil {
		panel = panel.Parent
	}
	if height := panel.Frame.Size.Height; height <= 0 || height > sourceAppRulesHeight {
		t.Fatalf("rule panel height = %v, want within the %v its placement reserves", height, sourceAppRulesHeight)
	}
}

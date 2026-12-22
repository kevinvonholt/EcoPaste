package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) {
	i18n.SetLanguage("en-US")
	nsgotest.Main(m)
}

func TestSettingsWindowTabsAndActions(t *testing.T) {
	settings := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US", Sort: "updatedAtDesc"}}
	model := Model{Settings: settings, Version: "2.0.0"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	for _, tab := range []string{"general", "appearance", "clipboard", "interaction", "data", "about"} {
		if !app.Exists("id:settings-tab-" + tab) {
			t.Fatalf("settings tab %q is missing", tab)
		}
	}
	app.Press("id:settings-tab-data")
	app.WaitFor("id:settings-open-data-dir", 2*time.Second)
	app.Press("id:settings-open-data-dir")
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && settings.openDirCalls.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if settings.openDirCalls.Load() != 1 {
		t.Fatalf("OpenDataDir calls = %d, want 1", settings.openDirCalls.Load())
	}
	app.Press("id:settings-tab-about")
	app.WaitFor("text:2.0.0", 2*time.Second)
	if !app.Exists("text:2.0.0") {
		t.Fatal("about tab did not show the version")
	}
}

func TestSettingsSelectsRenderStoredValues(t *testing.T) {
	defaults := settings.Default()
	settingsModel := &fakeSettings{values: presentation.SettingsValues{
		Theme:          string(defaults.Appearance.Theme),
		Language:       string(defaults.Appearance.Language),
		Density:        string(defaults.Clipboard.Display.Density),
		WindowPosition: string(defaults.Clipboard.Window.Position),
		Sort:           string(defaults.Clipboard.Content.Sort),
		AutoPaste:      string(defaults.Clipboard.Content.AutoPaste),
		SecretHandling: string(defaults.Clipboard.Sensitive.Handling),
	}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: settingsModel, Version: "2.0.0"})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-appearance")
	for _, key := range []i18n.Key{i18n.SettingsThemeAuto, i18n.SettingsLanguageAuto, i18n.SettingsDensityStandard} {
		label := i18n.T(key)
		app.WaitFor("text:"+label+" >> nth=0", 2*time.Second)
		if !app.Exists("text:" + label) {
			t.Fatalf("appearance tab does not show the stored %q value", label)
		}
	}
	app.Press("id:settings-tab-interaction")
	for _, key := range []i18n.Key{i18n.SettingsPositionFollow, i18n.SettingsDoubleClickPaste} {
		label := i18n.T(key)
		app.WaitFor("text:"+label+" >> nth=0", 2*time.Second)
		if !app.Exists("text:" + label) {
			t.Fatalf("interaction tab does not show the stored %q value", label)
		}
	}
	app.Press("id:settings-tab-data")
	label := i18n.T(i18n.SettingsSecretMask)
	app.WaitFor("text:"+label+" >> nth=0", 2*time.Second)
	if !app.Exists("text:" + label) {
		t.Fatalf("data tab does not show the stored %q value", label)
	}
}

func TestSettingsSelectAppliesAndShowsNewValue(t *testing.T) {
	settingsModel := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "auto"}}
	appliedTheme := make(chan string, 1)
	settingsModel.applyFn = func(path string, value any) {
		theme, ok := value.(string)
		if !ok {
			return
		}
		switch path {
		case "appearance.theme":
			settingsModel.values.Theme = theme
			appliedTheme <- theme
		case "appearance.language":
			settingsModel.values.Language = theme
		}
	}
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-appearance")
	app.Press("id:settings-appearance-theme")
	app.WaitFor("id:settings-appearance-theme-1", 2*time.Second)
	app.Press("id:settings-appearance-theme-1")
	label := i18n.T(i18n.SettingsThemeLight)
	field := "id:settings-appearance-theme >> text:" + label
	app.WaitFor(field, 2*time.Second)
	if !app.Exists(field) {
		t.Fatalf("theme select did not show the applied value %q; texts: %v", label, app.Texts())
	}
	if app.Exists("text:" + label + " >> nth=1") {
		t.Fatalf("popup option remained after selection; texts: %v", app.Texts())
	}
	select {
	case <-appliedTheme:
	case <-time.After(2 * time.Second):
		t.Fatalf("theme selection was not applied; texts: %v", app.Texts())
	}
	if got := settingsModel.values.Theme; got != "light" {
		t.Fatalf("stored theme = %q, want light", got)
	}
}

func TestSettingsSelectRollsBackOnApplyFailure(t *testing.T) {
	settingsModel := &fakeSettings{
		values:   presentation.SettingsValues{Theme: "auto", Language: "auto"},
		applyErr: errors.New("write failed"),
	}
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900))
	app.Press("id:settings-tab-appearance")
	app.Press("id:settings-appearance-theme")
	app.WaitFor("id:settings-appearance-theme-1", 2*time.Second)
	app.Press("id:settings-appearance-theme-1")
	app.WaitFor("text:"+i18n.T(i18n.NoticeSettingsFailed)+" >> nth=0", 2*time.Second)
	app.WaitFor("text:write failed", 2*time.Second)
	if toast := app.Find("id:" + settingsApplyNoticeID); toast.Props.Label != i18n.T(i18n.NoticeSettingsFailed)+". write failed" {
		t.Fatalf("failure toast reads %q, want the localized title with the backend reason", toast.Props.Label)
	}
	label := i18n.T(i18n.SettingsThemeAuto)
	field := "id:settings-appearance-theme >> text:" + label
	app.WaitFor(field, 2*time.Second)
	if !app.Exists(field) {
		t.Fatalf("failed apply did not restore %q; texts: %v", label, app.Texts())
	}
}

func TestPanelRefreshesRowsFromUpdates(t *testing.T) {
	history := &fakeHistory{
		items:   []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		updates: make(chan struct{}, 1),
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("text:First clip", 2*time.Second)
	history.mu.Lock()
	history.items = append([]presentation.HistoryItem{{ID: "two", Kind: "text", Title: "Second clip"}}, history.items...)
	history.mu.Unlock()
	history.updates <- struct{}{}
	app.WaitFor("text:Second clip", 2*time.Second)
	if !app.Exists("text:First clip") {
		t.Fatal("refresh dropped the earlier item")
	}
	app.WaitFor("text:"+labelCount(2), 2*time.Second)
}

func TestPanelUpdateAndCollectionSwitchClosePreview(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Preview body",
		},
		updates: make(chan struct{}, 1),
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("text:First clip", 2*time.Second)
	waitPreviewed(t, history, "one")
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)

	history.mu.Lock()
	history.items = append([]presentation.HistoryItem{{ID: "two", Kind: "text", Title: "Second clip"}}, history.items...)
	history.mu.Unlock()
	history.updates <- struct{}{}
	app.WaitFor("text:Second clip", 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Preview body") })

	app.WaitFor("text:First clip", 2*time.Second)
	app.Press("text:First clip")
	waitPreviewed(t, history, "one")
	app.Key("space")
	app.WaitFor("text:Preview body", 2*time.Second)
	app.Press("id:capsule-favorite")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Preview body") })
}

func TestSettingsRefreshesValuesWhenReopened(t *testing.T) {
	env := func(lifecycle core.Lifecycle) core.Environment {
		return core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: lifecycle}
	}
	settingsModel := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "auto"}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{Settings: settingsModel, Version: "2.0.0"})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 900), nsgotest.Environment(env(core.LifecycleInactive)))
	if got := settingsModel.loadCalls.Load(); got != 1 {
		t.Fatalf("initial settings loads = %d, want 1", got)
	}
	settingsModel.values.Theme = "dark"
	app.SetEnvironment(env(core.LifecycleActive))
	app.WaitUntil(2*time.Second, func() bool { return settingsModel.loadCalls.Load() == 2 })
	app.Press("id:settings-tab-appearance")
	app.WaitFor("text:"+i18n.T(i18n.SettingsThemeDark)+" >> nth=0", 2*time.Second)
}

func TestPanelOpenSettingsCallback(t *testing.T) {
	opened := make(chan struct{}, 1)
	model := Model{
		History:      &fakeHistory{},
		OpenSettings: func() { opened <- struct{}{} },
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.Press("id:history-open-settings")
	select {
	case <-opened:
	case <-time.After(time.Second):
		t.Fatal("open settings callback was not called")
	}
}

func TestHistoryDeleteConfirmation(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "two", Kind: "text", Title: "Second clip", CanDelete: true, DeleteConfirm: true}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "Second clip",
			Text:    "Delete me",
		},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("text:Second clip", 2*time.Second)
	app.Press("text:Second clip")
	app.Key("space")
	app.WaitFor("text:Delete me", 2*time.Second)
	app.Key("delete")
	app.WaitFor("id:delete-confirm", 2*time.Second)
	history.mu.Lock()
	deleted := history.deletedID
	history.mu.Unlock()
	if deleted != "" {
		t.Fatalf("delete ran before confirmation: %q", deleted)
	}
	app.Press("id:delete-confirm-action")
	app.WaitFor("text:"+i18n.T(i18n.PanelEmptyDetail), 2*time.Second)
	history.mu.Lock()
	deleted = history.deletedID
	history.mu.Unlock()
	if deleted != "two" {
		t.Fatalf("deleted = %q, want two", deleted)
	}
}

func TestHistoryClearConfirmation(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "keep", Kind: "text", Title: "Keep me", Favorite: true},
			{ID: "drop", Kind: "text", Title: "Drop me"},
		},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("text:Drop me", 2*time.Second)
	app.Press("id:history-clear")
	app.WaitFor("id:clear-confirm", 2*time.Second)
	history.mu.Lock()
	calls := history.clearCalls
	history.mu.Unlock()
	if calls != 0 {
		t.Fatalf("clear ran before confirmation: %d", calls)
	}
	app.Press("id:clear-protected")
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		history.mu.Lock()
		calls = history.clearCalls
		history.mu.Unlock()
		if calls == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	history.mu.Lock()
	calls, all := history.clearCalls, history.clearAll
	history.mu.Unlock()
	if calls != 1 || all {
		t.Fatalf("clear protected = (calls %d, all %v), want (1, false)", calls, all)
	}
	app.WaitFor("text:Keep me", 2*time.Second)
	app.WaitForGone("text:Drop me", 2*time.Second)
	app.Press("id:history-clear")
	app.WaitFor("id:clear-confirm", 2*time.Second)
	app.Press("id:clear-all")
	app.WaitFor("text:"+i18n.T(i18n.PanelEmptyDetail), 2*time.Second)
	history.mu.Lock()
	calls, all = history.clearCalls, history.clearAll
	remaining := len(history.items)
	history.mu.Unlock()
	if calls != 2 || !all || remaining != 0 {
		t.Fatalf("clear all = (calls %d, all %v, remaining %d), want (2, true, 0)", calls, all, remaining)
	}
}

func TestPanelActiveSignalOverridesLifecycleFocus(t *testing.T) {
	lost := 0
	env := func(lifecycle core.Lifecycle) core.Environment {
		return core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: lifecycle}
	}
	var active *core.Signal[bool]
	var pinned *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		active = core.NewSignal(cx, false)
		pinned = core.NewSignal(cx, false)
		return ClipboardPanel(Model{
			History:     &fakeHistory{},
			ReadOnly:    true,
			Pinned:      pinned,
			PanelActive: active,
			OnFocusLost: func() { lost++ },
		})(cx)
	}, nsgotest.Environment(env(core.LifecycleActive)), nsgotest.Size(420, 612))
	active.Set(true)
	app.SetEnvironment(env(core.LifecycleInactive))
	app.Settle()
	if lost != 0 {
		t.Fatalf("non-activating panel lost focus while active signal stayed true: %d", lost)
	}
	active.Set(false)
	app.Settle()
	if lost != 1 {
		t.Fatalf("focus lost after active signal cleared = %d, want 1", lost)
	}
	app.SetEnvironment(env(core.LifecycleActive))
	active.Set(true)
	pinned.Set(true)
	active.Set(false)
	app.Settle()
	if lost != 1 {
		t.Fatalf("pinned non-activating panel still fired focus lost: %d", lost)
	}
	pinned.Set(false)
	active.Set(true)
	active.Set(false)
	app.Settle()
	if lost != 2 {
		t.Fatalf("focus lost after unpin = %d, want 2", lost)
	}
}

func TestPanelFocusLostRespectsPin(t *testing.T) {
	lost := 0
	env := func(lifecycle core.Lifecycle) core.Environment {
		return core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: lifecycle}
	}
	var pinned *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		pinned = core.NewSignal(cx, false)
		return ClipboardPanel(Model{
			History:     &fakeHistory{},
			ReadOnly:    true,
			Pinned:      pinned,
			OnFocusLost: func() { lost++ },
		})(cx)
	}, nsgotest.Environment(env(core.LifecycleActive)), nsgotest.Size(420, 612))
	if lost != 0 {
		t.Fatalf("focus lost ran on mount: %d", lost)
	}
	app.SetEnvironment(env(core.LifecycleInactive))
	if lost != 1 {
		t.Fatalf("focus lost after active = %d, want 1", lost)
	}
	app.SetEnvironment(env(core.LifecycleInactive))
	if lost != 1 {
		t.Fatalf("repeated inactive fired again: %d", lost)
	}
	app.SetEnvironment(env(core.LifecycleActive))
	pinned.Set(true)
	app.SetEnvironment(env(core.LifecycleInactive))
	if lost != 1 {
		t.Fatalf("pinned panel still fired focus lost: %d", lost)
	}
	pinned.Set(false)
	app.SetEnvironment(env(core.LifecycleActive))
	app.SetEnvironment(env(core.LifecycleInactive))
	if lost != 2 {
		t.Fatalf("focus lost after unpin = %d, want 2", lost)
	}
}

func TestReadOnlyPanelHidesWriteActions(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{ReadOnly: true})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	if app.Exists("id:history-clear") {
		t.Fatal("read-only panel exposed clear action")
	}
	if app.Exists("id:history-pin-window") {
		t.Fatal("read-only panel exposed pin window action")
	}
	settings := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(Model{ReadOnly: true})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(480, 700))
	settings.WaitFor("text:"+i18n.T(i18n.ShellReadOnlyNote), 2*time.Second)
}

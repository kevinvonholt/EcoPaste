//go:build windows || linux

package desktopapp

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// fakeWinV stands in for the keyboard hook. Its fields are only used on the
// app thread or while the app is settled.
type fakeWinV struct {
	starts, stops int
	press         func()
	err           error
}

func (f *fakeWinV) start(onPress func()) (func(), error) {
	if f.err != nil {
		return nil, f.err
	}
	f.starts++
	f.press = onPress
	return func() { f.stops++ }, nil
}

func (f *fakeWinV) expect(t *testing.T, starts, stops int) {
	t.Helper()
	if f.starts != starts || f.stops != stops {
		t.Fatalf("takeover starts/stops = %d/%d, want %d/%d", f.starts, f.stops, starts, stops)
	}
}

func startWinVShell(t *testing.T, cfg settings.Settings, takeover *fakeWinV, options ...nsgotest.Option) (*nsgotest.App, *settings.Store, *desktopSettings, *shell, chan string) {
	t.Helper()
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Replace(cfg); err != nil {
		t.Fatal(err)
	}
	actions := make(chan string, 16)
	var desktopShell *shell
	options = append([]nsgotest.Option{
		nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}),
		nsgotest.Size(480, 620),
	}, options...)
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		i18n.Bind(cx)
		desktopShell = newShell(cx, store.Snapshot(), func(page string) { actions <- page }, func() { actions <- "toggle" })
		desktopShell.enableWinV(takeover.start)
	}, options...)
	app.Settle()
	config := &desktopSettings{
		store: store, onShortcuts: desktopShell.applyShortcuts,
		onShortcutRecording: desktopShell.setShortcutsSuspended, winVSupported: true,
	}
	return app, store, config, desktopShell, actions
}

func winVSettings() settings.Settings {
	cfg := settings.Default()
	cfg.Shortcuts.WinV = true
	return cfg
}

func expectAction(t *testing.T, actions chan string, want string) {
	t.Helper()
	select {
	case got := <-actions:
		if got != want {
			t.Fatalf("action = %q, want %q", got, want)
		}
	default:
		if want != "" {
			t.Fatalf("no action, want %q", want)
		}
	}
}

func pressWinV(app *nsgotest.App, takeover *fakeWinV) {
	takeover.press()
	app.Settle()
}

func TestWinVIsOffByDefaultAndFollowsTheSetting(t *testing.T) {
	takeover := &fakeWinV{}
	app, store, config, _, actions := startWinVShell(t, settings.Default(), takeover)
	takeover.expect(t, 0, 0)
	if values := config.Load(); !values.WinVSupported || values.WinV {
		t.Fatalf("loaded Win+V = %v/%v, want supported and off", values.WinVSupported, values.WinV)
	}

	if err := applyDesktopSetting(t, app, config, presentation.WinVPath, true); err != nil {
		t.Fatal(err)
	}
	takeover.expect(t, 1, 0)
	if !store.Snapshot().Shortcuts.WinV || !config.Load().WinV {
		t.Fatal("the option was not stored")
	}
	pressWinV(app, takeover)
	expectAction(t, actions, "toggle")
	expectAction(t, actions, "")
	// The configured shortcuts stay available beside it.
	app.HotKey("alt+c")
	expectAction(t, actions, "toggle")
	app.HotKey("alt+x")
	expectAction(t, actions, desktopui.PageSettings)

	// Saving the same choice must not reinstall the hook.
	if err := applyDesktopSetting(t, app, config, presentation.WinVPath, true); err != nil {
		t.Fatal(err)
	}
	takeover.expect(t, 1, 0)

	if err := applyDesktopSetting(t, app, config, presentation.WinVPath, false); err != nil {
		t.Fatal(err)
	}
	takeover.expect(t, 1, 1)
	pressWinV(app, takeover)
	expectAction(t, actions, "")
	if err := config.Apply(presentation.WinVPath, "true"); err == nil {
		t.Fatal("a non-boolean option was accepted")
	}
}

func TestWinVStartsWithTheStoredOptionAndRebinds(t *testing.T) {
	takeover := &fakeWinV{}
	app, _, config, _, actions := startWinVShell(t, winVSettings(), takeover)
	takeover.expect(t, 1, 0)
	stale := takeover.press

	if err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Control+Alt+K"); err != nil {
		t.Fatal(err)
	}
	takeover.expect(t, 2, 1)
	stale()
	app.Settle()
	expectAction(t, actions, "")
	pressWinV(app, takeover)
	expectAction(t, actions, "toggle")

	// Win+V keeps working with no other shortcut left.
	for _, path := range []string{"shortcuts.openClipboard", "shortcuts.openPreference"} {
		if err := applyDesktopSetting(t, app, config, path, ""); err != nil {
			t.Fatal(err)
		}
	}
	takeover.expect(t, 4, 3)
	pressWinV(app, takeover)
	expectAction(t, actions, "toggle")
}

func TestWinVPausesWhileAShortcutIsRecorded(t *testing.T) {
	takeover := &fakeWinV{}
	app, _, config, _, actions := startWinVShell(t, winVSettings(), takeover)
	suspend := func(suspended bool) {
		app.Post(func() { config.SetShortcutsSuspended(suspended) })
		app.Settle()
	}
	suspend(true)
	takeover.expect(t, 1, 1)
	pressWinV(app, takeover)
	expectAction(t, actions, "")
	suspend(false)
	takeover.expect(t, 2, 1)
	pressWinV(app, takeover)
	expectAction(t, actions, "toggle")

	// Turning the option on while a recorder is open checks it, then waits.
	suspend(true)
	if err := applyDesktopSetting(t, app, config, presentation.WinVPath, false); err != nil {
		t.Fatal(err)
	}
	if err := applyDesktopSetting(t, app, config, presentation.WinVPath, true); err != nil {
		t.Fatal(err)
	}
	takeover.expect(t, 3, 3)
	suspend(false)
	takeover.expect(t, 4, 3)
}

func TestWinVFailureRestoresTheSettingAndShortcuts(t *testing.T) {
	takeover := &fakeWinV{err: errors.New("hook refused")}
	app, store, config, _, actions := startWinVShell(t, settings.Default(), takeover)
	err := applyDesktopSetting(t, app, config, presentation.WinVPath, true)
	if err == nil || err.Error() != i18n.Tf(i18n.ShortcutRegister, "Win+V") {
		t.Fatalf("apply error = %v, want register message", err)
	}
	if store.Snapshot().Shortcuts.WinV {
		t.Fatal("a refused takeover stayed enabled")
	}
	app.HotKey("alt+c")
	expectAction(t, actions, "toggle")
}

func TestWinVFailureDoesNotRejectAnotherShortcut(t *testing.T) {
	takeover := &fakeWinV{err: errors.New("hook refused")}
	app, store, config, _, actions := startWinVShell(t, winVSettings(), takeover)
	if err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Control+Alt+K"); err != nil {
		t.Fatalf("shortcut was rejected by the takeover: %v", err)
	}
	if got := store.Snapshot().Shortcuts; got.OpenClipboard != "Control+Alt+K" || !got.WinV {
		t.Fatalf("stored shortcuts = %+v", got)
	}
	app.HotKey("ctrl+alt+k")
	expectAction(t, actions, "toggle")
}

func TestWinVIgnoresAnUnrelatedTakenShortcut(t *testing.T) {
	takeover := &fakeWinV{}
	app, store, config, _, _ := startWinVShell(t, settings.Default(), takeover, nsgotest.HotKeyTaken("alt+x"))
	if err := applyDesktopSetting(t, app, config, presentation.WinVPath, true); err != nil {
		t.Fatalf("takeover was rejected by another binding: %v", err)
	}
	takeover.expect(t, 1, 0)
	if !store.Snapshot().Shortcuts.WinV {
		t.Fatal("the option was not stored")
	}
}

func TestWinVFollowsPanelAndExclusionRules(t *testing.T) {
	takeover := &fakeWinV{}
	app, _, _, desktopShell, actions := startWinVShell(t, winVSettings(), takeover)
	wakeBlocked, shortcutsBlocked, visible := true, false, false
	desktopShell.wakeBlocked = func() bool { return wakeBlocked }
	desktopShell.shortcutsBlocked = func() bool { return shortcutsBlocked }
	desktopShell.panelVisible = func() bool { return visible }

	pressWinV(app, takeover)
	expectAction(t, actions, "")
	visible = true
	pressWinV(app, takeover)
	expectAction(t, actions, "toggle")

	shortcutsBlocked = true
	pressWinV(app, takeover)
	expectAction(t, actions, "")
	shortcutsBlocked = false
	pressWinV(app, takeover)
	expectAction(t, actions, "toggle")
	takeover.expect(t, 1, 0)
}

func TestWinVStopsWithTheApp(t *testing.T) {
	takeover := &fakeWinV{}
	t.Run("app", func(t *testing.T) {
		startWinVShell(t, winVSettings(), takeover)
		takeover.expect(t, 1, 0)
	})
	takeover.expect(t, 1, 1)
}

func TestExcludedAppBlocksEveryGlobalShortcut(t *testing.T) {
	takeover := &fakeWinV{}
	app, _, _, desktopShell, actions := startWinVShell(t, winVSettings(), takeover)
	excluded, visible := true, false
	desktopShell.shortcutsBlocked = func() bool { return excluded }
	desktopShell.panelVisible = func() bool { return visible }

	for _, visible = range []bool{false, true} {
		app.HotKey("alt+c")
		app.HotKey("alt+x")
		pressWinV(app, takeover)
		expectAction(t, actions, "")
	}
	// The tray stays available as the way in.
	app.ClickTray("index:0", core.MouseButtonLeft)
	expectAction(t, actions, "toggle")
	app.ClickTray("index:0", core.MouseButtonRight)
	app.ChoosePopup(i18n.T(i18n.TraySettings))
	expectAction(t, actions, desktopui.PageSettings)

	// Bringing another app to the front needs no new registration.
	excluded = false
	app.HotKey("alt+c")
	expectAction(t, actions, "toggle")
	app.HotKey("alt+x")
	expectAction(t, actions, desktopui.PageSettings)
	pressWinV(app, takeover)
	expectAction(t, actions, "toggle")
	takeover.expect(t, 1, 0)

	// A shortcut bound later is checked as well.
	excluded = true
	done := make(chan error, 1)
	go func() {
		done <- desktopShell.applyShortcuts(settings.Shortcuts{OpenClipboard: "Control+Alt+K"}, "openClipboard")
	}()
	app.WaitUntil(2*time.Second, func() bool { return len(done) == 1 })
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	app.HotKey("ctrl+alt+k")
	expectAction(t, actions, "")
}

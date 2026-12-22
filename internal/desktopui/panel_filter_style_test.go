package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func firstTint(view *nsgotest.View) core.Color {
	if view == nil {
		return 0
	}
	if view.Kind == nsgotest.KindCanvas && view.Drawing != nil {
		for _, op := range view.Drawing.Ops {
			if op.Color != 0 {
				return core.Color(op.Color)
			}
		}
	}
	if view.Style.TintColor != 0 {
		return view.Style.TintColor
	}
	for _, child := range view.Children {
		if tint := firstTint(child); tint != 0 {
			return tint
		}
	}
	return 0
}

func TestPanelFilterIconUsesSecondaryIdleAndAccentActiveInBothThemes(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "text", Kind: "text", Title: "Text clip"},
		{ID: "image", Kind: "image", Title: "Image clip"},
	}}
	app := startPanel(t, Model{History: history})
	theme := core.DefaultTheme()
	lightIdle := panelSecondaryInk(ui.Palette{Text: theme.Light.Text}, false)
	darkIdle := panelSecondaryInk(ui.Palette{Text: theme.Dark.Text}, true)

	tint := firstTint(app.Find("id:history-filter"))
	if tint != lightIdle {
		t.Fatalf("light idle filter tint = %v, want secondary ink %v", tint, lightIdle)
	}

	app.SetEnvironment(core.Environment{
		OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive, Dark: true,
	})
	app.WaitUntil(2*time.Second, func() bool {
		return firstTint(app.Find("id:history-filter")) == darkIdle
	})
	if got := firstTint(app.Find("id:history-filter")); got != darkIdle {
		t.Fatalf("dark idle filter tint = %v, want secondary ink %v", got, darkIdle)
	}

	app.Press("id:history-filter")
	app.WaitFor("id:filter-image", 2*time.Second)
	app.Press("id:filter-image")
	app.WaitUntil(2*time.Second, func() bool {
		return firstTint(app.Find("id:history-filter")) == theme.Dark.Accent
	})
	if got := firstTint(app.Find("id:history-filter")); got != theme.Dark.Accent {
		t.Fatalf("dark active filter tint = %v, want accent %v", got, theme.Dark.Accent)
	}

	app.SetEnvironment(core.Environment{
		OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive,
	})
	app.WaitUntil(2*time.Second, func() bool {
		return firstTint(app.Find("id:history-filter")) == theme.Light.Accent
	})
	if got := firstTint(app.Find("id:history-filter")); got != theme.Light.Accent {
		t.Fatalf("light active filter tint = %v, want accent %v", got, theme.Light.Accent)
	}
}

func TestToolbarLinksSharesFilterAndRetainsSearchAndCollection(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		{ID: "link", Kind: "text", SubKind: "url", Title: "Project link", Favorite: true},
		{ID: "text", Kind: "text", Title: "Project note", Favorite: true},
		{ID: "other", Kind: "text", SubKind: "url", Title: "Other link", Favorite: true},
		{ID: "free", Kind: "text", SubKind: "url", Title: "Project outside"},
	}}
	app := startPanel(t, Model{History: history})
	app.WaitFor("text:Project outside", 2*time.Second)
	app.Press("id:capsule-favorite")
	app.Type("id:history-search", "Project")
	app.WaitUntil(2*time.Second, func() bool {
		return !app.Exists("text:Other link") && !app.Exists("text:Project outside")
	})
	check := func(active bool) {
		t.Helper()
		app.WaitUntil(2*time.Second, func() bool {
			return app.Exists("id:history-row-link") && app.Exists("id:history-row-text") != active
		})
		history.mu.Lock()
		query := history.queries[len(history.queries)-1]
		history.mu.Unlock()
		want := ""
		if active {
			want = "url"
		}
		if query.Filter != want || query.Offset != 0 || query.Keyword != "Project" || !query.FavoriteOnly {
			t.Fatalf("unexpected link filter query %+v", query)
		}
		if !app.Exists("id:history-row-link") || app.Exists("id:history-row-text") == active ||
			app.Exists("id:history-row-free") || app.Exists("id:history-row-other") {
			t.Fatal("link filter did not preserve the search and collection")
		}
		if (firstTint(app.Find("id:history-links")) == core.DefaultTheme().Light.Accent) != active {
			t.Fatal("link toggle does not reflect the selected filter")
		}
	}
	app.Press("id:history-links")
	check(true)
	app.Press("id:history-links")
	check(false)
	app.Press("id:history-filter")
	app.WaitFor("id:filter-url", 2*time.Second)
	app.Press("id:filter-url")
	check(true)
	app.Press("id:history-links")
	check(false)
}

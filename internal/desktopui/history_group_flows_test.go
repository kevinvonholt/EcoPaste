package desktopui

import (
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPanelShowsHistoryAndPreviewShortcuts(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{{ID: "one", Kind: "text", Title: "First clip"}},
		preview: presentation.HistoryPreview{
			Enabled: true,
			Kind:    "text",
			Title:   "First clip",
			Text:    "Hello from preview",
		},
	}
	settings := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US", Sort: "updatedAtDesc"}}
	model := Model{History: history, Settings: settings, Version: "2.0.0"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("text:First clip", 2*time.Second)
	if !app.Exists("text:First clip") {
		t.Fatal("history item was not rendered")
	}
	app.Press("text:First clip")
	if app.Exists("text:Hello from preview") {
		t.Fatal("single click opened the preview")
	}
	openPreview := func() {
		app.Key("escape")
		app.Press("text:First clip")
		app.Key("space")
		app.WaitFor("text:Hello from preview", 2*time.Second)
	}
	openPreview()
	history.mu.Lock()
	previewed := history.previewedID
	history.mu.Unlock()
	if previewed != "one" {
		t.Fatalf("preview requested for %q, want one", previewed)
	}
	app.Key("mod+c")
	deadline := time.Now().Add(time.Second)
	var copied string
	var plain bool
	for time.Now().Before(deadline) {
		history.mu.Lock()
		copied, plain = history.copiedID, history.copyPlain
		history.mu.Unlock()
		if copied != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if copied != "one" || plain {
		t.Fatalf("copy = (%q, %v), want (one, false)", copied, plain)
	}
	app.WaitFor("text:"+i18n.T(i18n.NoticeCopied)+" >> nth=0", 2*time.Second)
	openPreview()
	app.Key("mod+alt+c")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.copyPlain
	})
	app.WaitFor("text:"+i18n.T(i18n.NoticeCopied)+" >> nth=0", 2*time.Second)
	openPreview()
	app.Key("mod+d")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.favoriteTog == 1
	})
	openPreview()
	app.Key("mod+t")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.pinnedTog == 1
	})
	openPreview()
	app.Key("enter")
	deadline = time.Now().Add(time.Second)
	var pasted string
	for time.Now().Before(deadline) {
		history.mu.Lock()
		pasted = history.pastedID
		history.mu.Unlock()
		if pasted != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if pasted != "one" {
		t.Fatalf("pasted = %q, want one", pasted)
	}
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Hello from preview") })
	if app.Exists("text:Hello from preview") {
		t.Fatal("pasting did not close the preview")
	}
}

func TestPanelCategoriesAndFilterMenu(t *testing.T) {
	history := &fakeHistory{
		items: []presentation.HistoryItem{
			{ID: "text", Kind: "text", Title: "Text clip", Favorite: true},
			{ID: "image", Kind: "image", Title: "Image clip"},
		},
	}
	model := Model{History: history}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(model)(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("text:Text clip", 2*time.Second)
	app.Press("id:capsule-favorite")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Image clip") })
	if app.Exists("text:Image clip") {
		t.Fatal("favorite capsule kept a non-favorite item")
	}
	history.mu.Lock()
	lastQuery := history.queries[len(history.queries)-1]
	history.mu.Unlock()
	if !lastQuery.FavoriteOnly {
		t.Fatalf("favorite capsule query = %+v, want FavoriteOnly", lastQuery)
	}
	app.Press("id:capsule-all")
	app.WaitFor("text:Image clip", 2*time.Second)
	app.Press("id:history-filter")
	app.WaitFor("id:filter-image", 2*time.Second)
	app.Press("id:filter-image")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Text clip") })
	if app.Exists("text:Text clip") {
		t.Fatal("image filter kept a text item")
	}
	if !app.Exists("text:Image clip") {
		t.Fatal("image filter dropped the image item")
	}
}

func TestPanelGroupCapsulesFilterAndMove(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{
			{ID: "g-work", Name: "Work"},
			{ID: "g-personal", Name: "Home"},
		},
		items: []presentation.HistoryItem{
			{ID: "work-text", Kind: "text", Title: "Work text", GroupID: "g-work"},
			{ID: "work-image", Kind: "image", Title: "Work image", GroupID: "g-work"},
			{ID: "free-item", Kind: "text", Title: "Free clip"},
		},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("id:capsule-group-g-work", 2*time.Second)
	app.WaitFor("text:Free clip", 2*time.Second)
	app.WaitFor("id:capsule-group-g-work", 2*time.Second)
	app.WaitFor("id:capsule-group-g-personal", 2*time.Second)

	app.Press("id:capsule-group-g-work")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Free clip") })
	if app.Exists("text:Free clip") {
		t.Fatal("group capsule kept an item outside the group")
	}
	history.mu.Lock()
	lastQuery := history.queries[len(history.queries)-1]
	history.mu.Unlock()
	if lastQuery.GroupID != "g-work" {
		t.Fatalf("group capsule query = %+v, want GroupID g-work", lastQuery)
	}

	app.Press("id:history-filter")
	app.WaitFor("id:filter-image", 2*time.Second)
	if app.Exists("id:filter-favorite") {
		t.Fatal("filter menu repeated the favorites capsule")
	}
	app.Press("id:filter-image")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("text:Work text") })
	if !app.Exists("text:Work image") {
		t.Fatal("group and filter combination lost the matching image")
	}
	history.mu.Lock()
	lastQuery = history.queries[len(history.queries)-1]
	history.mu.Unlock()
	if lastQuery.GroupID != "g-work" || lastQuery.Filter != "image" {
		t.Fatalf("combined query = %+v, want group g-work and image filter", lastQuery)
	}

	app.Press("id:capsule-all")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		last := history.queries[len(history.queries)-1]
		return last.GroupID == "" && last.Filter == "image"
	})
	app.Press("id:history-filter")
	app.WaitFor("id:filter-all", 2*time.Second)
	app.Press("id:filter-all")
	app.WaitFor("text:Free clip", 2*time.Second)
	app.RightClick("id:history-row-free-item")
	app.WaitFor("id:row-menu-move-group", 2*time.Second)
	app.Press("id:row-menu-move-group")
	app.WaitFor("id:row-move-group-g-work", 2*time.Second)
	app.Press("id:row-move-group-g-work")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.movedItemID == "free-item" && history.movedGroupID == "g-work"
	})
}

func TestPanelMoveToGroupKeepsActiveGroup(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{
			{ID: "g-work", Name: "Work"},
			{ID: "g-home", Name: "Home"},
		},
		items: []presentation.HistoryItem{
			{ID: "work-item", Kind: "text", Title: "Work clip", GroupID: "g-work"},
		},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("id:capsule-group-g-work", 2*time.Second)
	app.Press("id:capsule-group-g-work")
	app.WaitFor("text:Work clip", 2*time.Second)
	history.mu.Lock()
	before := len(history.queries)
	history.mu.Unlock()
	app.RightClick("id:history-row-work-item")
	app.WaitFor("id:row-menu-move-group", 2*time.Second)
	app.Press("id:row-menu-move-group")
	app.WaitFor("id:row-move-group-g-home", 2*time.Second)
	app.Press("id:row-move-group-g-home")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.movedItemID == "work-item" && history.movedGroupID == "g-home" &&
			len(history.queries) > before && history.queries[len(history.queries)-1].GroupID == "g-work"
	})
	history.mu.Lock()
	defer history.mu.Unlock()
	for _, query := range history.queries[before:] {
		if query.GroupID != "g-work" {
			t.Fatalf("moving a row changed the active group query: %+v", query)
		}
	}
}

func TestPanelGroupCapsulesOverflowMenu(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{
			{ID: "g-work", Name: "Work"},
			{ID: "g-personal", Name: "Personal"},
			{ID: "g-projects", Name: "Projects"},
			{ID: "g-learning", Name: "Learning"},
		},
		items: []presentation.HistoryItem{
			{ID: "work-item", Kind: "text", Title: "Work clip", GroupID: "g-work"},
			{ID: "learning-item", Kind: "text", Title: "Learning clip", GroupID: "g-learning"},
		},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("id:capsule-group-g-work", 2*time.Second)
	app.WaitFor("id:group-overflow", 2*time.Second)
	if app.Exists("id:capsule-group-g-learning") {
		t.Fatal("an overflowing group stayed in the capsule rail")
	}

	app.Press("id:group-overflow")
	app.WaitFor("id:group-overflow-g-learning", 2*time.Second)
	app.Press("id:group-overflow-g-learning")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return len(history.queries) > 0 && history.queries[len(history.queries)-1].GroupID == "g-learning"
	})
	app.WaitFor("id:capsule-group-g-learning", 2*time.Second)
	app.WaitFor("text:Learning clip", 2*time.Second)
}

func TestPanelGroupCreateRenameAndDelete(t *testing.T) {
	history := &fakeHistory{
		groups: []presentation.GroupOption{{ID: "g-work", Name: "Work"}},
		items:  []presentation.HistoryItem{{ID: "item", Kind: "text", Title: "Work clip", GroupID: "g-work"}},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return ClipboardPanel(Model{History: history})(cx)
	}, nsgotest.Idiom(core.IdiomDesktop), nsgotest.Size(420, 612))
	app.WaitFor("id:capsule-group-g-work", 2*time.Second)

	app.Press("id:group-add")
	app.WaitFor("id:group-name-input", 2*time.Second)
	app.Type("id:group-name-input", "Ops\n")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.createdGroup.Name == "Ops"
	})
	app.WaitFor("id:capsule-group-group-ops", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.NoticeGroupCreated), 2*time.Second)
	app.RightClick("id:history-row-item")
	app.WaitFor("id:row-menu-move-group", 2*time.Second)
	app.Press("id:row-menu-move-group")
	app.WaitFor("id:row-move-group-group-ops", 2*time.Second)
	app.Press("id:row-move-group-group-ops")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.movedGroupID == "group-ops"
	})
	app.WaitFor("id:history-row-item", 2*time.Second)

	app.Press("id:capsule-group-g-work")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return len(history.queries) > 0 && history.queries[len(history.queries)-1].GroupID == "g-work"
	})
	app.RightClick("id:capsule-group-g-work")
	app.WaitFor("id:group-rename-g-work", 2*time.Second)
	app.Press("id:group-rename-g-work")
	app.WaitFor("id:group-name-input", 2*time.Second)
	app.Clear("id:group-name-input")
	app.Type("id:group-name-input", "Office\n")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.renamedID == "g-work" && history.renamedName == "Office"
	})
	app.WaitFor("text:Office", 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.NoticeGroupRenamed), 2*time.Second)

	app.RightClick("id:capsule-group-g-work")
	app.WaitFor("id:group-delete-g-work", 2*time.Second)
	app.Press("id:group-delete-g-work")
	app.WaitFor("id:group-delete-confirm", 2*time.Second)
	app.Press("id:group-delete-confirm-action")
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return history.deletedGroup == "g-work"
	})
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:capsule-group-g-work") })
	app.WaitFor("text:"+i18n.T(i18n.NoticeGroupDeleted), 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return len(history.queries) > 0 && history.queries[len(history.queries)-1].GroupID == ""
	})
}

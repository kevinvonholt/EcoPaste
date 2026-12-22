//go:build windows

package desktopapp

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestWindowsLinkFilterCountsMatchesBeforePaging(t *testing.T) {
	history := newBehaviorHistory(t)
	db, err := database.Open(filepath.Join(t.TempDir(), "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	history.db = db
	ctx := t.Context()
	group, err := db.CreateGroup(ctx, "Work")
	if err != nil {
		t.Fatal(err)
	}
	link := database.SubURL
	for _, item := range []database.Item{
		{Content: "https://example.org/docs/1", SubKind: &link, IsFavorite: true, GroupID: &group.ID},
		{Content: "https://example.org/docs/2", SubKind: &link, IsFavorite: true, GroupID: &group.ID},
		{Content: "https://example.org/docs/3", SubKind: &link, GroupID: &group.ID},
		{Content: "https://example.org/docs/4", SubKind: &link, IsFavorite: true},
		{Content: "https://example.org/news", SubKind: &link, IsFavorite: true, GroupID: &group.ID},
		{Content: "Read the docs", IsFavorite: true, GroupID: &group.ID},
	} {
		item.Kind = database.KindText
		item.SearchText = &item.Content
		if _, _, err := db.Upsert(ctx, &item); err != nil {
			t.Fatal(err)
		}
	}
	query := presentation.HistoryQuery{
		Filter: "url", Keyword: "docs", GroupID: group.ID, FavoriteOnly: true, Limit: 1,
	}
	seen := map[string]bool{}
	for offset := range 2 {
		query.Offset = offset
		page, err := history.List(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 2 || page.HasMore != (offset == 0) || len(page.Items) != 1 {
			t.Fatalf("unexpected link page at offset %d: %+v", offset, page)
		}
		got := page.Items[0]
		if seen[got.ID] || got.SubKind != "url" || got.GroupID != group.ID || !got.Favorite {
			t.Fatalf("unexpected link at offset %d: %+v", offset, got)
		}
		seen[got.ID] = true
	}
}

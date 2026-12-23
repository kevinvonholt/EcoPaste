//go:build windows

package desktopapp

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// newMarkdownExport returns a history whose saves run through NSGo's real save
// request, with dest standing in for the path picked in the native dialog.
func newMarkdownExport(t *testing.T, dest *string) (*nsgotest.App, *windowsHistory, *database.DB, *fakeClipboardSource) {
	t.Helper()
	runtime, source, store, db := newTestWindowsClipboardRuntime(t, time.Hour)
	history := &windowsHistory{db: db, store: store, runtime: runtime}
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		i18n.Bind(cx)
		history.saveFile = func(ctx context.Context, options core.SaveOptions) (bool, error) {
			return saveFileWithContext(ctx, cx, options)
		}
		history.markdown.showFailure = func(ctx context.Context, title, message string) {
			showFailureAlert(ctx, cx, title, message)
		}
	}, nsgotest.PendingAlerts())
	app.SaveFile = func(nsgotest.FileSave) string { return *dest }
	history.markdown.read = func() (clipboard.Payload, error) {
		payload, _, err := source.Read()
		return payload, err
	}
	return app, history, db, source
}

func runExport(t *testing.T, app *nsgotest.App, export func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- export() }()
	var result error
	app.WaitUntil(5*time.Second, func() bool {
		select {
		case result = <-done:
			return true
		default:
			return false
		}
	})
	return result
}

func addMarkdownItem(t *testing.T, db *database.DB, item *database.Item) string {
	t.Helper()
	id, _, err := db.Upsert(context.Background(), item)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSaveMarkdownWritesFullRecord(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "my notes, week 1.md")
	app, history, db, _ := newMarkdownExport(t, &dest)
	ctx := context.Background()
	created := time.Date(2025, 3, 4, 5, 6, 7, 0, time.Local)
	long := "# Title\n\n```go\nfunc main() {}\n```\n\n" + strings.Repeat("*line* with trailing spaces  \n", 5000)
	id := addMarkdownItem(t, db, &database.Item{Kind: database.KindText, Content: long, CreatedAt: created, UpdatedAt: created})
	before, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if err := runExport(t, app, func() error { return history.SaveMarkdown(ctx, id) }); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != long {
		t.Fatalf("saved %d bytes, %v; want the %d bytes of the record", len(got), err, len(long))
	}
	if len(app.Saves) != 1 || app.Saves[0].Name != "EcoPaste-20250304-050607.md" || app.Saves[0].MIME != "text/markdown" {
		t.Fatalf("save requests = %+v", app.Saves)
	}
	after, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !after.UpdatedAt.Equal(before.UpdatedAt) || after.Content != before.Content {
		t.Fatal("exporting changed the record")
	}

	html := database.SubHTML
	plain := "Read the docs\none"
	id = addMarkdownItem(t, db, &database.Item{
		Kind: database.KindText, SubKind: &html, SearchText: &plain,
		Content: `<p>Read <a href="https://example.com/docs">the docs</a></p><ul><li>one</li></ul>`,
	})
	if err := runExport(t, app, func() error { return history.SaveMarkdown(ctx, id) }); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); string(got) != "Read [the docs](<https://example.com/docs>)\n\n- one\n" {
		t.Fatalf("replaced file = %q", got)
	}
}

func TestSaveMarkdownRejectsItemsWithoutText(t *testing.T) {
	var dest string
	app, history, db, _ := newMarkdownExport(t, &dest)
	ctx := context.Background()
	image := addMarkdownItem(t, db, &database.Item{Kind: database.KindImage, Content: "a.png"})
	rtf := database.SubRTF
	bare := addMarkdownItem(t, db, &database.Item{Kind: database.KindText, SubKind: &rtf, Content: `{\rtf1 }`})
	for _, id := range []string{image, bare} {
		err := runExport(t, app, func() error { return history.SaveMarkdown(ctx, id) })
		if err == nil || err.Error() != i18n.T(i18n.ErrorMarkdownNoText) {
			t.Fatalf("export of %s = %v", id, err)
		}
	}
	if err := runExport(t, app, func() error { return history.SaveMarkdown(ctx, "missing") }); err == nil {
		t.Fatal("a deleted item was exported")
	}
	if len(app.Saves) != 0 {
		t.Fatal("a save dialog opened without anything to save")
	}
}

func TestSaveMarkdownCancellationIsSilent(t *testing.T) {
	var dest string
	app, history, db, _ := newMarkdownExport(t, &dest)
	id := addMarkdownItem(t, db, &database.Item{Kind: database.KindText, Content: "text"})
	if err := runExport(t, app, func() error { return history.SaveMarkdown(context.Background(), id) }); err != nil {
		t.Fatalf("cancelling returned %v", err)
	}

	// Windows answers a cancel after a refusal with that same refusal.
	other := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(other, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	var refusal error
	history.saveFile = func(_ context.Context, options core.SaveOptions) (bool, error) {
		refusal = options.Accept(other)
		return false, refusal
	}
	if err := history.SaveMarkdown(context.Background(), id); err != nil {
		t.Fatalf("cancelling after a refusal returned %v", err)
	}
	if refusal == nil || refusal.Error() != i18n.T(i18n.ErrorMarkdownExtension) {
		t.Fatalf("refusal = %v", refusal)
	}

	// A refused name that is then corrected can still fail to save.
	history.saveFile = func(_ context.Context, options core.SaveOptions) (bool, error) {
		_ = options.Accept(other)
		if err := options.Accept(filepath.Join(filepath.Dir(other), "NOTES.MD")); err != nil {
			t.Errorf("upper-case extension refused: %v", err)
		}
		return false, errors.New("disk full")
	}
	if err := history.SaveMarkdown(context.Background(), id); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("failure after a corrected name = %v", err)
	}
	if got, _ := os.ReadFile(other); string(got) != "keep" {
		t.Fatalf("refused file = %q", got)
	}
}

func TestSaveMarkdownFailureKeepsExistingFile(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "existing notes.md")
	if err := os.WriteFile(dest, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	app, history, db, _ := newMarkdownExport(t, &dest)
	visible := true
	history.markdown.panelVisible = func() bool { return visible }
	id := addMarkdownItem(t, db, &database.Item{Kind: database.KindText, Content: "replacement"})
	// Go opens files without FILE_SHARE_DELETE, so the rename onto it fails.
	lock, err := os.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()

	if err := runExport(t, app, func() error { return history.SaveMarkdown(context.Background(), id) }); err == nil {
		t.Fatal("overwriting a locked file succeeded")
	}
	if len(app.Alerts()) != 0 {
		t.Fatal("a visible panel also raised an alert")
	}

	visible = false
	done := make(chan error, 1)
	go func() { done <- history.SaveMarkdown(context.Background(), id) }()
	app.WaitUntil(5*time.Second, func() bool { return len(app.Alerts()) == 1 })
	if got := app.Alerts()[0].Title; got != i18n.T(i18n.NoticeMarkdownSaveFailed) {
		t.Fatalf("alert title = %q", got)
	}
	app.Answer(0)
	if err := <-done; err != nil {
		t.Fatalf("failure was reported twice: %v", err)
	}

	if got, _ := os.ReadFile(dest); string(got) != "original" {
		t.Fatalf("existing file = %q", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("folder after failed saves = %v, %v", entries, err)
	}
}

func TestSaveMarkdownAllowsOneExportAtATime(t *testing.T) {
	var dest string
	_, history, db, source := newMarkdownExport(t, &dest)
	source.set(clipboard.Payload{Text: "clip"}, clipboard.SourceApp{})
	id := addMarkdownItem(t, db, &database.Item{Kind: database.KindText, Content: "text"})
	opened, closeDialog := make(chan struct{}, 4), make(chan struct{})
	history.saveFile = func(context.Context, core.SaveOptions) (bool, error) {
		opened <- struct{}{}
		<-closeDialog
		return false, nil
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		history.SaveClipboardMarkdown(context.Background())
	}()
	<-opened
	history.SaveClipboardMarkdown(context.Background())
	if err := history.SaveMarkdown(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	close(closeDialog)
	<-done
	if len(opened) != 0 {
		t.Fatal("a second save dialog opened")
	}
	if err := history.SaveMarkdown(context.Background(), id); err != nil || len(opened) != 1 {
		t.Fatalf("export after the first one closed: %v, %d dialogs", err, len(opened))
	}
}

func TestSaveClipboardMarkdownOnlyReads(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "clip board.md")
	app, history, db, source := newMarkdownExport(t, &dest)
	ctx := context.Background()
	writer, ok := history.runtime.service.Writer.(*fakeClipboardWriter)
	if !ok {
		t.Fatalf("writer = %T", history.runtime.service.Writer)
	}
	// The clipboard holds EcoPaste's own write, which the watcher must still
	// recognize after the export.
	if err := history.runtime.service.Guard.Write(func() (int, bool, error) {
		source.set(clipboard.Payload{Text: "bold", HTML: "<p><b>bold</b></p>"}, clipboard.SourceApp{})
		return source.ChangeCount(), true, nil
	}); err != nil {
		t.Fatal(err)
	}
	count := source.ChangeCount()

	if err := runExport(t, app, func() error { history.SaveClipboardMarkdown(ctx); return nil }); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != "**bold**\n" {
		t.Fatalf("saved %q, %v", got, err)
	}
	if captured, err := history.runtime.watcher.Poll(ctx); err != nil || captured {
		t.Fatalf("Poll() after the export = %v, %v", captured, err)
	}
	page, err := db.Page(ctx, database.Query{Limit: 10})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("history after the export = %+v, %v", page.Items, err)
	}
	if len(writer.writes) != 0 || source.ChangeCount() != count {
		t.Fatal("exporting wrote to the clipboard")
	}
}

func TestSaveClipboardMarkdownReportsFailures(t *testing.T) {
	var dest string
	app, history, _, _ := newMarkdownExport(t, &dest)
	readText := history.markdown.read
	for _, test := range []struct {
		name string
		read func() (clipboard.Payload, error)
		want string
	}{
		{"no text", readText, i18n.T(i18n.ErrorMarkdownNoText)},
		{"unreadable", func() (clipboard.Payload, error) {
			return clipboard.Payload{}, errors.New("clipboard is locked")
		}, "clipboard is locked"},
	} {
		history.markdown.read = test.read
		done := make(chan struct{})
		go func() {
			defer close(done)
			history.SaveClipboardMarkdown(context.Background())
		}()
		app.WaitUntil(5*time.Second, func() bool { return len(app.Alerts()) == 1 })
		if got := app.Alerts()[0].Message; !strings.Contains(got, test.want) {
			t.Fatalf("%s: alert = %q, want %q", test.name, got, test.want)
		}
		app.Answer(0)
		<-done
	}
	if len(app.Saves) != 0 {
		t.Fatal("a save dialog opened without anything to save")
	}

	// Quitting releases an export that waits for its alert.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		history.SaveClipboardMarkdown(ctx)
	}()
	app.WaitUntil(5*time.Second, func() bool { return len(app.Alerts()) == 1 })
	cancel()
	<-done
}

func TestMarkdownExportRefusesExcludedCopy(t *testing.T) {
	stubPasteboard(t, func() (windows.Reading, error) { return leakyReading(), nil })
	logs := captureLogs(t)
	if payload, err := readClipboardText(); err != nil || payload.Text != "" || payload.HTML != "" {
		t.Fatalf("readClipboardText() = %+v, %v", payload, err)
	}
	var dest string
	app, history, _, _ := newMarkdownExport(t, &dest)
	history.markdown.read = readClipboardText
	done := make(chan struct{})
	go func() {
		defer close(done)
		history.SaveClipboardMarkdown(context.Background())
	}()
	app.WaitUntil(5*time.Second, func() bool { return len(app.Alerts()) == 1 })
	if got := app.Alerts()[0].Message; got != i18n.T(i18n.ErrorMarkdownNoText) {
		t.Errorf("alert = %q", got)
	}
	app.Answer(0)
	<-done
	if len(app.Saves) != 0 {
		t.Error("a save dialog opened for an excluded copy")
	}
	if bytes.Contains(logs.Bytes(), []byte(protectedCanary)) {
		t.Errorf("logged %q", logs.String())
	}
}

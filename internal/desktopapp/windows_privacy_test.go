//go:build windows

package desktopapp

import (
	"bytes"
	"context"
	"io/fs"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

const protectedCanary = "synthetic protected canary"

// leakyReading breaks the native contract on purpose: it is excluded and still
// carries content, so these tests fail if a caller looks past the flag.
func leakyReading() windows.Reading {
	return windows.Reading{
		Text: protectedCanary, HTML: "<b>" + protectedCanary + "</b>", RTF: protectedCanary,
		PNG: []byte(protectedCanary), Files: []string{`C:\` + protectedCanary}, Excluded: true,
	}
}

func stubPasteboard(t *testing.T, read func() (windows.Reading, error)) {
	t.Helper()
	original := readPasteboard
	readPasteboard = read
	t.Cleanup(func() { readPasteboard = original })
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	original := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(original) })
	return &logs
}

// protectedSource sends excluded copies through the real adapter and ordinary
// ones through the fake, because the adapter looks up the live foreground app.
type protectedSource struct {
	*fakeClipboardSource
	adapter   windowsClipboardSource
	protected bool
	reads     int
}

func (s *protectedSource) Read() (clipboard.Payload, clipboard.SourceApp, error) {
	s.reads++
	if s.protected {
		return s.adapter.Read()
	}
	return s.fakeClipboardSource.Read()
}

func TestExcludedCopyLeavesNoTrace(t *testing.T) {
	stubPasteboard(t, func() (windows.Reading, error) { return leakyReading(), nil })
	logs := captureLogs(t)
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	resources := filepath.Join(dir, "resources")
	icons := newWindowsAppIconCache(storage.NewAppIconStore(resources))
	icons.load = func(string) []byte { t.Error("looked up the source app's icon"); return nil }
	source := &protectedSource{fakeClipboardSource: &fakeClipboardSource{}, adapter: windowsClipboardSource{icons: icons}}
	source.count.Store(1)
	runtime := newWindowsClipboardRuntime(
		db, storage.NewImageStore(resources), store, sourceapp.NewPolicy(), source,
		&fakeClipboardWriter{source: source.fakeClipboardSource}, time.Hour, time.Hour, nil, nil, nil,
	)
	t.Cleanup(runtime.stop)
	ctx := context.Background()
	poll := func() {
		t.Helper()
		if _, err := runtime.watcher.Poll(ctx); err != nil {
			t.Fatal(err)
		}
	}
	rows := func(want int) {
		t.Helper()
		page, err := db.Page(ctx, database.Query{Limit: 10})
		if err != nil || len(page.Items) != want {
			t.Fatalf("history = %+v, %v; want %d rows", page.Items, err, want)
		}
	}
	copyProtected := func() { source.protected = true; source.count.Add(1) }

	copyProtected()
	poll()
	rows(0)
	select {
	case <-runtime.changed:
		t.Error("excluded copy refreshed the panel")
	default:
	}
	reads := source.reads
	poll()
	if source.reads != reads {
		t.Error("excluded copy was read again without a change")
	}

	// Pasting a delay-rendered copy moves the counter with the same content.
	source.count.Add(1)
	poll()
	rows(0)

	runtime.watcher.SetPaused(true)
	copyProtected()
	poll()
	runtime.watcher.SetPaused(false)
	poll()
	rows(0)

	source.protected = false
	source.set(clipboard.Payload{Text: "ordinary"}, clipboard.SourceApp{})
	poll()
	rows(1)
	copyProtected()
	poll()
	rows(1)

	if logs.Len() != 0 {
		t.Errorf("logged %q", logs.String())
	}
	_ = filepath.WalkDir(resources, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			t.Errorf("excluded copy left %s", path)
		}
		return nil
	})
}

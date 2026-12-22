//go:build windows

package desktopapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/windows"
	"github.com/nsgo-dev/nsgo/core"
)

// markdownExport holds the platform services behind "Save as Markdown".
type markdownExport struct {
	// busy allows one export at a time: repeated shortcuts would otherwise
	// queue a save dialog each.
	busy         atomic.Bool
	read         func() (clipboard.Payload, error)
	panelVisible func() bool
	showFailure  func(ctx context.Context, title, message string)
}

// SaveMarkdown writes the full text of an item to a user-chosen Markdown file.
func (h *windowsHistory) SaveMarkdown(ctx context.Context, id string) error {
	if !h.markdown.busy.CompareAndSwap(false, true) {
		return nil
	}
	defer h.markdown.busy.Store(false)
	entry, err := h.findEntry(ctx, id)
	if err != nil {
		return err
	}
	err = h.writeMarkdown(ctx, clipboard.ItemMarkdown(entry), entry.CreatedAt)
	if err == nil || h.markdown.panelVisible == nil || h.markdown.panelVisible() {
		return err
	}
	// The save dialog took the focus and hid the panel, so a notice there
	// would go unseen.
	h.reportMarkdownFailure(ctx, err)
	return nil
}

// SaveClipboardMarkdown writes the text on the system clipboard to a
// user-chosen Markdown file. It neither records nor rewrites the clipboard,
// and reports failures itself because no EcoPaste window has to be open.
func (h *windowsHistory) SaveClipboardMarkdown(ctx context.Context) {
	if !h.markdown.busy.CompareAndSwap(false, true) {
		return
	}
	defer h.markdown.busy.Store(false)
	text, err := h.clipboardMarkdown()
	if err == nil {
		err = h.writeMarkdown(ctx, text, time.Now())
	}
	if err != nil {
		h.reportMarkdownFailure(ctx, err)
	}
}

func (h *windowsHistory) clipboardMarkdown() (string, error) {
	if h.runtime == nil || h.runtime.service == nil || h.runtime.service.Guard == nil || h.markdown.read == nil {
		return "", i18n.Error(i18n.ClipboardServiceDown)
	}
	var payload clipboard.Payload
	// The guard keeps the snapshot clear of a write EcoPaste is making.
	err := h.runtime.service.Guard.Synchronize(func(func(int) bool) error {
		var err error
		payload, err = h.markdown.read()
		return err
	})
	if err != nil {
		return "", fmt.Errorf(i18n.T(i18n.ErrorReadClipboard), err)
	}
	return clipboard.PayloadMarkdown(payload), nil
}

// writeMarkdown asks where to save text and writes it there. NSGo replaces the
// destination only once the new file is complete, so a failed save leaves an
// existing file as it was. Cancelling is not an error.
func (h *windowsHistory) writeMarkdown(ctx context.Context, text string, stamp time.Time) error {
	if text == "" {
		return i18n.Error(i18n.ErrorMarkdownNoText)
	}
	if h.saveFile == nil {
		return i18n.Error(i18n.NoticeMarkdownSaveFailed)
	}
	var refused error
	_, err := h.saveFile(ctx, core.SaveOptions{
		Name: fmt.Sprintf("EcoPaste-%s.md", stamp.Local().Format("20060102-150405")),
		MIME: "text/markdown",
		Data: []byte(text),
		// The dialog shows the refusal and stays open, so the chosen path is
		// never changed after the user confirmed replacing it.
		Accept: func(path string) error {
			refused = nil
			if !strings.EqualFold(filepath.Ext(path), ".md") {
				refused = i18n.Error(i18n.ErrorMarkdownExtension)
			}
			return refused
		},
	})
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err == nil, refused != nil && errors.Is(err, refused):
		// NSGo repeats the last refusal when the user cancels after seeing it.
		return nil
	}
	return fmt.Errorf(i18n.T(i18n.ErrorSaveMarkdown), err)
}

func (h *windowsHistory) reportMarkdownFailure(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	slog.Error("save as markdown", "module", "desktopapp.markdown", "error", err)
	if h.markdown.showFailure != nil {
		h.markdown.showFailure(ctx, i18n.T(i18n.NoticeMarkdownSaveFailed), err.Error())
	}
}

func readClipboardText() (clipboard.Payload, error) {
	reading, err := windows.ReadPasteboard()
	if err != nil {
		return clipboard.Payload{}, err
	}
	return clipboard.Payload{Text: reading.Text, HTML: reading.HTML}, nil
}

// showFailureAlert shows a native alert and waits until it is dismissed.
func showFailureAlert(ctx context.Context, app *core.Scope, title, message string) {
	done := make(chan struct{})
	app.Post(func() {
		app.ShowAlert(core.AlertConfig{Title: title, Message: message}, func(int) { close(done) })
	})
	select {
	case <-done:
	case <-ctx.Done():
	}
}

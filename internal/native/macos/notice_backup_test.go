//go:build darwin

package macos

import (
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

// Match the simultaneous failures in the app's merge tests without
// registering shortcuts or changing the login item.
func backupWarningNotices() [2]Notice {
	previous := i18n.Current()
	defer i18n.SetLanguage(string(previous))
	var notices [2]Notice
	const modifiers = "Control+Alt+Shift+Command+"
	for i, tc := range []struct{ language, panel, settings string }{
		{"en-US", "Control+Alt+M", modifiers + "V"},
		{"zh-CN", modifiers + "ArrowRight", modifiers + "ArrowLeft"},
	} {
		i18n.SetLanguage(tc.language)
		notices[i] = Notice{
			Kind:  NoticeWarning,
			Title: i18n.T(i18n.BackupMergedDoneTitle) + "\n" + i18n.T(i18n.BackupAutostartWarning),
			Message: strings.Join([]string{
				i18n.Tf(i18n.ShortcutOccupiedShort, ShortcutNoticeLabel(tc.panel)),
				i18n.Tf(i18n.ShortcutOccupiedShort, ShortcutNoticeLabel(tc.settings)),
				i18n.Tf(i18n.ShortcutUnassigned, i18n.T(i18n.SettingsOpenClipboard)),
				i18n.T(i18n.BackupAutostartFailed) + i18n.T(i18n.AutostartEnableFailed),
				i18n.Tf(i18n.BackupMergeSummary, 12, 3, 1),
			}, "\n"),
		}
	}
	return notices
}

func TestNoticeBackupWarningsFit(t *testing.T) {
	withNoticeHost(t, 400, 440, 38, func(host *noticeHost) {
		for _, notice := range backupWarningNotices() {
			handle := host.show(notice, time.Now())
			card := host.cards[handle.id]
			if card == nil {
				t.Error("missing backup warning card")
				continue
			}
			// The title and first three body lines must fit without wrapping.
			// Detailed login errors and counts are available in the tooltip.
			for _, field := range []struct {
				label objc.ID
				lines []string
			}{
				{card.title, strings.Split(notice.Title, "\n")},
				{card.message, strings.Split(notice.Message, "\n")[:3]},
			} {
				if limit := objc.Send[int64](field.label, sel("maximumNumberOfLines")); limit < int64(len(field.lines)) {
					t.Errorf("label allows %d lines, need %d", limit, len(field.lines))
				}
				width := bounds(field.label).Size.Width
				for _, line := range field.lines {
					if need := settingsTextWidth(line, field.label.Send(sel("font"))); need > width {
						t.Errorf("%q needs %.1f points, have %.1f", line, need, width)
					}
				}
			}
			if tooltip := goString(card.view.Send(sel("toolTip"))); !strings.Contains(tooltip, notice.Message) {
				t.Error("full merge details missing from tooltip")
			}
		}
	})
}

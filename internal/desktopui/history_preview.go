package desktopui

import (
	"context"
	"log/slog"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func (s *historyState) selectItem(id string) {
	s.loadPreview(id)
}

func (s *historyState) previewVisible() bool {
	return s.previewOpen != nil && s.previewOpen.Get()
}

func (s *historyState) previewFailure(id string) error {
	if s.previewError == nil || s.previewErrorID != id {
		return nil
	}
	return s.previewError
}

func (s *historyState) loadPreview(id string) {
	if s.model == nil || id == "" {
		return
	}
	moved := s.selectedID.Get() != id
	s.selectedID.Set(id)
	s.previewError = nil
	s.previewErrorID = id
	s.previewDirty = false
	if s.previewLoaded.Get().failed {
		s.previewLoaded.Set(previewLoad{})
	}
	s.cancelPreviewRequest()
	if moved && s.selectionMoved != nil {
		s.selectionMoved()
	}
	seq := s.previewSeq.Load()
	ctx, cancel := context.WithCancel(s.ctx)
	s.previewCancel = cancel
	go func() {
		defer cancel()
		preview, err := s.model.Preview(ctx, id)
		s.scope.Post(func() {
			if s.previewSeq.Load() != seq || s.ctx.Err() != nil {
				return
			}
			s.previewCancel = nil
			if err != nil {
				slog.Error("load desktop preview", "module", "desktopui.history", "error", err)
				s.preview.Set(presentation.HistoryPreview{})
				s.previewLoaded.Set(previewLoad{id: id, failed: true})
				s.previewError = err
				s.previewErrorID = id
				if s.previewVisible() {
					if s.closePreview != nil {
						s.closePreview()
					} else {
						s.previewOpen.Set(false)
					}
					s.failNotice(i18n.NoticePreviewFailed, err)
				}
				return
			}
			s.previewError = nil
			s.previewErrorID = ""
			s.preview.Set(preview)
			s.previewLoaded.Set(previewLoad{id: id})
		})
	}()
}

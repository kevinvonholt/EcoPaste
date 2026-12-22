package desktopui

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

type fakeHistory struct {
	mu           sync.Mutex
	items        []presentation.HistoryItem
	groups       []presentation.GroupOption
	preview      presentation.HistoryPreview
	previewedID  string
	previewErr   error
	openedID     string
	revealedID   string
	savedImageID string
	openErr      error
	revealErr    error
	saveImageErr error
	savedTextID  string
	saveTextErr  error
	savedNoteID  string
	savedNote    string
	saveNoteErr  error
	copiedID     string
	copiedText   string
	dragFiles    map[string][]string
	dragCalls    []string
	dragErr      error
	pastedID     string
	pasteErr     error
	copyCalls    int
	copyTextCall int
	pasteCalls   int
	copyPlain    bool
	copyTextErr  error
	favoriteTog  int
	pinnedTog    int
	deletedID    string
	clearCalls   int
	clearAll     bool
	createdGroup presentation.GroupOption
	renamedID    string
	renamedName  string
	deletedGroup string
	movedItemID  string
	movedGroupID string
	queries      []presentation.HistoryQuery
	groupCalls   int
	updates      chan struct{}
	panelOptions presentation.HistoryPanelOptions
	openBehavior presentation.HistoryOpenBehavior
	openSet      bool
}

func (f *fakeHistory) List(ctx context.Context, query presentation.HistoryQuery) (presentation.HistoryPage, error) {
	if err := ctx.Err(); err != nil {
		return presentation.HistoryPage{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, query)
	items := make([]presentation.HistoryItem, 0, len(f.items))
	keyword := strings.ToLower(strings.TrimSpace(query.Keyword))
	for _, item := range f.items {
		if query.FavoriteOnly && !item.Favorite {
			continue
		}
		if query.GroupID != "" && item.GroupID != query.GroupID {
			continue
		}
		if query.Filter != "" && item.Kind != query.Filter && item.SubKind != query.Filter {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(item.Title), keyword) {
			continue
		}
		items = append(items, item)
	}
	total := len(items)
	start := max(query.Offset, 0)
	if start > total {
		start = total
	}
	end := total
	if query.Limit > 0 {
		end = min(total, start+query.Limit)
	}
	return presentation.HistoryPage{Items: items[start:end], Total: int64(total), HasMore: end < total}, nil
}

func (f *fakeHistory) Preview(ctx context.Context, id string) (presentation.HistoryPreview, error) {
	if err := ctx.Err(); err != nil {
		return presentation.HistoryPreview{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.previewedID = id
	return f.preview, f.previewErr
}

func (f *fakeHistory) Copy(_ context.Context, id string, plain bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copiedID = id
	f.copyCalls++
	f.copyPlain = plain
	return nil
}

func (f *fakeHistory) CopyText(_ context.Context, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copiedText = text
	f.copyTextCall++
	return f.copyTextErr
}

func (f *fakeHistory) DragFiles(_ context.Context, id string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dragCalls = append(f.dragCalls, id)
	if f.dragErr != nil {
		return nil, f.dragErr
	}
	return append([]string(nil), f.dragFiles[id]...), nil
}

func (f *fakeHistory) Paste(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pastedID = id
	f.pasteCalls++
	return f.pasteErr
}

func (f *fakeHistory) Open(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.openedID = id
	return f.openErr
}

func (f *fakeHistory) Reveal(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revealedID = id
	return f.revealErr
}

func (f *fakeHistory) SaveImage(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.savedImageID = id
	return f.saveImageErr
}

func (f *fakeHistory) SaveMarkdown(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.savedTextID = id
	return f.saveTextErr
}

func (f *fakeHistory) SaveNote(_ context.Context, id, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveNoteErr != nil {
		return f.saveNoteErr
	}
	f.savedNoteID = id
	f.savedNote = strings.TrimSpace(text)
	for i := range f.items {
		if f.items[i].ID == id {
			f.items[i].Note = f.savedNote
			break
		}
	}
	return nil
}

func (f *fakeHistory) ToggleFavorite(_ context.Context, id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.favoriteTog++
	for i := range f.items {
		if f.items[i].ID == id {
			f.items[i].Favorite = !f.items[i].Favorite
			return f.items[i].Favorite, nil
		}
	}
	return false, nil
}

func (f *fakeHistory) TogglePinned(_ context.Context, id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pinnedTog++
	for i := range f.items {
		if f.items[i].ID == id {
			f.items[i].Pinned = !f.items[i].Pinned
			return f.items[i].Pinned, nil
		}
	}
	return false, nil
}

func (f *fakeHistory) Delete(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletedID = id
	kept := f.items[:0]
	for _, item := range f.items {
		if item.ID != id {
			kept = append(kept, item)
		}
	}
	f.items = kept
	return nil
}

func (f *fakeHistory) Clear(_ context.Context, all bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clearCalls++
	f.clearAll = all
	kept := f.items[:0]
	for _, item := range f.items {
		if !all && (item.Favorite || item.Pinned) {
			kept = append(kept, item)
		}
	}
	f.items = kept
	return nil
}

func (f *fakeHistory) Groups(ctx context.Context) ([]presentation.GroupOption, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.groupCalls++
	return append([]presentation.GroupOption(nil), f.groups...), nil
}

func (f *fakeHistory) CreateGroup(_ context.Context, value string) (*presentation.GroupOption, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	group := presentation.GroupOption{
		ID:   "group-" + strings.ReplaceAll(strings.ToLower(value), " ", "-"),
		Name: strings.TrimSpace(value),
	}
	f.groups = append(f.groups, group)
	f.createdGroup = group
	return &group, nil
}

func (f *fakeHistory) RenameGroup(_ context.Context, id, value string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.renamedID = id
	f.renamedName = strings.TrimSpace(value)
	for i := range f.groups {
		if f.groups[i].ID == id {
			f.groups[i].Name = strings.TrimSpace(value)
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeHistory) DeleteGroup(_ context.Context, id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletedGroup = id
	kept := f.groups[:0]
	found := false
	for _, group := range f.groups {
		if group.ID == id {
			found = true
			continue
		}
		kept = append(kept, group)
	}
	f.groups = kept
	for i := range f.items {
		if f.items[i].GroupID == id {
			f.items[i].GroupID = ""
		}
	}
	return found, nil
}

func (f *fakeHistory) MoveToGroup(_ context.Context, itemID, groupID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.movedItemID = itemID
	f.movedGroupID = groupID
	for i := range f.items {
		if f.items[i].ID == itemID {
			f.items[i].GroupID = groupID
		}
	}
	return nil
}

func (f *fakeHistory) Updates() <-chan struct{} { return f.updates }

func (f *fakeHistory) PanelOptions() presentation.HistoryPanelOptions {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.panelOptions
}

func (f *fakeHistory) OpenBehavior() presentation.HistoryOpenBehavior {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.openSet {
		return presentation.HistoryOpenBehavior{Filter: "preserve", GroupID: "preserve"}
	}
	return f.openBehavior
}

type fakeSettings struct {
	values           presentation.SettingsValues
	applied          []string
	openDirCalls     atomic.Int32
	updateCalls      atomic.Int32
	diagnosticsCalls atomic.Int32
	logsCalls        atomic.Int32
	sourceCalls      atomic.Int32
	issuesCalls      atomic.Int32
	aboutErr         error
	updateErr        error
	updateFn         func() error
	applyFn          func(path string, value any)
	applyErr         error
	loadCalls        atomic.Int32
	resizeCalls      atomic.Int32
	resizeHeight     atomic.Int64
	resizeScope      *core.Scope

	backupInspectMode  string
	backupInspectErr   error
	backupInspectPaths []string
	backupExportResult presentation.BackupExportResult
	backupExportErr    error
	backupExportCalls  []backupExportCall
	backupImportResult presentation.BackupImportResult
	backupImportErr    error
	backupImportCalls  []backupImportCall

	changeDirCalls []string
	changeDirErr   error
	changeDirFn    func(parent string)
	restoreCalls   int
	restoreErr     error
	restoreFn      func()
}

type backupExportCall struct {
	mode     string
	password string
}

type backupImportCall struct {
	path     string
	password string
	action   string
}

func (f *fakeSettings) Load() presentation.SettingsValues {
	f.loadCalls.Add(1)
	values := f.values
	// A background Apply can change the store while the UI renders its last snapshot.
	values.Apps = slices.Clone(values.Apps)
	return values
}

func (f *fakeSettings) Apply(path string, value any) error {
	f.applied = append(f.applied, path)
	if f.applyFn != nil {
		f.applyFn(path, value)
	}
	return f.applyErr
}

func (f *fakeSettings) OpenDataDir() error {
	f.openDirCalls.Add(1)
	return nil
}

func (f *fakeSettings) ChangeDataDir(parent string) error {
	f.changeDirCalls = append(f.changeDirCalls, parent)
	if f.changeDirFn != nil {
		f.changeDirFn(parent)
	}
	return f.changeDirErr
}

func (f *fakeSettings) RestoreDefaultDataDir() error {
	f.restoreCalls++
	if f.restoreFn != nil {
		f.restoreFn()
	}
	return f.restoreErr
}

func (f *fakeSettings) CheckForUpdates() error {
	f.updateCalls.Add(1)
	if f.updateFn != nil {
		return f.updateFn()
	}
	return f.updateErr
}

func (f *fakeSettings) CopyDiagnostics() error {
	f.diagnosticsCalls.Add(1)
	return f.aboutErr
}

func (f *fakeSettings) OpenLogs() error {
	f.logsCalls.Add(1)
	return f.aboutErr
}

func (f *fakeSettings) OpenSource() error {
	f.sourceCalls.Add(1)
	return f.aboutErr
}

func (f *fakeSettings) OpenIssues() error {
	f.issuesCalls.Add(1)
	return f.aboutErr
}

func (f *fakeSettings) SetSettingsScope(scope *core.Scope) {
	f.resizeScope = scope
}

func (f *fakeSettings) ResizeSettings(height float64) {
	f.resizeCalls.Add(1)
	f.resizeHeight.Store(int64(height))
}

func (f *fakeSettings) InspectBackup(path string) (string, error) {
	f.backupInspectPaths = append(f.backupInspectPaths, path)
	return f.backupInspectMode, f.backupInspectErr
}

func (f *fakeSettings) ExportBackup(mode, password string) (presentation.BackupExportResult, error) {
	f.backupExportCalls = append(f.backupExportCalls, backupExportCall{mode: mode, password: password})
	return f.backupExportResult, f.backupExportErr
}

func (f *fakeSettings) ImportBackup(path, password, action string) (presentation.BackupImportResult, error) {
	f.backupImportCalls = append(f.backupImportCalls, backupImportCall{path: path, password: password, action: action})
	return f.backupImportResult, f.backupImportErr
}

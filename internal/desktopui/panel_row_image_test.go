package desktopui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

func imageCardDisplay(height int) presentation.PanelDisplay {
	return presentation.PanelDisplay{
		TextMaxLines: 3, ImageMaxHeight: 64, ImagePreviewHeight: height, FileMaxCount: 3, ShowOriginal: true,
	}
}

func imageItem(id string, width, height int) presentation.HistoryItem {
	return presentation.HistoryItem{
		ID: id, Kind: "image", Title: id, ImagePath: `C:\cache\` + id + ".png",
		ImageWidth: width, ImageHeight: height, CreatedAt: time.Now(),
	}
}

// previewHistory is a history model that can also supply sharper card images.
type previewHistory struct {
	*fakeHistory
	load func(ctx context.Context, id string) (string, error)
}

func (h *previewHistory) ImagePreview(ctx context.Context, id string) (string, error) {
	return h.load(ctx, id)
}

func near(a, b core.Points) bool { return math.Abs(float64(a-b)) < 0.75 }

func TestPanelImageCardLayouts(t *testing.T) {
	pinned := imageItem("pinned", 1080, 4000)
	pinned.Pinned = true
	history := &fakeHistory{items: []presentation.HistoryItem{
		pinned, imageItem("long", 1080, 4000), imageItem("icon", 64, 48), imageItem("banner", 3000, 50),
	}}
	app := startPanelWithDisplay(t, history, imageCardDisplay(180))
	app.WaitFor("id:history-row-image-frame-pinned", 2*time.Second)
	for _, test := range []struct {
		id            string
		frameHeight   core.Points
		width, height core.Points
		mode          core.ResizeMode
	}{
		{"pinned", 96, core.Points(historyRowImageWidth()), 96, core.Cover},
		{"long", 180, core.Points(historyRowImageWidth()), 180, core.Cover},
		{"icon", 64, 64, 48, core.Contain},
		{"banner", 48, core.Points(historyRowImageWidth()) - 8, (core.Points(historyRowImageWidth()) - 8) / 60, core.Contain},
	} {
		t.Run(test.id, func(t *testing.T) {
			app.ScrollIntoView("id:history-row-image-frame-" + test.id)
			column := app.WaitFor("id:history-row-content-"+test.id, 2*time.Second)
			frame := app.WaitFor("id:history-row-image-frame-"+test.id, 2*time.Second)
			image := app.WaitFor("id:history-row-image-"+test.id, 2*time.Second)
			if !near(frame.Frame.Size.Width, column.Frame.Size.Width) || !near(frame.Frame.Size.Width, core.Points(historyRowImageWidth())) {
				t.Errorf("frame width = %v, want the row's %v", frame.Frame.Size.Width, column.Frame.Size.Width)
			}
			if !near(frame.Frame.Size.Height, test.frameHeight) {
				t.Errorf("frame height = %v, want %v", frame.Frame.Size.Height, test.frameHeight)
			}
			if size := image.Frame.Size; !near(size.Width, test.width) || !near(size.Height, test.height) {
				t.Errorf("picture = %v, want %v x %v", size, test.width, test.height)
			}
			if image.Image.ResizeMode != test.mode {
				t.Errorf("resize mode = %v, want %v", image.Image.ResizeMode, test.mode)
			}
			if test.mode == core.Cover {
				if image.Image.Position.Y != core.PositionStart {
					t.Errorf("crop position = %+v, want the top", image.Image.Position)
				}
				return
			}
			box := frame.Frame.Size
			if !near(image.Frame.Origin.X, (box.Width-test.width)/2) || !near(image.Frame.Origin.Y, (box.Height-test.height)/2) {
				t.Errorf("picture origin = %v, want it centered in %v", image.Frame.Origin, box)
			}
		})
	}
}

func TestPanelImageCardShowsThumbnailUntilPreviewIsReady(t *testing.T) {
	type answer struct {
		path string
		err  error
	}
	for _, test := range []struct {
		name string
		answer
		want string
	}{
		{"ready", answer{path: `C:\cache\sharp.png`}, "sharp.png"},
		{"nothing sharper", answer{}, "shot.png"},
		{"failed", answer{err: errors.New("broken image")}, "shot.png"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ready := make(chan answer)
			fake := &fakeHistory{
				items:        []presentation.HistoryItem{imageItem("shot", 1920, 1080)},
				panelOptions: presentation.HistoryPanelOptions{Display: imageCardDisplay(180)},
			}
			app := startPanel(t, Model{History: &previewHistory{fakeHistory: fake, load: func(ctx context.Context, _ string) (string, error) {
				select {
				case got := <-ready:
					return got.path, got.err
				case <-ctx.Done():
					return "", ctx.Err()
				}
			}}})
			image := app.WaitFor("id:history-row-image-shot", 2*time.Second)
			if image.Image.Source.URI != "" || image.Image.Placeholder.URI != fileURI(`C:\cache\shot.png`) {
				t.Fatalf("loading card shows %q over %q, want only the thumbnail", image.Image.Source.URI, image.Image.Placeholder.URI)
			}
			before := app.Find("id:history-row-shot").Bounds()
			ready <- test.answer
			want := fileURI(`C:\cache\` + test.want)
			app.WaitUntil(2*time.Second, func() bool {
				return app.Find("id:history-row-image-shot").Image.Source.URI == want
			})
			app.Load("id:history-row-image-shot", core.Size{Width: 960, Height: 540})
			app.Settle()
			if after := app.Find("id:history-row-shot").Bounds(); after != before {
				t.Errorf("loading the picture moved its row from %v to %v", before, after)
			}
		})
	}
}

func TestPanelImageCardRequestsOnlyMountedRows(t *testing.T) {
	const count = 400
	items := make([]presentation.HistoryItem, count)
	for i := range items {
		items[i] = imageItem(fmt.Sprintf("shot-%03d", i), 1200+i, 700+3*i)
	}
	var mu sync.Mutex
	requested, canceled := map[string]bool{}, map[string]bool{}
	fake := &fakeHistory{items: items, panelOptions: presentation.HistoryPanelOptions{Display: imageCardDisplay(280)}}
	app := startPanel(t, Model{History: &previewHistory{fakeHistory: fake, load: func(ctx context.Context, id string) (string, error) {
		mu.Lock()
		requested[id] = true
		mu.Unlock()
		<-ctx.Done()
		mu.Lock()
		canceled[id] = true
		mu.Unlock()
		return "", ctx.Err()
	}}})
	app.WaitFor("id:history-row-image-shot-000", 2*time.Second)
	app.WaitUntil(2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return requested["shot-000"]
	})
	mu.Lock()
	initial := len(requested)
	mu.Unlock()
	if initial > 20 {
		t.Fatalf("opening the list asked for %d previews of %d", initial, count)
	}

	app.Scroll("id:history-list", 4000)
	app.WaitUntil(2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return canceled["shot-000"]
	})
}

func TestPanelImageCardLoadsKeepScrollPosition(t *testing.T) {
	const count = 400
	sizes := [][2]int{{1920, 1080}, {1080, 9000}, {96, 64}, {3000, 120}, {484, 448}}
	items := make([]presentation.HistoryItem, count)
	for i := range items {
		size := sizes[i%len(sizes)]
		items[i] = imageItem(fmt.Sprintf("shot-%03d", i), size[0], size[1])
	}
	app := startPanelWithDisplay(t, &fakeHistory{items: items}, imageCardDisplay(180))
	app.WaitFor("id:history-row-image-shot-000", 2*time.Second)
	for _, distance := range []core.Points{0, 1500, 2500} {
		if distance > 0 {
			app.Scroll("id:history-list", distance)
		}
		app.Settle()
		before := listOffsetY(t, app)
		bounds := map[string]core.Bounds{}
		for i := range items {
			if selector := "id:history-row-" + items[i].ID; app.Exists(selector) {
				bounds[items[i].ID] = app.Find(selector).Bounds()
			}
		}
		if len(bounds) == 0 || len(bounds) > 40 {
			t.Fatalf("offset %v mounted %d of %d rows", before, len(bounds), count)
		}
		for id := range bounds {
			app.Load("id:history-row-image-"+id, core.Size{Width: 960, Height: 540})
		}
		app.Settle()
		if got := listOffsetY(t, app); got != before {
			t.Errorf("image loads scrolled the list from %v to %v", before, got)
		}
		for id, want := range bounds {
			if got := app.Find("id:history-row-" + id).Bounds(); got != want {
				t.Errorf("image loads moved row %s from %v to %v", id, want, got)
			}
		}
	}
}

func TestPanelImageFileCardsUseTheirOwnFile(t *testing.T) {
	single := presentation.HistoryItem{
		ID: "photo", Kind: "files", Title: "photo.jpg", ImagePath: `C:\pictures\photo.jpg`, ImageWidth: 4000, ImageHeight: 3000,
		Files: []presentation.HistoryFile{{Name: "photo.jpg", Path: `C:\pictures\photo.jpg`, IsImage: true}}, CreatedAt: time.Now(),
	}
	missing := presentation.HistoryItem{
		ID: "gone", Kind: "files", Title: "gone.png", CreatedAt: time.Now(),
		Files: []presentation.HistoryFile{{Name: "gone.png", IsImage: true, Missing: true}},
	}
	several := presentation.HistoryItem{
		ID: "several", Kind: "files", Title: "a.png · b.png", CreatedAt: time.Now(),
		Files: []presentation.HistoryFile{{Name: "a.png", IsImage: true}, {Name: "b.png", IsImage: true}},
	}
	fake := &fakeHistory{
		items:        []presentation.HistoryItem{single, missing, several},
		panelOptions: presentation.HistoryPanelOptions{Display: imageCardDisplay(180)},
	}
	app := startPanel(t, Model{History: &previewHistory{fakeHistory: fake, load: func(_ context.Context, id string) (string, error) {
		t.Errorf("file card %q asked for a cached preview", id)
		return "", nil
	}}})
	image := app.WaitFor("id:history-row-image-photo", 2*time.Second)
	if image.Image.Source.URI != fileURI(`C:\pictures\photo.jpg`) {
		t.Errorf("file card shows %q", image.Image.Source.URI)
	}
	for _, name := range []string{"gone.png", "a.png", "b.png"} {
		app.WaitFor("text:"+name, 2*time.Second)
	}
	if app.Exists("id:history-row-image-gone") || app.Exists("id:history-row-image-several") {
		t.Error("missing or multiple files turned into an image card")
	}
}

// TestPanelTallImageCardDoesNotBounce covers cards taller than the list, which
// can never be fully visible.
func TestPanelTallImageCardDoesNotBounce(t *testing.T) {
	history := &fakeHistory{items: []presentation.HistoryItem{
		imageItem("first", 1080, 4000), imageItem("second", 1080, 4000), imageItem("third", 1080, 4000),
	}}
	app := startPanelWithDisplay(t, history, imageCardDisplay(480))
	app.WaitFor("id:history-row-image-first", 2*time.Second)
	waitPreviewed(t, history, "first")
	app.Key("down")
	waitPreviewed(t, history, "second")
	app.Settle()
	top := app.Find("id:history-row-second").Bounds().Origin.Y - historyRowVerticalPadding
	viewport := panelListScroll(app).Bounds()
	if !near(top, viewport.Origin.Y) {
		t.Fatalf("tall card starts at %v, want the list's top %v", top, viewport.Origin.Y)
	}
	before := listOffsetY(t, app)
	for range 3 {
		app.Press("id:history-row-image-frame-second")
		app.Settle()
		if got := listOffsetY(t, app); got != before {
			t.Fatalf("pressing the tall card scrolled the list from %v to %v", before, got)
		}
	}
}

//go:build windows

package windows

import (
	"bytes"
	"image"
	"image/png"
	"reflect"
	"slices"
	"testing"
)

const protectedCanary = "synthetic protected canary"

// fakeFormats is a clipboard no test shares with the desktop. It records every
// request for data, since asking is what makes an application render a format.
type fakeFormats struct {
	names        []string
	data         map[string][]byte
	unreadable   map[string]bool
	unregistered map[string]bool
	dropFiles    []string
	requests     []string
}

var standardFormats = map[uintptr]string{
	cfText: "CF_TEXT", cfDIB: "CF_DIB", cfUnicodeText: "CF_UNICODETEXT", cfDIBV5: "CF_DIBV5",
}

func (f *fakeFormats) register(name string) uintptr {
	if f.unregistered[name] {
		return 0
	}
	index := slices.Index(f.names, name)
	if index < 0 {
		index = len(f.names)
		f.names = append(f.names, name)
	}
	return uintptr(0xC000 + index)
}

func (f *fakeFormats) name(format uintptr) string {
	if name, ok := standardFormats[format]; ok {
		return name
	}
	return f.names[format-0xC000]
}

func (f *fakeFormats) available(format uintptr) bool {
	_, ok := f.data[f.name(format)]
	return ok
}

// bytes fails for empty data the way a zero-sized global block does.
func (f *fakeFormats) bytes(format uintptr) ([]byte, bool) {
	name := f.name(format)
	f.requests = append(f.requests, name)
	data := f.data[name]
	return data, len(data) > 0 && !f.unreadable[name]
}

func (f *fakeFormats) files() []string {
	f.requests = append(f.requests, "CF_HDROP")
	return f.dropFiles
}

func samplePNG(t *testing.T) []byte {
	t.Helper()
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

// protectedClipboard offers the canary in every representation EcoPaste reads.
func protectedClipboard(t *testing.T, markers map[string][]byte) *fakeFormats {
	t.Helper()
	picture := samplePNG(t)
	dib, err := pngToDIB(picture)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeFormats{
		data: map[string][]byte{
			"CF_UNICODETEXT": encodeUTF16Z(protectedCanary),
			"CF_TEXT":        []byte(protectedCanary + "\x00"),
			"CF_DIBV5":       dib,
			"CF_DIB":         dib,
			htmlFormatName:   []byte(wrapHTML("<b>" + protectedCanary + "</b>")),
			rtfFormatName:    []byte(`{\rtf1 ` + protectedCanary + "}\x00"),
			pngFormatName:    picture,
		},
		dropFiles: []string{`C:\` + protectedCanary + ".txt"},
	}
	for name, value := range markers {
		fake.data[name] = value
	}
	return fake
}

func TestClipboardHistoryMarkers(t *testing.T) {
	const upload = "CanUploadToCloudClipboard"
	zero, one := []byte{0, 0, 0, 0}, []byte{1, 0, 0, 0}
	for _, test := range []struct {
		name     string
		markers  map[string][]byte
		excluded bool
	}{
		{"monitor exclusion with zero data", map[string][]byte{excludeFromMonitorsFormat: zero}, true},
		{"monitor exclusion with other data", map[string][]byte{excludeFromMonitorsFormat: one}, true},
		{"monitor exclusion without data", map[string][]byte{excludeFromMonitorsFormat: nil}, true},
		{"viewer ignore with zero data", map[string][]byte{viewerIgnoreFormat: zero}, true},
		{"viewer ignore with other data", map[string][]byte{viewerIgnoreFormat: []byte("yes")}, true},
		{"viewer ignore without data", map[string][]byte{viewerIgnoreFormat: nil}, true},

		{"history zero", map[string][]byte{includeInHistoryFormat: zero}, true},
		{"history one", map[string][]byte{includeInHistoryFormat: one}, false},
		{"history two", map[string][]byte{includeInHistoryFormat: {2, 0, 0, 0}}, false},
		{"history all bits", map[string][]byte{includeInHistoryFormat: {0xFF, 0xFF, 0xFF, 0xFF}}, false},
		{"history high byte only", map[string][]byte{includeInHistoryFormat: {0, 0, 0, 1}}, false},

		{"history without data", map[string][]byte{includeInHistoryFormat: nil}, true},
		{"history one byte", map[string][]byte{includeInHistoryFormat: {1}}, true},
		{"history three bytes", map[string][]byte{includeInHistoryFormat: {1, 0, 0}}, true},
		{"history padded one", map[string][]byte{includeInHistoryFormat: {1, 0, 0, 0, 0, 0, 0, 0}}, false},
		{"history padded zero", map[string][]byte{includeInHistoryFormat: {0, 0, 0, 0, 1, 0, 0, 0}}, true},

		{"cloud zero", map[string][]byte{upload: zero}, false},
		{"cloud one", map[string][]byte{upload: one}, false},

		{"exclusion beats history one", map[string][]byte{excludeFromMonitorsFormat: zero, includeInHistoryFormat: one}, true},
		{"viewer ignore beats history one", map[string][]byte{viewerIgnoreFormat: nil, includeInHistoryFormat: one}, true},
		{"history zero beats cloud one", map[string][]byte{includeInHistoryFormat: zero, upload: one}, true},
		{"history one with cloud zero", map[string][]byte{includeInHistoryFormat: one, upload: zero}, false},

		{"no marker", nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			fake := protectedClipboard(t, test.markers)
			raw, excluded := copyFormats(fake)
			if excluded != test.excluded {
				t.Fatalf("excluded = %v, want %v", excluded, test.excluded)
			}
			if !excluded {
				if got := raw.decode(); got.Text != protectedCanary || got.Excluded {
					t.Fatalf("allowed copy = %+v", got)
				}
				return
			}
			for _, request := range fake.requests {
				if request != includeInHistoryFormat {
					t.Errorf("excluded copy made its owner render %s", request)
				}
			}
			if !reflect.DeepEqual(raw, rawReading{}) {
				t.Error("excluded copy returned content")
			}
		})
	}
}

// TestPresenceMarkersAreNotRendered covers markers that are themselves
// delay-rendered: being listed is enough.
func TestPresenceMarkersAreNotRendered(t *testing.T) {
	for _, name := range []string{excludeFromMonitorsFormat, viewerIgnoreFormat} {
		fake := protectedClipboard(t, map[string][]byte{name: {0, 0, 0, 0}})
		if !historyExcluded(fake) || len(fake.requests) != 0 {
			t.Errorf("%s: requested %v", name, fake.requests)
		}
	}
}

func TestUncheckableMarkersExclude(t *testing.T) {
	for _, name := range []string{excludeFromMonitorsFormat, viewerIgnoreFormat, includeInHistoryFormat} {
		fake := protectedClipboard(t, nil)
		fake.unregistered = map[string]bool{name: true}
		if _, excluded := copyFormats(fake); !excluded || len(fake.requests) != 0 {
			t.Errorf("%s: excluded = %v after requesting %v", name, excluded, fake.requests)
		}
		// The failure must not outlive the call that hit it.
		fake.unregistered = nil
		if _, excluded := copyFormats(fake); excluded {
			t.Errorf("%s: still excluded once registration works", name)
		}
	}
	fake := protectedClipboard(t, map[string][]byte{includeInHistoryFormat: {1, 0, 0, 0}})
	fake.unreadable = map[string]bool{includeInHistoryFormat: true}
	if _, excluded := copyFormats(fake); !excluded || !slices.Equal(fake.requests, []string{includeInHistoryFormat}) {
		t.Errorf("unreadable marker: excluded = %v after requesting %v", excluded, fake.requests)
	}
}

func TestOrdinaryCopiesKeepTheirRepresentations(t *testing.T) {
	picture := samplePNG(t)
	dib, err := pngToDIB(picture)
	if err != nil {
		t.Fatal(err)
	}
	all := []string{"CF_UNICODETEXT", htmlFormatName, rtfFormatName, "CF_DIBV5", pngFormatName, "CF_HDROP"}
	withLegacy := []string{"CF_UNICODETEXT", "CF_TEXT", htmlFormatName, rtfFormatName, "CF_DIBV5", "CF_DIB", pngFormatName, "CF_HDROP"}
	for _, test := range []struct {
		name     string
		data     map[string][]byte
		files    []string
		want     Reading
		requests []string
	}{
		{"text", map[string][]byte{"CF_UNICODETEXT": encodeUTF16Z("plain")}, nil, Reading{Text: "plain"}, nil},
		{"legacy text", map[string][]byte{"CF_TEXT": []byte("legacy\x00")}, nil, Reading{Text: "legacy"}, withLegacy},
		{"html", map[string][]byte{"CF_UNICODETEXT": encodeUTF16Z("bold"), htmlFormatName: []byte(wrapHTML("<b>bold</b>"))}, nil, Reading{Text: "bold", HTML: "<b>bold</b>"}, nil},
		{"rtf", map[string][]byte{"CF_UNICODETEXT": encodeUTF16Z("rich"), rtfFormatName: []byte("{\\rtf1 rich}\x00")}, nil, Reading{Text: "rich", RTF: `{\rtf1 rich}`}, nil},
		{"png", map[string][]byte{pngFormatName: picture}, nil, Reading{PNG: picture}, withLegacy},
		{"png wins over dib", map[string][]byte{"CF_UNICODETEXT": encodeUTF16Z("caption"), "CF_DIBV5": dib, pngFormatName: picture}, nil, Reading{Text: "caption", PNG: picture}, all},
		{"files", nil, []string{`C:\notes\a.txt`}, Reading{Files: []string{`C:\notes\a.txt`}}, withLegacy},
		{"empty", nil, nil, Reading{}, withLegacy},
	} {
		t.Run(test.name, func(t *testing.T) {
			fake := &fakeFormats{data: test.data, dropFiles: test.files}
			raw, excluded := copyFormats(fake)
			if excluded {
				t.Fatal("ordinary copy was excluded")
			}
			if got := raw.decode(); !reflect.DeepEqual(got, test.want) {
				t.Errorf("reading = %+v, want %+v", got, test.want)
			}
			if test.requests != nil && !slices.Equal(fake.requests, test.requests) {
				t.Errorf("requests = %v, want %v", fake.requests, test.requests)
			}
		})
	}
	// Without a registered PNG, the bitmap is still converted.
	raw, _ := copyFormats(&fakeFormats{data: map[string][]byte{"CF_DIB": dib}})
	if got := raw.decode(); len(got.PNG) == 0 {
		t.Error("bitmap-only copy lost its image")
	}
}

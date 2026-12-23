//go:build darwin

package app

import (
	"reflect"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
)

// The stub breaks the native contract on purpose: it is excluded and still
// carries content, so the test fails if the source looks past the flag.
func TestPasteboardSourceDropsExcludedCopies(t *testing.T) {
	original := readPasteboard
	t.Cleanup(func() { readPasteboard = original })
	readPasteboard = func() (macos.Reading, error) {
		return macos.Reading{Text: "synthetic protected canary", HTML: "x", RTF: "x", PNG: []byte("x"), Files: []string{"/x"}, Excluded: true}, nil
	}
	payload, source, err := pasteboardSource{}.Read()
	if err != nil || !reflect.DeepEqual(payload, clipboard.Payload{}) || source != (clipboard.SourceApp{}) {
		t.Fatalf("Read() = %+v, %+v, %v; want nothing", payload, source, err)
	}
}

//go:build darwin

package macos

import (
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ebitengine/purego/objc"
)

const protectedCanary = "synthetic protected canary"

var (
	lazyProviderOnce     sync.Once
	lazyProviderClass    objc.Class
	lazyProviderErr      error
	lazyProviderRequests atomic.Int32
)

// newLazyProvider returns an owner that supplies text only when asked and
// counts each request. The Objective-C runtime accepts a class name once per
// process, so repeated runs share the class.
func newLazyProvider(t *testing.T) objc.ID {
	t.Helper()
	lazyProviderOnce.Do(func() {
		var protocols []*objc.Protocol
		if protocol := objc.GetProtocol("NSPasteboardItemDataProvider"); protocol != nil {
			protocols = append(protocols, protocol)
		}
		lazyProviderClass, lazyProviderErr = objc.RegisterClass("EcoPasteLazyPasteboardProvider", class("NSObject"),
			protocols, nil, []objc.MethodDef{{
				Cmd: sel("pasteboard:item:provideDataForType:"),
				Fn: func(_ objc.ID, _ objc.SEL, _, item, kind objc.ID) {
					lazyProviderRequests.Add(1)
					item.Send(sel("setString:forType:"), nsString(protectedCanary), kind)
				},
			}})
	})
	if lazyProviderErr != nil {
		t.Fatal(lazyProviderErr)
	}
	lazyProviderRequests.Store(0)
	return objc.ID(lazyProviderClass).Send(sel("new"))
}

func typedPasteboardItem(types map[string][]byte) objc.ID {
	item := objc.ID(class("NSPasteboardItem")).Send(sel("new")).Send(sel("autorelease"))
	for kind, data := range types {
		item.Send(sel("setData:forType:"), nsData(data), nsString(kind))
	}
	return item
}

func writeItems(t *testing.T, board objc.ID, items ...objc.ID) {
	t.Helper()
	list := objc.ID(class("NSMutableArray")).Send(sel("array"))
	for _, item := range items {
		list.Send(sel("addObject:"), item)
	}
	board.Send(sel("clearContents"))
	if !send[bool](board, sel("writeObjects:"), list) {
		t.Fatal("could not write the private pasteboard")
	}
}

func readPrivate(t *testing.T) Reading {
	t.Helper()
	got, err := ReadPasteboard()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// These tests use a private pasteboard and never touch the system one.
func TestPrivateTypesKeepCopiesOutOfHistory(t *testing.T) {
	text := map[string][]byte{TypeString: []byte(protectedCanary), TypeHTML: []byte("<b>" + protectedCanary + "</b>")}
	excluded := Reading{Excluded: true}
	withPrivatePasteboard(t, func(board objc.ID, _ func()) {
		for _, kind := range privateTypes {
			for name, data := range map[string][]byte{"empty": nil, "zero": {0}, "text": []byte("1")} {
				marked := map[string][]byte{kind: data}
				for textKind, value := range text {
					marked[textKind] = value
				}
				writeItems(t, board, typedPasteboardItem(marked))
				if got := readPrivate(t); !reflect.DeepEqual(got, excluded) {
					t.Errorf("%s with %s data = %+v, want an excluded reading", kind, name, got)
				}
			}
			// A private item excludes the whole copy, wherever it is.
			writeItems(t, board, typedPasteboardItem(text), typedPasteboardItem(map[string][]byte{kind: nil}))
			if got := readPrivate(t); !reflect.DeepEqual(got, excluded) {
				t.Errorf("%s on a second item = %+v, want an excluded reading", kind, got)
			}
		}

		writeItems(t, board, typedPasteboardItem(text))
		if got := readPrivate(t); got.Excluded || got.Text != protectedCanary {
			t.Errorf("ordinary copy = %+v", got)
		}
		writeItems(t, board, typedPasteboardItem(map[string][]byte{
			TypeString: []byte("other"), "org.nspasteboard.source": []byte("com.example.editor"),
		}))
		if got := readPrivate(t); got.Excluded || got.Text != "other" {
			t.Errorf("copy naming only its source = %+v", got)
		}
		board.Send(sel("clearContents"))
		if got := readPrivate(t); !reflect.DeepEqual(got, Reading{}) {
			t.Errorf("empty pasteboard = %+v", got)
		}
	})
}

// TestPrivateCopyIsNeverRequested uses a lazy provider, which AppKit only calls
// when someone asks for the data.
func TestPrivateCopyIsNeverRequested(t *testing.T) {
	owner := newLazyProvider(t)
	defer owner.Send(sel("release"))
	lazy := func(extra map[string][]byte) objc.ID {
		item := typedPasteboardItem(extra)
		types := objc.ID(class("NSMutableArray")).Send(sel("array"))
		types.Send(sel("addObject:"), nsString(TypeString))
		if !send[bool](item, sel("setDataProvider:forTypes:"), owner, types) {
			t.Fatal("could not promise data")
		}
		return item
	}
	withPrivatePasteboard(t, func(board objc.ID, _ func()) {
		writeItems(t, board, lazy(map[string][]byte{privateTypes[0]: nil}))
		if got, requests := readPrivate(t), lazyProviderRequests.Load(); !got.Excluded || requests != 0 {
			t.Errorf("private copy = %+v after %d requests, want none", got, requests)
		}
		writeItems(t, board, lazy(nil))
		if got, requests := readPrivate(t), lazyProviderRequests.Load(); got.Text != protectedCanary || requests == 0 {
			t.Errorf("ordinary lazy copy = %+v after %d requests", got, requests)
		}
	})
}

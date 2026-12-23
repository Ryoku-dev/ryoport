package kit

import (
	"testing"

	"gioui.org/widget"

	"reflect"
	"unsafe"

	lithic "github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// Every way a page keeps a field: its own, behind a pointer, in a map, inside
// a library part.
func TestTypingFindsEveryField(t *testing.T) {
	type page struct {
		field lithic.TextField
		steps map[string]*lithic.Stepper
		rows  []struct{ search lithic.Search }
		self  *page
	}
	p := &page{steps: map[string]*lithic.Stepper{"ram": {}}, rows: make([]struct{ search lithic.Search }, 2)}
	p.self = p
	count := 0
	findEditor(reflect.ValueOf(p), make(map[unsafe.Pointer]bool), func(*widget.Editor) bool { count++; return false })
	if count != 4 {
		t.Fatalf("found %d fields, want 4", count)
	}
}

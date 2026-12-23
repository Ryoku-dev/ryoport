package kit

import (
	"reflect"
	"strings"
	"unsafe"

	"gioui.org/layout"
	"gioui.org/widget"
)

var editorType = reflect.TypeFor[widget.Editor]()

// Typing reports whether a text field anywhere in views has the keyboard, so
// a letter is text there and not a shortcut. Gio says only whether a tag it is
// asked about has the focus, and the fields sit deep in the library's parts,
// so this looks through the views for them. It runs on a key press, not on a
// frame.
func Typing(gtx layout.Context, views ...any) bool {
	seen := make(map[unsafe.Pointer]bool)
	for _, view := range views {
		if findEditor(reflect.ValueOf(view), seen, func(editor *widget.Editor) bool { return gtx.Focused(editor) }) {
			return true
		}
	}
	return false
}

func findEditor(v reflect.Value, seen map[unsafe.Pointer]bool, found func(*widget.Editor) bool) bool {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() || seen[v.UnsafePointer()] || !holdsViews(v.Type().Elem()) {
			return false
		}
		seen[v.UnsafePointer()] = true
		return findEditor(v.Elem(), seen, found)
	case reflect.Struct:
		if v.Type() == editorType {
			return v.CanAddr() && found((*widget.Editor)(unsafe.Pointer(v.UnsafeAddr())))
		}
		if !holdsViews(v.Type()) {
			return false
		}
		for i := range v.NumField() {
			if findEditor(v.Field(i), seen, found) {
				return true
			}
		}
	case reflect.Slice, reflect.Array:
		if !holdsViews(v.Type().Elem()) {
			return false
		}
		for i := range v.Len() {
			if findEditor(v.Index(i), seen, found) {
				return true
			}
		}
	case reflect.Map:
		if !holdsViews(v.Type().Elem()) {
			return false
		}
		for each := v.MapRange(); each.Next(); {
			if findEditor(each.Value(), seen, found) {
				return true
			}
		}
	}
	return false
}

// holdsViews keeps the search to the window's own parts and the library's:
// the store's data is large, shared with its workers, and holds no fields.
func holdsViews(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		return holdsViews(t.Elem())
	case reflect.Struct:
		path := t.PkgPath()
		return t == editorType || path == "" || strings.Contains(path, "/ryoport/ui/") && !strings.HasSuffix(path, "/ui/env") || strings.HasSuffix(path, "/library/go/kit")
	}
	return false
}

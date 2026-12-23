package kit

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
)

// Secondary hears the other mouse button over something that is pressed with
// the first one.
type Secondary struct {
	down bool
	// Over is while the pointer is in its area, whatever else is there.
	Over bool
}

// Asked reports a click with the other button.
func (s *Secondary) Asked(gtx layout.Context) bool {
	asked := false
	for {
		got, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Press | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Leave})
		if !ok {
			return asked
		}
		switch press, ok := got.(pointer.Event); {
		case !ok:
		case press.Kind == pointer.Press:
			s.down = press.Buttons == pointer.ButtonSecondary
		case press.Kind == pointer.Enter || press.Kind == pointer.Leave:
			s.Over = press.Kind == pointer.Enter
		default:
			if press.Kind == pointer.Cancel {
				s.Over = false
			}
			asked = asked || press.Kind == pointer.Release && s.down
			s.down = false
		}
	}
}

// Area is where it listens. It lies over the rest and lets that hear too.
func (s *Secondary) Area(gtx layout.Context, size image.Point) {
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, s)
	area.Pop()
	pass.Pop()
}

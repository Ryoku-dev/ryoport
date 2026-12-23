package common

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

// Screen is what a machine shows now, or the mark of its system while it
// shows nothing.
type Screen struct {
	picture appkit.Picture
	near    appkit.Glide
}

// Layout fills its room. The picture comes a little nearer while near is set;
// whole shows all of the screen rather than cover the room with it, and leaves
// the mark on the plate it lies on.
func (s *Screen) Layout(gtx layout.Context, e *env.Env, r model.Resource, near, whole bool) layout.Dimensions {
	size, th := gtx.Constraints.Max, e.Th
	target := float32(0)
	if near {
		target = 1
	}
	closer := s.near.To(gtx, th, target)
	if shown := e.Snap.Screens[r.ID.Key()]; shown != nil && r.Kind.HasScreen() && r.State.Tone() != model.ToneIdle {
		paint.FillShape(gtx.Ops, appkit.Night(th), clip.Rect{Max: size}.Op())
		picture := shown.Image
		if size.X < gtx.Dp(520) && shown.Small != nil {
			picture = shown.Small
		}
		return s.picture.Layout(gtx, th, picture, whole, .03*closer)
	}
	s.picture.Layout(gtx, th, nil, whole, 0)
	if !whole {
		paint.FillShape(gtx.Ops, appkit.TileInk(th), clip.Rect{Max: size}.Op())
	}
	Backdrop(gtx, e, r, closer)
	return layout.Dimensions{Size: size}
}

// Backdrop is the mark of what r is, faint and far larger than its room, so
// it reads as the picture and not as an icon that is lost in it. It rises and
// clears up as near goes to 1.
func Backdrop(gtx layout.Context, e *env.Env, r model.Resource, near float32) {
	Faint(gtx, e.Th, near, func(size unit.Dp) layout.Widget { return Mark(e, r, size, e.Th.R.Fg) })
}

// Faint is Backdrop for any mark.
func Faint(gtx layout.Context, th *theme.Theme, near float32, mark func(unit.Dp) layout.Widget) {
	size := gtx.Constraints.Max
	side := min(max(size.X, size.Y)*7/10, min(size.X, size.Y)*14/10)
	at := image.Pt(size.X-side*8/10, (size.Y-side)/2-int(float32(gtx.Dp(8))*near))
	if size.Y > size.X {
		at.Y = size.Y - side*8/10 - int(float32(gtx.Dp(8))*near)
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer op.Offset(at).Push(gtx.Ops).Pop()
	// Gio blends in linear light, where dark on light needs more to be as clear
	clear := float32(.04)
	if !th.R.Dark {
		clear = .1
	}
	defer paint.PushOpacity(gtx.Ops, clear*(1+near)).Pop()
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	mark(gtx.Metric.PxToDp(side))(gtx)
}

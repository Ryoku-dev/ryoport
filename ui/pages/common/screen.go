package common

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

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
	if shown := e.Snap.Screens[r.ID.Key()]; shown != nil && r.Kind == model.KindMachine && r.State.Tone() != model.ToneIdle {
		paint.FillShape(gtx.Ops, appkit.Night(th), clip.Rect{Max: size}.Op())
		picture := shown.Image
		if size.X < gtx.Dp(520) && shown.Small != nil {
			picture = shown.Small
		}
		return s.picture.Layout(gtx, th, picture, whole, .03*closer)
	}
	s.picture.Layout(gtx, th, nil, whole, 0)
	if !whole {
		paint.FillShape(gtx.Ops, th.R.Field, clip.Rect{Max: size}.Op())
	}
	Backdrop(gtx, e, r, closer)
	return layout.Dimensions{Size: size}
}

// Backdrop is the mark of what r is, faint and far larger than its room, so
// it reads as the picture and not as an icon that is lost in it. It rises and
// clears up as near goes to 1.
func Backdrop(gtx layout.Context, e *env.Env, r model.Resource, near float32) {
	size := gtx.Constraints.Max
	side := max(size.X, size.Y) * 7 / 10
	at := image.Pt(size.X-side*8/10, (size.Y-side)/2-int(float32(gtx.Dp(8))*near))
	if size.Y > size.X {
		at.Y = size.Y - side*8/10 - int(float32(gtx.Dp(8))*near)
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer op.Offset(at).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, .04+.04*near).Pop()
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	Mark(e, r, gtx.Metric.PxToDp(side), e.Th.R.Fg)(gtx)
}

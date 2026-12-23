package kit

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Picture draws a picture that is taken again and again: each one fades in
// over the one before it.
type Picture struct {
	src      *image.RGBA
	now, was paint.ImageOp
	fade     anim.Tween
	hadOne   bool
	// waited is set once there was no picture to show, so the first one fades
	// in; one that is there from the start just is.
	waited bool
}

// Layout covers the room with src from its top left corner, where a screen
// starts to read, or shows all of it when whole is set. zoom is a share more
// than that needs.
func (p *Picture) Layout(gtx layout.Context, th *theme.Theme, src *image.RGBA, whole bool, zoom float32) layout.Dimensions {
	size := gtx.Constraints.Max
	if src == nil || src.Rect.Empty() || size.X <= 0 || size.Y <= 0 {
		p.src, p.waited = nil, true
		return layout.Dimensions{Size: size}
	}
	if src != p.src {
		p.hadOne = p.src != nil && p.src.Rect == src.Rect
		p.was, p.src, p.now = p.now, src, paint.NewImageOp(src)
		p.now.Filter = paint.FilterLinear
		motion := &th.Spec().Motion
		p.fade = anim.Tween{Duration: motion.EffectsSlow, Curve: motion.CurveTint}
		if p.hadOne || p.waited {
			p.fade.Set(gtx, 0)
		}
		p.fade.Set(gtx, 1)
		p.waited = false
	}
	shown := min(1, max(0, p.fade.Value(gtx)))
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	if p.hadOne && shown < 1 {
		p.paint(gtx, p.was, size, whole, zoom)
	}
	opacity := paint.PushOpacity(gtx.Ops, shown)
	p.paint(gtx, p.now, size, whole, zoom)
	opacity.Pop()
	area.Pop()
	return layout.Dimensions{Size: size}
}

func (p *Picture) paint(gtx layout.Context, picture paint.ImageOp, size image.Point, whole bool, zoom float32) {
	place, scale := PictureFit(picture.Size(), size, whole)
	middle := f32.Pt(float32(size.X)/2, float32(size.Y)/2)
	move := f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(place).Scale(middle, f32.Pt(1+zoom, 1+zoom))
	defer op.Affine(move).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: picture.Size()}.Push(gtx.Ops).Pop()
	picture.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// PictureFit is where a picture goes in a room and at which scale.
func PictureFit(picture, room image.Point, whole bool) (at f32.Point, scale float32) {
	across, down := float32(room.X)/float32(max(1, picture.X)), float32(room.Y)/float32(max(1, picture.Y))
	if !whole {
		return f32.Point{}, max(across, down)
	}
	scale = min(across, down)
	return f32.Pt((float32(room.X)-float32(picture.X)*scale)/2, (float32(room.Y)-float32(picture.Y)*scale)/2), scale
}

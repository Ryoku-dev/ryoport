package kit

import (
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Glide is a place or a size that moves to where it should be on the style's
// curve for things that travel.
type Glide struct{ anim.Tween }

func (g *Glide) To(gtx layout.Context, th *theme.Theme, value float32) float32 {
	motion := &th.Spec().Motion
	g.Duration, g.Curve = motion.Spatial, motion.CurveMove
	g.Set(gtx, value)
	return g.Value(gtx)
}

// Tint is a share of a colour or of an opacity, which never passes its end.
type Tint struct{ anim.Tween }

func (t *Tint) To(gtx layout.Context, th *theme.Theme, value float32) float32 {
	motion := &th.Spec().Motion
	t.Duration, t.Curve = motion.Effects, motion.CurveTint
	t.Set(gtx, value)
	return min(1, max(0, t.Value(gtx)))
}

// On is To for something that is or is not.
func (t *Tint) On(gtx layout.Context, th *theme.Theme, on bool) float32 {
	if on {
		return t.To(gtx, th, 1)
	}
	return t.To(gtx, th, 0)
}

// Count is a number on its way to its value. It counts up from nothing the
// first time and follows quickly from then on.
type Count struct {
	tween   anim.Tween
	counted bool
}

func (c *Count) To(gtx layout.Context, th *theme.Theme, value float64) float64 {
	motion := &th.Spec().Motion
	if !c.counted {
		c.counted = true
		c.tween.Duration = th.Motion.CountUp
		c.tween.Set(gtx, 0)
	} else if !c.tween.Moving(gtx) {
		c.tween.Duration = motion.Spatial
	}
	c.tween.Set(gtx, float32(value))
	return float64(c.tween.Value(gtx))
}

// Reveals brings the parts of a page in one after another when it opens.
type Reveals struct {
	start time.Time
	frame uint64
}

// revealMost is how many parts wait for the one before; later ones come with
// the last of them, so a long page is not slow to stand.
const revealMost = 8

// Begin is called once a frame. A page that was not drawn in the frame before
// this one opens again.
func (r *Reveals) Begin(gtx layout.Context, frame uint64) {
	if r.frame+1 != frame {
		r.start = gtx.Now
	}
	r.frame = frame
}

// Part lays w out as part order of the page. What moves and by how much is the
// style's: Lithic rises, Material grows, Adwaita fades, Fluent slides up far.
func (r *Reveals) Part(gtx layout.Context, th *theme.Theme, order int, w layout.Widget) layout.Dimensions {
	motion := &th.Spec().Motion
	since := gtx.Now.Sub(r.start) - time.Duration(min(order, revealMost))*motion.RevealStagger
	if anim.Reduced() || since >= max(motion.Reveal, motion.Spatial) {
		return w(gtx)
	}
	gtx.Execute(op.InvalidateCmd{})
	share := func(d time.Duration, curve [4]float32) float32 {
		return anim.Bezier(curve, max(0, float32(since)/float32(max(1, d))))
	}
	// it starts in sight, or the window would blink between two pages
	shown, moved := min(1, .3+.7*share(motion.Effects, motion.CurveTint)), share(max(motion.Reveal, motion.Spatial), motion.CurveMove)
	record := op.Record(gtx.Ops)
	dims := w(gtx)
	call := record.Stop()
	rise, scale := float32(gtx.Dp(th.Sp.S4)), float32(1)
	switch th.Design {
	case design.Material:
		rise, scale = float32(gtx.Dp(th.Sp.S3)), .94
	case design.Adwaita:
		rise, scale = 0, .98
	case design.Fluent:
		rise = float32(gtx.Dp(th.Sp.S6))
	}
	middle := f32.Pt(float32(dims.Size.X)/2, float32(dims.Size.Y)/2)
	scale += (1 - scale) * moved
	defer op.Affine(f32.AffineId().Scale(middle, f32.Pt(scale, scale)).Offset(f32.Pt(0, rise*(1-moved)))).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	call.Add(gtx.Ops)
	return dims
}

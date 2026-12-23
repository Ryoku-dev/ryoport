package kit

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
)

// Landscape is what something has been doing, as hills: the nearest is the
// first series. It grows out of the ground once, and moves on by one step with
// each new reading.
type Landscape struct {
	grow, step anim.Tween
	last       time.Time
}

// landscapeSteps is how many readings are in sight.
const landscapeSteps = 36

// Layout fills the room it is given. ink is the nearest hill's.
func (l *Landscape) Layout(gtx layout.Context, th *theme.Theme, ink color.NRGBA, layers ...*model.Series) layout.Dimensions {
	size := gtx.Constraints.Max
	if len(layers) == 0 || layers[0] == nil || size.X <= 0 || size.Y <= 0 {
		return layout.Dimensions{Size: size}
	}
	motion := &th.Spec().Motion
	if _, at, ok := layers[0].Last(); ok && !at.Equal(l.last) {
		if l.last.IsZero() {
			l.grow = anim.Tween{Duration: motion.SpatialSlow, Curve: motion.CurveMove}
			l.grow.Set(gtx, 0)
			l.grow.Set(gtx, 1)
		} else {
			l.step = anim.Tween{Duration: motion.SpatialSlow, Curve: motion.CurveTint}
			l.step.Set(gtx, 1)
			l.step.Set(gtx, 0)
		}
		l.last = at
	}
	height, behind := l.grow.Value(gtx), l.step.Value(gtx)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	for i := len(layers) - 1; i >= 0; i-- {
		if layers[i] == nil {
			continue
		}
		hill := ink
		if i > 0 {
			hill = palette.WithAlpha(ink, .32)
		}
		points := hillPoints(layers[i].Values(), size, height, behind)
		paint.FillShape(gtx.Ops, hill, clip.Outline{Path: hillPath(gtx, points, size, th.Spec().Round)}.Op())
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}

// hillPoints spreads the newest readings, each from 0 to 1, over size with one
// more than fits, so the hill can move in from the right by behind of a step.
func hillPoints(values []float64, size image.Point, height, behind float32) []f32.Point {
	const n = landscapeSteps + 1
	points := make([]f32.Point, n)
	step := float32(size.X) / float32(landscapeSteps-1)
	for i := range points {
		value := 0.
		if len(values) > 0 {
			value = values[max(0, len(values)-n+i)]
		}
		// a quiet machine still has ground to stand on
		share := .04 + .92*float32(min(1, max(0, value)))
		points[i] = f32.Pt((float32(i-1)+behind)*step, float32(size.Y)*(1-share*height))
	}
	return points
}

// hillPath is the ground under points: faceted, or turned in a round style.
func hillPath(gtx layout.Context, points []f32.Point, size image.Point, round bool) clip.PathSpec {
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(f32.Pt(points[0].X, float32(size.Y)))
	path.LineTo(points[0])
	for i := 1; i < len(points); i++ {
		if !round || i == len(points)-1 {
			path.LineTo(points[i])
			continue
		}
		path.QuadTo(points[i], points[i].Add(points[i+1]).Mul(.5))
	}
	last := points[len(points)-1]
	path.LineTo(f32.Pt(max(last.X, float32(size.X)), last.Y))
	path.LineTo(f32.Pt(max(last.X, float32(size.X)), float32(size.Y)))
	path.Close()
	return path.End()
}

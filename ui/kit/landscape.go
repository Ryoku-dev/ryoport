package kit

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	lithic "github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
)

// Landscape is what something has been doing, as hills: the nearest is the
// first series. It grows out of the ground once, and moves on by one step with
// each new reading.
type Landscape struct {
	// Scrubs lets the pointer walk back over the land.
	Scrubs bool

	grow, step anim.Tween
	last       time.Time
	pointed    bool
	at         float32
	line       Glide
	shown      Tint
	tops       []Glide
}

// Back is how many readings before the newest the pointer is at.
func (l *Landscape) Back() (int, bool) {
	return landscapeSteps - 1 - int(l.at*float32(landscapeSteps-1)+.5), l.pointed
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
	if l.Scrubs {
		l.follow(gtx, layers[0], size)
	}
	for i := len(layers) - 1; i >= 0; i-- {
		if layers[i] == nil {
			continue
		}
		hill := ink
		if i > 0 {
			hill = palette.WithAlpha(ink, .32)
		}
		values := layers[i].Values()
		points := hillPoints(values, size, height/l.top(gtx, th, i, values), behind)
		l.hill(gtx, hill, points, size, th.Spec().Round)
	}
	if l.Scrubs {
		l.mark(gtx, th, layers[0], size)
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}

// leastTop is the least a hill's highest point may stand for.
const leastTop = .2

// top is what the full height stands for in layer i: a little above its peak,
// so something that idles has a land to look at too, but never so little that
// noise turns into mountains.
func (l *Landscape) top(gtx layout.Context, th *theme.Theme, i int, values []float64) float32 {
	for len(l.tops) <= i {
		l.tops = append(l.tops, Glide{})
	}
	peak := 0.
	for _, value := range values[max(0, len(values)-landscapeSteps-1):] {
		peak = max(peak, value)
	}
	return l.tops[i].To(gtx, th, float32(min(1, max(leastTop, peak*1.4))))
}

// hill is lit along its ridge and falls off into the ground.
func (l *Landscape) hill(gtx layout.Context, ink color.NRGBA, points []f32.Point, size image.Point, round bool) {
	top := float32(size.Y)
	for _, p := range points {
		top = min(top, p.Y)
	}
	low := ink
	low.A = uint8(float32(ink.A) * .14)
	defer clip.Outline{Path: hillPath(gtx, points, size, round)}.Op().Push(gtx.Ops).Pop()
	paint.LinearGradientOp{Stop1: f32.Pt(0, top), Color1: ink, Stop2: f32.Pt(0, float32(size.Y)), Color2: low}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// follow keeps where the pointer is over the land.
func (l *Landscape) follow(gtx layout.Context, series *model.Series, size image.Point) {
	event.Op(gtx.Ops, l)
	for {
		got, ok := gtx.Event(pointer.Filter{Target: l, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if move, ok := got.(pointer.Event); ok {
			l.pointed = move.Kind == pointer.Enter || move.Kind == pointer.Move
			if l.pointed {
				l.at = min(1, max(0, move.Position.X/float32(size.X)))
			}
		}
	}
	// there is nothing before the first reading
	l.at = max(l.at, 1-float32(series.Len()-1)/float32(landscapeSteps-1))
}

// mark is a line at the reading the pointer is nearest to, with a point where
// it meets the land. It steps from one reading to the next.
func (l *Landscape) mark(gtx layout.Context, th *theme.Theme, series *model.Series, size image.Point) {
	shown := l.shown.On(gtx, th, l.pointed)
	back, _ := l.Back()
	place := float32(landscapeSteps-1-back) / float32(landscapeSteps-1) * float32(size.X)
	if shown == 0 {
		l.line.Tween = anim.Tween{}
	}
	x := l.line.To(gtx, th, place)
	if shown == 0 {
		return
	}
	value, _, _ := series.Back(back)
	y := float32(size.Y) * (1 - groundShare(value)/l.tops[0].Value(gtx))
	width, radius := gtx.Dp(2), gtx.Dp(5)
	ink := palette.WithAlpha(th.R.Fg, shown)
	paint.FillShape(gtx.Ops, palette.WithAlpha(th.R.Fg, .4*shown), clip.Rect(image.Rect(int(x)-width/2, 0, int(x)-width/2+width, size.Y)).Op())
	lithic.FillPart(gtx, th, image.Rect(int(x)-radius, int(y)-radius, int(x)+radius, int(y)+radius), 5, ink)
}

// groundShare is how high the land is at value: a quiet machine still has
// ground to stand on.
func groundShare(value float64) float32 { return .04 + .92*float32(min(1, max(0, value))) }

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
		points[i] = f32.Pt((float32(i-1)+behind)*step, float32(size.Y)*(1-groundShare(value)*height))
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

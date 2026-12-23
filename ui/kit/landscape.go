package kit

import (
	"image"
	"image/color"
	"strconv"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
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
	// Whole makes the full height all of it, so lands side by side compare.
	Whole bool

	grow, step anim.Tween
	last       time.Time
	pointed    bool
	at         float32
	line       Glide
	shown      Tint
	tops       Glide
	span       Glide
	// steps is how many readings span the land now.
	steps float32
}

// Back is how many readings before the newest the pointer is at.
func (l *Landscape) Back() (int, bool) {
	return int((1-l.at)*(l.steps-1) + .5), l.pointed
}

// From is where the land's reading back before the newest stands, as a share
// of its width.
func (l *Landscape) From(back int) float32 { return max(0, 1-float32(back)/max(1, l.steps-1)) }

const (
	// LandscapeSteps is how many readings are in sight at most.
	LandscapeSteps = 36
	// fewSteps are spread over all of the land when there are no more yet: a
	// land known at its last end only looks broken.
	fewSteps = 6
)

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
	l.steps = max(2, l.span.To(gtx, th, float32(min(LandscapeSteps, max(fewSteps, layers[0].Len())))))
	height, behind := l.grow.Value(gtx), l.step.Value(gtx)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	if l.Scrubs {
		l.follow(gtx, layers[0], size)
	}
	top := l.top(gtx, th, layers)
	if l.Scrubs {
		l.level(gtx, th, size, top)
	}
	draw := func() {
		for i := len(layers) - 1; i >= 0; i-- {
			if layers[i] == nil {
				continue
			}
			hill := ink
			if i > 0 {
				hill = Behind(ink)
			}
			l.hill(gtx, th, hill, hillPoints(layers[i].Values(), size, height/top, behind, l.steps), size, i == 0)
		}
	}
	// before the first reading nothing is known, so the land there is a ghost
	known := size.X - int((float32(layers[0].Len()-1)+behind)*float32(size.X)/(l.steps-1))
	if known > 0 {
		ghost := clip.Rect(image.Rect(0, 0, min(known, size.X), size.Y)).Push(gtx.Ops)
		faint := paint.PushOpacity(gtx.Ops, .3)
		draw()
		faint.Pop()
		ghost.Pop()
	}
	sure := clip.Rect(image.Rect(max(0, known), 0, size.X, size.Y)).Push(gtx.Ops)
	draw()
	sure.Pop()
	if l.Scrubs {
		l.mark(gtx, th, layers[0], size)
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}

// leastTop is the least a hill's highest point may stand for.
const leastTop = .2

// top is what the full height stands for, the same for every layer so they can
// be compared: a little above the highest peak for something busy, and enough
// for something idle to lie low, or a steady tenth would look like a wall.
func (l *Landscape) top(gtx layout.Context, th *theme.Theme, layers []*model.Series) float32 {
	if l.Whole {
		return 1
	}
	peak := 0.
	for _, series := range layers {
		if series == nil {
			continue
		}
		values := series.Values()
		for _, value := range values[max(0, len(values)-LandscapeSteps-1):] {
			peak = max(peak, value)
		}
	}
	return l.tops.To(gtx, th, float32(min(1, max(leastTop, peak*1.2))))
}

// Behind is the ink of a hill behind the nearest, which has ink.
func Behind(ink color.NRGBA) color.NRGBA { return palette.WithAlpha(ink, .45) }

// hill is a ridge with light that falls off under it. In the engraved style
// the nearest is cut like a print, in lines that follow the ridge down.
func (l *Landscape) hill(gtx layout.Context, th *theme.Theme, ink color.NRGBA, points []f32.Point, size image.Point, near bool) {
	round, ground, top := th.Spec().Round, float32(size.Y), float32(size.Y)
	for _, p := range points {
		top = min(top, p.Y)
	}
	lit, low := ink, ink
	fill := float32(.42)
	if !near {
		fill = .2 // a steady one behind would read as a slab
	}
	lit.A, low.A = uint8(float32(ink.A)*fill), uint8(float32(ink.A)*.03)
	body := clip.Outline{Path: hillPath(gtx, points, size, round, true)}.Op().Push(gtx.Ops)
	paint.LinearGradientOp{Stop1: f32.Pt(0, top), Color1: lit, Stop2: f32.Pt(0, ground), Color2: low}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	body.Pop()
	line := func(points []f32.Point, width float32, ink color.NRGBA) {
		paint.FillShape(gtx.Ops, ink, clip.Stroke{Path: hillPath(gtx, points, size, round, false), Width: width}.Op())
	}
	if near && th.Spec().Look.Engraved {
		cuts := min(16, int(ground-top)/gtx.Dp(14))
		lower := make([]f32.Point, len(points))
		for cut := 1; cut <= cuts; cut++ {
			// each cut is further from the last, as light on a slope is
			share := float32(cut) / float32(cuts+1)
			share *= .35 + .65*share
			for i, p := range points {
				lower[i] = f32.Pt(p.X, p.Y+(ground-p.Y)*share)
			}
			line(lower, float32(gtx.Dp(1)), palette.WithAlpha(ink, .5*(1-share)))
		}
	}
	width := gtx.Metric.PxPerDp
	if near {
		width *= 2
	}
	line(points, width, ink)
}

// level is a height the reader can measure the land by.
func (l *Landscape) level(gtx layout.Context, th *theme.Theme, size image.Point, top float32) {
	at := float32(1)
	for _, share := range []float32{1, .75, .5, .25, .1} {
		if at = share; groundShare(float64(share)) <= top*.94 {
			break
		}
	}
	y := int(float32(size.Y) * (1 - groundShare(float64(at))/top))
	pad, dash := gtx.Dp(th.Sp.S4), gtx.Dp(3)
	record := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	words := lithic.Text(th, th.T.Caption, th.R.Fg2, strconv.Itoa(int(at*100))+"%")(gtx).Size
	call := record.Stop()
	for x := pad; x < size.X-2*pad-words.X; x += 3 * dash {
		paint.FillShape(gtx.Ops, palette.WithAlpha(th.R.Fg2, .35), clip.Rect(image.Rect(x, y, x+dash, y+max(1, gtx.Dp(1)))).Op())
	}
	defer op.Offset(image.Pt(size.X-pad-words.X, y-words.Y/2)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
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
	l.at = max(l.at, 1-float32(series.Len()-1)/(l.steps-1))
}

// mark is a line at the reading the pointer is nearest to, with a point where
// it meets the land. It steps from one reading to the next.
func (l *Landscape) mark(gtx layout.Context, th *theme.Theme, series *model.Series, size image.Point) {
	shown := l.shown.On(gtx, th, l.pointed)
	back, _ := l.Back()
	place := l.From(back) * float32(size.X)
	if shown == 0 {
		l.line.Tween = anim.Tween{}
	}
	x := l.line.To(gtx, th, place)
	if shown == 0 {
		return
	}
	value, _, _ := series.Back(back)
	y := float32(size.Y) * (1 - groundShare(value)/l.tops.Value(gtx))
	width, radius := gtx.Dp(2), gtx.Dp(5)
	ink := palette.WithAlpha(th.R.Fg, shown)
	paint.FillShape(gtx.Ops, palette.WithAlpha(th.R.Fg, .4*shown), clip.Rect(image.Rect(int(x)-width/2, 0, int(x)-width/2+width, size.Y)).Op())
	lithic.FillPart(gtx, th, image.Rect(int(x)-radius, int(y)-radius, int(x)+radius, int(y)+radius), 5, ink)
}

// groundShare is how high the land is at value: a quiet machine still has
// ground to stand on.
func groundShare(value float64) float32 { return .04 + .92*float32(min(1, max(0, value))) }

// hillPoints spreads the newest readings, each from 0 to 1, so that steps of
// them take size with one more than fits, so the hill can move in from the right by behind of a step.
func hillPoints(values []float64, size image.Point, height, behind, steps float32) []f32.Point {
	const n = LandscapeSteps + 1
	points := make([]f32.Point, n)
	step := float32(size.X) / (steps - 1)
	for i := range points {
		value := 0.
		if len(values) > 0 {
			value = values[max(0, len(values)-n+i)]
		}
		points[i] = f32.Pt(float32(size.X)-(float32(n-1-i)-behind)*step, float32(size.Y)*(1-groundShare(value)*height))
	}
	return points
}

// hillPath is the ridge through points, or the ground under it: faceted, or
// turned in a round style.
func hillPath(gtx layout.Context, points []f32.Point, size image.Point, round, ground bool) clip.PathSpec {
	var path clip.Path
	path.Begin(gtx.Ops)
	if ground {
		path.MoveTo(f32.Pt(points[0].X, float32(size.Y)))
		path.LineTo(points[0])
	} else {
		path.MoveTo(points[0])
	}
	for i := 1; i < len(points); i++ {
		if !round || i == len(points)-1 {
			path.LineTo(points[i])
			continue
		}
		path.QuadTo(points[i], points[i].Add(points[i+1]).Mul(.5))
	}
	last := points[len(points)-1]
	path.LineTo(f32.Pt(max(last.X, float32(size.X)), last.Y))
	if !ground {
		return path.End()
	}
	path.LineTo(f32.Pt(max(last.X, float32(size.X)), float32(size.Y)))
	path.Close()
	return path.End()
}

package common

import (
	"cmp"
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

const (
	// stageWide and stageHigh are the room a stage needs. In less, a page
	// scrolls as one column.
	stageWide = unit.Dp(860)
	stageHigh = unit.Dp(540)
	stageGap  = unit.Dp(10)
	// StageSide is how wide the plates at the side are.
	StageSide = unit.Dp(336)
	stageFoot = unit.Dp(188)
)

// Stage is an open thing with what it is in front: one large plate for that,
// one under it, and the rest at its side.
type Stage struct {
	id      model.ID
	from    image.Rectangle
	grow    anim.Tween
	reveals appkit.Reveals
	side    appkit.List
	lights  [8]appkit.Light // the hero's, then each plate's by its order
}

// Scene is what stands on a stage.
type Scene struct {
	Hero layout.Widget
	// Ratio is the hero's width to its height, 0 to leave it all the room.
	Ratio float32
	// More is what stands under the picture on the hero's plate.
	More unit.Dp
	// Foot is under the hero, and Side are plates at its right. The last of
	// them takes the room that is left and scrolls.
	Foot layout.Widget
	// FootHigh is the foot's height, 0 for the usual one.
	FootHigh unit.Dp
	Side     []layout.Widget
}

// Fits reports whether the page has the room for a stage.
func (s *Stage) Fits(gtx layout.Context) bool { return stageFits(gtx) }

func stageFits(gtx layout.Context) bool {
	return gtx.Constraints.Max.X >= gtx.Dp(stageWide) && gtx.Constraints.Max.Y >= gtx.Dp(stageHigh-env.BarRoom)
}

// Layout lays scene out under header. A thing pressed on another page grows
// out of where it was there.
func (s *Stage) Layout(gtx layout.Context, e *env.Env, header layout.Widget, scene Scene) layout.Dimensions {
	gtx.Constraints.Max.Y += e.Under
	th, size, gap := e.Th, gtx.Constraints.Max, gtx.Dp(stageGap)
	s.reveals.Begin(gtx, e.Frame)
	if id := e.Nav.Selected; id != s.id {
		s.id, s.from = id, e.Nav.TakeFrom()
		s.reveals = appkit.Reveals{}
		s.reveals.Begin(gtx, e.Frame)
		s.side = appkit.List{}
		motion := &th.Spec().Motion
		s.grow = anim.Tween{Duration: motion.SpatialSlow, Curve: motion.CurveMove}
		if !s.from.Empty() {
			s.grow.Set(gtx, 0)
		}
		s.grow.Set(gtx, 1)
	}
	grown := float32(1)
	if !s.from.Empty() {
		grown = s.grow.Value(gtx)
	}

	side := gtx.Dp(StageSide)
	left := size.X - side - gap
	if len(scene.Side) == 0 {
		left = size.X
	}
	if e.Sheet == nil {
		e.Sheet = new(env.Sheet)
	}
	e.Sheet.Aside = size.X - left
	record := op.Record(gtx.Ops)
	head := header(gtx).Size.Y
	headCall := record.Stop()
	e.Sheet.Own = true

	// the bar stands under the large plates, and the side has its whole height
	low := size.Y
	if e.Class != env.Compact {
		e.Sheet.Column = image.Pt(0, left)
		low -= gtx.Dp(env.BarRoom)
	}
	high := low
	if scene.Foot != nil {
		high = low - gtx.Dp(cmp.Or(scene.FootHigh, stageFoot)) - gap
		if scene.Ratio > 0 {
			high = min(high, head+int(float32(left)/scene.Ratio)+gtx.Dp(scene.More))
		}
		s.plate(gtx, e, 1, image.Rect(0, high+gap, left, low), scene.Foot)
	}
	// tabs that found no room beside the title are on the hero's plate only
	y := min(head, e.Sheet.NW.Y)
	for i, w := range scene.Side {
		if y >= size.Y {
			break
		}
		if i == len(scene.Side)-1 {
			s.plate(gtx, e, 2+i, image.Rect(left+gap, y, size.X, size.Y), func(gtx layout.Context) layout.Dimensions {
				values := map[string]any{}
				if over := size.Y - e.Bar.Min.Y; !e.Bar.Empty() && e.Bar.Max.X > left+gap {
					values[appkit.FootKey] = over
				}
				gtx.Values = values
				return s.side.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					gtx.Values = map[string]any{appkit.BareKey: true}
					return layout.UniformInset(th.Sp.S4).Layout(gtx, w)
				})
			})
			break
		}
		room := gtx
		room.Constraints = layout.Constraints{Min: image.Pt(side, 0), Max: image.Pt(side, size.Y-y)}
		record := op.Record(gtx.Ops)
		tall := layout.UniformInset(th.Sp.S4).Layout(room, w).Size.Y
		call := record.Stop()
		s.plate(gtx, e, 2+i, image.Rect(left+gap, y, size.X, min(size.Y, y+tall)), func(gtx layout.Context) layout.Dimensions {
			call.Add(gtx.Ops)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		y += tall + gap
	}

	// the hero is last, so it grows over the rest
	full := image.Rect(0, 0, left, high)
	bounds := between(s.from.Sub(e.At), full, grown)
	ne := e.Sheet.NE
	ne.X = max(0, ne.X-(size.X-left))
	bites := appkit.Bites{NW: scaled(e.Sheet.NW, grown), NE: scaled(ne, grown), Foot: e.Dock.Sub(bounds.Min)}
	top := int(float32(head) * grown)
	hero := func(gtx layout.Context) layout.Dimensions {
		offset := op.Offset(bounds.Min).Push(gtx.Ops)
		gtx.Constraints = layout.Exact(bounds.Size())
		appkit.Plate{Bites: bites, Light: &s.lights[0]}.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
			defer op.Offset(image.Pt(0, top)).Push(gtx.Ops).Pop()
			gtx.Constraints = layout.Exact(image.Pt(bounds.Dx(), max(0, bounds.Dy()-top)))
			return scene.Hero(gtx)
		})
		offset.Pop()
		return layout.Dimensions{Size: size}
	}
	if s.from.Empty() {
		s.reveals.Part(gtx, th, 0, hero)
	} else {
		hero(gtx)
	}
	if grown < 1 {
		defer paint.PushOpacity(gtx.Ops, max(0, 2*grown-1)).Pop()
	}
	headCall.Add(gtx.Ops)
	return layout.Dimensions{Size: size}
}

func (s *Stage) plate(gtx layout.Context, e *env.Env, order int, bounds image.Rectangle, w layout.Widget) {
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return
	}
	defer op.Offset(bounds.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(bounds.Size())
	s.reveals.Part(gtx, e.Th, order, func(gtx layout.Context) layout.Dimensions {
		return appkit.Plate{Bites: appkit.Bites{Foot: e.Dock.Sub(bounds.Min)}, Light: &s.lights[order%len(s.lights)]}.Layout(gtx, e.Th, w)
	})
}

func between(from, to image.Rectangle, share float32) image.Rectangle {
	if share == 1 {
		return to
	}
	mix := func(a, b int) int { return a + int(float32(b-a)*share) }
	return image.Rect(mix(from.Min.X, to.Min.X), mix(from.Min.Y, to.Min.Y), mix(from.Max.X, to.Max.X), mix(from.Max.Y, to.Max.Y))
}

func scaled(p image.Point, share float32) image.Point {
	at := f32.Pt(float32(p.X), float32(p.Y)).Mul(share)
	return image.Pt(int(at.X), int(at.Y))
}

// Still is the hero of a thing with nothing to show now: its mark, how it is
// in large words, and what can be done about it.
func Still(gtx layout.Context, e *env.Env, r model.Resource, title string, body ...layout.Widget) layout.Dimensions {
	th, size := e.Th, gtx.Constraints.Max
	Backdrop(gtx, e, r, 0)
	gtx.Constraints.Min = image.Point{}
	layout.UniformInset(th.Sp.S5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(560))
		parts := append([]layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Name, Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, title)
		}}, body...)
		return Stack(gtx, th.Sp.S3, parts...)
	})
	return layout.Dimensions{Size: size}
}

package kit

import (
	"image"
	"image/color"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	lithic "github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
)

// Press is a card, row or chip that is one button, with the style's answer to
// the pointer, its focus ring and the hand cursor.
type Press struct {
	lithic.Click
	// Listed is a row of a RowList, which glides the selection in Lithic.
	Listed bool
	// Lead and Trail stand at the ends of a Row, on its plane but outside the
	// button: Gio hands a press to every area under it, so a control inside the
	// button would also press the row.
	Lead, Trail layout.Widget
	plane       lithic.PressPlane
	// a segment's inner corner, in dp, and how far it has turned to the chosen plane
	inner, chosen anim.Tween
}

// Layout lays body as the button over whatever lies under it. lit lights it
// as the pointer would.
func (p *Press) Layout(gtx layout.Context, th *theme.Theme, label string, corner float32, selected, lit bool, body layout.Widget) layout.Dimensions {
	return p.over(gtx, th, corner, selected, lit, func(gtx layout.Context) layout.Dimensions {
		return p.button(gtx, label, selected, body)
	})
}

// Card is the press on a card of its own. trailing, when set, stands at the
// right outside the button: Gio hands a press to every area under it, so an
// action inside the button would also open the card.
func (p *Press) Card(gtx layout.Context, th *theme.Theme, label string, cut unit.Dp, tone model.Tone, body, trailing layout.Widget) layout.Dimensions {
	corner := float32(cut)
	if spec := th.Spec(); spec.Look.Layer {
		corner = spec.Corner.Card
	}
	return ToneCard(gtx, th, cut, tone, func(gtx layout.Context) layout.Dimensions {
		return p.over(gtx, th, corner, false, false, func(gtx layout.Context) layout.Dimensions {
			button := func(gtx layout.Context) layout.Dimensions { return p.button(gtx, label, false, body) }
			if trailing == nil {
				return button(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, button),
				layout.Rigid(trailing),
			)
		})
	})
}

// Row is the press on one row of a run; first and last mark the run's ends. A style
// that sets its rows apart as segments (Material) draws the run as one group, as
// Android's Settings does: each row on the style's row plane, its outer corner at
// the run's ends and its inner corner between rows, rounding toward the outer one
// under the pointer and all the way when held, focused or chosen. The other styles
// keep their row corner.
func (p *Press) Row(gtx layout.Context, th *theme.Theme, label string, first, last, selected bool, body layout.Widget) layout.Dimensions {
	spec := th.Spec()
	if !segmented(th) {
		return p.over(gtx, th, RowCorner(th), selected, false, func(gtx layout.Context) layout.Dimensions {
			return p.rowButton(gtx, label, selected, body)
		})
	}
	record := op.Record(gtx.Ops)
	dims := p.rowButton(gtx, label, selected, body)
	call := record.Stop()
	bounds := image.Rectangle{Max: dims.Size}

	// a row holds text, so its corner moves on the effects curve, never past
	// its end (material/motion.md, list row); the colour goes with it
	inner, chosen := spec.Corner.RowInner, float32(0)
	switch {
	case selected || p.Pressed() || gtx.Focused(&p.Clickable):
		inner = spec.Corner.Row
	case p.Hovered():
		inner = spec.Corner.RowHover
	}
	if selected {
		chosen = 1
	}
	for _, tween := range []*anim.Tween{&p.inner, &p.chosen} {
		tween.Duration, tween.Curve = spec.Motion.Effects, spec.Motion.CurveTint
	}
	p.inner.Set(gtx, inner)
	p.chosen.Set(gtx, chosen)

	c := segmentCorners(gtx, th, bounds, first, last, p.inner.Value(gtx))
	shape := clip.RRect{Rect: bounds, NW: c[0], NE: c[1], SE: c[2], SW: c[3]}.Push(gtx.Ops)
	paint.Fill(gtx.Ops, palette.Mix(th.R.Paint(spec.Paint.RowPlane), SelectionFill(th), p.chosen.Value(gtx)))
	// the layer and the ripple are cut to the segment by its shape
	p.layerInk(th, selected)
	p.plane.Wash(gtx, th, &p.Click, bounds, 0, false)
	shape.Pop()
	call.Add(gtx.Ops)
	// the ring goes just inside the row, where its neighbours cannot cover it, as
	// the library's own rows draw theirs; Ring strokes outside the box it is given
	out := gtx.Dp(unit.Dp(spec.Size.FocusRingGap)) + max(1, gtx.Dp(unit.Dp(spec.Size.FocusRingWidth)))
	p.plane.Ring(gtx, th, &p.Click, bounds.Inset(out), spec.Corner.Row-float32(gtx.Metric.PxToDp(out)))
	return dims
}

// segmentCorners are one segment's corners in pixels, NW NE SE SW: the style's row
// corner at the run's ends and inner, a value of Spec().Corner, between rows, each
// held to half the shorter side.
func segmentCorners(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, first, last bool, inner float32) [4]int {
	half := min(bounds.Dx(), bounds.Dy()) / 2
	px := func(dp float32) int { return min(gtx.Dp(unit.Dp(dp)), half) }
	top, bottom := px(inner), px(inner)
	if first {
		top = px(th.Spec().Corner.Row)
	}
	if last {
		bottom = px(th.Spec().Corner.Row)
	}
	return [4]int{top, top, bottom, bottom}
}

func (p *Press) rowButton(gtx layout.Context, label string, selected bool, body layout.Widget) layout.Dimensions {
	button := func(gtx layout.Context) layout.Dimensions { return p.button(gtx, label, selected, body) }
	if p.Lead == nil && p.Trail == nil {
		return button(gtx)
	}
	children := make([]layout.FlexChild, 0, 3)
	if p.Lead != nil {
		children = append(children, layout.Rigid(p.Lead))
	}
	children = append(children, layout.Flexed(1, button))
	if p.Trail != nil {
		children = append(children, layout.Rigid(p.Trail))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (p *Press) button(gtx layout.Context, label string, selected bool, body layout.Widget) layout.Dimensions {
	return p.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		return body(gtx)
	})
}

func (p *Press) over(gtx layout.Context, th *theme.Theme, corner float32, selected, lit bool, content layout.Widget) layout.Dimensions {
	record := op.Record(gtx.Ops)
	dims := content(gtx)
	call := record.Stop()
	bounds := image.Rectangle{Max: dims.Size}
	if selected && (!p.Listed || th.Spec().Look.Layer) {
		lithic.FillPart(gtx, th, bounds, corner, SelectionFill(th))
	}
	p.layerInk(th, selected)
	// the keyboard lights it as the pointer does: a ring alone is easy to miss
	p.plane.Wash(gtx, th, &p.Click, bounds, corner, lit || !th.Spec().Look.Layer && gtx.Focused(&p.Clickable))
	call.Add(gtx.Ops)
	p.plane.Ring(gtx, th, &p.Click, bounds, corner)
	return dims
}

// layerInk gives a chosen row's layer and ripple the selection's ink in the styles that
// layer their states, as the library's tablet does; Lithic keeps the row's own.
func (p *Press) layerInk(th *theme.Theme, selected bool) {
	p.plane.Ink = color.NRGBA{}
	if selected && th.Spec().Look.Layer {
		p.plane.Ink, _ = SelectionInks(th)
	}
}

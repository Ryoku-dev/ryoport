package kit

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	lithic "github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Lift sets Lithic's planes apart. Its ladder lays the window, the pane and
// the card on one ground and tells them apart by a hairline, which leaves an
// app this full of tables a flat sheet. Here the window keeps the ground, the
// pane stands above it, a card above the pane and a tonal button above the
// card. The other styles have their own.
func Lift(th *theme.Theme) {
	// a menu here is long, and is shown whole where the window has the room;
	// a notice stands over a table, so it is as small as its words allow
	size := &th.Spec().Size
	size.MenuVisibleItemsCount, size.PlacardWidthMax, size.FactsRowHeight = 30, 400, 34
	if th.Spec().Look.Layer {
		return
	}
	pane := palette.Mix(th.R.Ground, th.R.Stone3, .6)
	th.R.Stone1, th.R.Stone2, th.R.Field = pane, pane, palette.Mix(th.R.Field, th.R.Vein, .3)
}

// BareKey in gtx.Values lays slabs straight on the plate they are on, where
// that plate is no wider than one card.
const BareKey = "ryoport.bare"

// Slab is the library's slab: body inside a card and its inset. In Lithic the
// library draws a card by its line alone, so its plane is laid here.
func Slab(gtx layout.Context, th *theme.Theme, body layout.Widget) layout.Dimensions {
	if gtx.Values[BareKey] != nil {
		return body(gtx)
	}
	if th.Spec().Look.Layer {
		return lithic.SlabContent(gtx, th, body)
	}
	return Card(gtx, th, unit.Dp(th.Spec().Corner.Card), func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(th.Spec().Size.SlabInset)).Layout(gtx, body)
	})
}

// Sheet is a table on a card: its titles on a band of their own at the top,
// and rows under it down to where they end. Where rows are segments they are
// their own group, and the titles stand over them on the pane.
func Sheet(gtx layout.Context, th *theme.Theme, titles, rows layout.Widget) layout.Dimensions {
	record := op.Record(gtx.Ops)
	above := gtx
	above.Constraints.Min = image.Point{}
	head := titles(above)
	headCall := record.Stop()
	below := gtx
	below.Constraints = layout.Constraints{
		Min: image.Pt(gtx.Constraints.Max.X, 0),
		Max: image.Pt(gtx.Constraints.Max.X, max(0, gtx.Constraints.Max.Y-head.Size.Y)),
	}
	record = op.Record(gtx.Ops)
	body := rows(below)
	bodyCall := record.Stop()
	bounds := image.Rect(0, 0, gtx.Constraints.Max.X, head.Size.Y+body.Size.Y)
	if !segmented(th) {
		corner := th.Spec().Corner.Card
		CardSurface(gtx, th, bounds, unit.Dp(corner))
		band := clip.Rect(image.Rect(0, 0, bounds.Max.X, head.Size.Y)).Push(gtx.Ops)
		lithic.FillPart(gtx, th, bounds, corner, palette.WithAlpha(th.R.Field, .7))
		band.Pop()
		Rule(gtx, th, head.Size.Y)
	}
	headCall.Add(gtx.Ops)
	offset := op.Offset(image.Pt(0, head.Size.Y)).Push(gtx.Ops)
	bodyCall.Add(gtx.Ops)
	offset.Pop()
	return layout.Dimensions{Size: bounds.Max}
}

// Well is a plane sunk below the pane, for text that scrolls by itself.
func Well(gtx layout.Context, th *theme.Theme, bounds image.Rectangle) {
	corner := th.Spec().Corner.Card
	lithic.FillPart(gtx, th, bounds, corner, th.R.Ground)
	lithic.StrokePart(gtx, th, bounds, corner, palette.WithAlpha(th.R.Vein, .7))
}

// Rule is a hairline over the width it is given, quieter than a card's edge.
func Rule(gtx layout.Context, th *theme.Theme, y int) {
	line := palette.WithAlpha(th.R.Vein, .5)
	paint.FillShape(gtx.Ops, line, clip.Rect(image.Rect(0, y, gtx.Constraints.Max.X, y+max(1, gtx.Dp(1)))).Op())
}

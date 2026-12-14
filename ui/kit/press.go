package kit

import (
	"image"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	lithic "github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
)

// Press is a card, row or chip that is one button, with the style's answer to
// the pointer, its focus ring and the hand cursor.
type Press struct {
	lithic.Click
	// Listed is a row of a RowList, which glides the selection in Lithic.
	Listed bool
	plane  lithic.PressPlane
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
	p.plane.Wash(gtx, th, &p.Click, bounds, corner, lit)
	call.Add(gtx.Ops)
	p.plane.Ring(gtx, th, &p.Click, bounds, corner)
	return dims
}

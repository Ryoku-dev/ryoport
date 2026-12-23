package common

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/ui/env"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

// Door is a hero that opens its thing when it is pressed anywhere.
type Door struct {
	press appkit.Press
	hint  appkit.Tint
}

// Layout lays words at the foot of the hero and, in its middle, what a press
// does: always, or only while the pointer is over it.
func (d *Door) Layout(gtx layout.Context, e *env.Env, name string, act env.Act, always bool, words layout.Widget) layout.Dimensions {
	th, size := e.Th, gtx.Constraints.Max
	if act.Run != nil && d.press.Clicked(gtx) {
		act.Run()
	}
	near := d.press.Hovered()
	inside := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(size)
		layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return words(gtx)
		})
		if act.Run == nil {
			return layout.Dimensions{Size: size}
		}
		shown := d.hint.On(gtx, th, near)
		if always {
			shown = 1
		}
		defer paint.PushOpacity(gtx.Ops, shown).Pop()
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			defer op.Offset(image.Pt(0, int(float32(gtx.Dp(8))*(1-shown)))).Push(gtx.Ops).Pop()
			return pill(gtx, e, act)
		})
		return layout.Dimensions{Size: size}
	}
	if act.Run == nil {
		return inside(gtx)
	}
	return d.press.Layout(gtx, th, act.Label+" "+name, 0, false, false, inside)
}

func pill(gtx layout.Context, e *env.Env, act env.Act) layout.Dimensions {
	th := e.Th
	record := op.Record(gtx.Ops)
	dims := layout.Inset{Top: th.Sp.S3, Bottom: th.Sp.S3, Left: th.Sp.S4, Right: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
			layout.Rigid(appkit.Icon(th, act.Icon, 22, th.R.Fg)), layout.Rigid(kit.Text(th, th.T.Title, th.R.Fg, act.Label)))
	})
	call := record.Stop()
	kit.FillPart(gtx, th, image.Rectangle{Max: dims.Size}, th.Spec().Corner.Search, palette.Mix(appkit.PlateInk(th), th.R.Field, .9))
	call.Add(gtx.Ops)
	return dims
}

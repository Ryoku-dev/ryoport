package container

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// reveal fades new content in as it rises the last 8 dp into place, the
// work pane's navigate motion. It draws nothing extra once settled.
type reveal struct {
	key   string
	tween anim.Tween
}

func (r *reveal) Layout(gtx layout.Context, th *theme.Theme, key string, body layout.Widget) layout.Dimensions {
	if r.key != key {
		first := r.key == ""
		r.key = key
		r.tween = anim.Tween{Duration: th.Motion.Navigate}
		if first {
			r.tween.Set(gtx, 1)
		} else {
			r.tween.Set(gtx, 0)
			r.tween.Set(gtx, 1)
		}
	}
	shown := r.tween.Value(gtx)
	if shown >= 1 {
		return body(gtx)
	}
	rise := int(float32(gtx.Dp(unit.Dp(8))) * (1 - shown))
	defer op.Offset(image.Pt(0, rise)).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	return body(gtx)
}

func section(th *theme.Theme, title string, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(common.SectionTitle(th, title, nil)),
			layout.Rigid(body),
		)
	}
}

// stack lays widgets in a column with gap between them, skipping nils.
func stack(gtx layout.Context, gap unit.Dp, widgets ...layout.Widget) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(widgets))
	for _, widget := range widgets {
		if widget != nil {
			children = append(children, layout.Rigid(widget))
		}
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(gap)}.Layout(gtx, children...)
}

// columns sets two widgets side by side when each gets at least minimum,
// and stacks them otherwise.
func columns(gtx layout.Context, th *theme.Theme, minimum unit.Dp, left, right layout.Widget) layout.Dimensions {
	gap := gtx.Dp(th.Sp.S5)
	if gtx.Constraints.Max.X < 2*gtx.Dp(minimum)+gap {
		return layout.Flex{Axis: layout.Vertical, Gap: gap}.Layout(gtx, layout.Rigid(left), layout.Rigid(right))
	}
	return layout.Flex{Gap: gap}.Layout(gtx, layout.Flexed(1, left), layout.Flexed(1, right))
}

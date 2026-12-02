package container

import (
	"image"
	"image/color"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

// hoverCard is a card that is one click: it lifts under the pointer and
// shows the hand cursor, so it reads as something to press.
type hoverCard struct {
	kit.Click
	wash anim.Tween
}

func (h *hoverCard) Layout(gtx layout.Context, th *theme.Theme, label string, tone model.Tone, body layout.Widget) layout.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := h.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		return body(gtx)
	})
	call := macro.Stop()
	bounds := image.Rectangle{Max: dims.Size}
	cut := gtx.Dp(th.Cut.Mid)
	kit.SlabSurface(gtx, th, bounds, cut, th.R.Slab)
	h.paintWash(gtx, th, bounds, cut)
	call.Add(gtx.Ops)
	kit.ToneMark(gtx, th, bounds, appkit.Tone(tone))
	return dims
}

// Row is the same press target without a plane, for a line inside a card.
func (h *hoverCard) Row(gtx layout.Context, th *theme.Theme, label string, body layout.Widget) layout.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := h.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		return body(gtx)
	})
	call := macro.Stop()
	h.paintWash(gtx, th, image.Rectangle{Max: dims.Size}, gtx.Dp(appkit.RowCut(th)))
	call.Add(gtx.Ops)
	return dims
}

// paintWash fades the hover wash in and out; a settled wash asks for no frame.
func (h *hoverCard) paintWash(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, cut int) {
	target := float32(0)
	h.wash.Duration = th.Motion.HoverOut
	if h.Hovered() {
		target = 1
		h.wash.Duration = th.Motion.HoverIn
	}
	h.wash.Set(gtx, target)
	amount := h.wash.Value(gtx)
	ink := th.R.Hover()
	if h.Pressed() {
		ink, amount = th.R.Press(), 1
	}
	if amount > 0 {
		kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(ink, amount))
	}
}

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

func section(th *theme.Theme, title string, trailing layout.Widget, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					label := kit.Text(th, th.T.Title, th.R.Fg, title)
					if trailing == nil {
						return label(gtx)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
						layout.Flexed(1, label),
						layout.Rigid(trailing),
					)
				})
			}),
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

func glyph(icon *widget.Icon, size unit.Dp, ink color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		return icon.Layout(gtx, ink)
	}
}

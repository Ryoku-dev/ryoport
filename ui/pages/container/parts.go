package container

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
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

package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	lithic "github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Icon lays icon out in a square of size, in the style's own drawing. A nil
// icon keeps its room, so rows stay level.
func Icon(th *theme.Theme, icon *widget.Icon, size unit.Dp, ink color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		side := min(gtx.Dp(size), gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
		gtx.Constraints = layout.Exact(image.Pt(side, side))
		if icon == nil {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
		return lithic.IconIn(th, icon).Layout(gtx, ink)
	}
}

package kit

import (
	"gioui.org/layout"
	"gioui.org/unit"

	lithic "github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// Search keeps the Lithic editor and focus behavior in a toolbar-sized field.
func Search(gtx layout.Context, th *theme.Theme, field *lithic.Search) layout.Dimensions {
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(SearchHeight(th)))
	gtx.Constraints.Min.Y = min(gtx.Constraints.Min.Y, gtx.Constraints.Max.Y)
	return field.Layout(gtx, th)
}

// SearchHeight is the style's own search field, but a toolbar's in Lithic.
func SearchHeight(th *theme.Theme) unit.Dp {
	if spec := th.Spec(); spec.Look.Layer {
		return unit.Dp(spec.Size.SearchHeight)
	}
	return tokens.SizePlaqueHeightSmall + 4
}

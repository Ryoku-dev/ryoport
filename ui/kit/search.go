package kit

import (
	"gioui.org/layout"

	lithic "github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// Search keeps the Lithic editor and focus behavior in a toolbar-sized field.
func Search(gtx layout.Context, th *theme.Theme, field *lithic.Search) layout.Dimensions {
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(SearchHeight))
	gtx.Constraints.Min.Y = min(gtx.Constraints.Min.Y, gtx.Constraints.Max.Y)
	return field.Layout(gtx, th)
}

const SearchHeight = tokens.SizePlaqueHeightSmall + 4

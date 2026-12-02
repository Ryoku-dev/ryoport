// Package kit holds the pieces Ryoport draws that the Lithic library does not
// carry: OS logos, a scrolling pane its page can steer, the fleet's row list,
// a column grid, and the card a page sets a group of facts on.
package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	lithic "github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
	"github.com/ryoku-dev/ryoport/internal/model"
)

// Tone is the library's word for a resource state's tone. The backend keeps
// its own type so it never imports the UI library.
func Tone(t model.Tone) palette.Tone {
	switch t {
	case model.ToneAlive:
		return palette.Alive
	case model.ToneBusy:
		return palette.Becoming
	case model.ToneAttention:
		return palette.Attention
	case model.TonePaused:
		return palette.Paused
	case model.ToneBad:
		return palette.Failed
	}
	return palette.Idle
}

// RowCut is the corner of a row in th's design, as the library's tablets
// and row list draw it: square in Lithic, the small radius in a round design.
func RowCut(th *theme.Theme) unit.Dp {
	if th.Design.Profile().Round {
		return th.Cut.Small
	}
	return 0
}

// SelectionInks are the inks on a chosen row: its title and its quiet second
// line, as the library's tablet sets them over the selection wash.
func SelectionInks(th *theme.Theme) (ink, quiet color.NRGBA) {
	ink, quiet = th.R.OnContainer, th.R.Fg3
	if ink.A == 0 {
		ink = th.R.Fg
	}
	if wash := th.R.Select(); wash.A == 255 {
		quiet = palette.Mix(ink, wash, tokens.AlphaOnSel2)
	}
	return ink, quiet
}

// Card lays body on the design's card plane with the Lithic cut, which a
// round design turns into its own corner. Unlike lithic.SlabContent it adds
// no inset, so a page keeps its own spacing.
func Card(gtx layout.Context, th *theme.Theme, cut unit.Dp, body layout.Widget) layout.Dimensions {
	record := op.Record(gtx.Ops)
	dims := body(gtx)
	call := record.Stop()
	lithic.SlabSurface(gtx, th, image.Rectangle{Max: dims.Size}, gtx.Dp(cut), th.R.Slab)
	call.Add(gtx.Ops)
	return dims
}

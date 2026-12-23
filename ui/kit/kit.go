// Package kit holds the pieces Ryoport draws that the Lithic library does not
// carry: OS logos, a scrolling pane its page can steer, the fleet's row list,
// a column grid, and the card a page sets a group of facts on.
package kit

import (
	"image"
	"image/color"

	"gioui.org/io/key"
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

// RowCorner is the corner of a row: square in Lithic.
func RowCorner(th *theme.Theme) float32 {
	if spec := th.Spec(); spec.Look.Layer {
		return spec.Corner.Row
	}
	return 0
}

// segmented says the style sets a run of rows apart as segments of one group
// (Material), rather than one plane with lines between or a card each.
func segmented(th *theme.Theme) bool { return th.Spec().Look.Rows == "segmented" }

// SegmentGap is the room between the rows of a run of Press.Row: the style's
// settings gap where rows are segments, and none where they meet.
func SegmentGap(th *theme.Theme) unit.Dp {
	if !segmented(th) {
		return 0
	}
	return unit.Dp(th.Spec().Size.SettingsRowGap)
}

// SelectionFill is the plane of a chosen row.
func SelectionFill(th *theme.Theme) color.NRGBA {
	if spec := th.Spec(); spec.Look.Layer {
		return th.R.Paint(spec.Paint.RowOn)
	}
	return th.R.Select()
}

// SelectionInks are the inks on a chosen row: its title and its quiet second
// line, as the library's tablet sets them over the selection.
func SelectionInks(th *theme.Theme) (ink, quiet color.NRGBA) {
	if spec := th.Spec(); spec.Look.Layer {
		ink = th.R.Paint(spec.Paint.RowOnInk)
		return ink, ink
	}
	ink, quiet = th.R.OnContainer, th.R.Fg2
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
	CardSurface(gtx, th, image.Rectangle{Max: dims.Size}, cut)
	call.Add(gtx.Ops)
	return dims
}

// ListCard is a Card, padded by inset, that holds one run of Press.Row. Where
// rows are segments the run is its own group, so neither the card nor its
// padding is drawn, as the library's slab of setting rows does.
func ListCard(gtx layout.Context, th *theme.Theme, cut unit.Dp, inset layout.Inset, body layout.Widget) layout.Dimensions {
	if segmented(th) {
		return body(gtx)
	}
	return Card(gtx, th, cut, func(gtx layout.Context) layout.Dimensions { return inset.Layout(gtx, body) })
}

// CardSurface is the plane of a Card. The library gives a cut the corner of
// its size, so outside Lithic this asks with the cut that a card's corner has.
func CardSurface(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, cut unit.Dp) {
	if spec := th.Spec(); spec.Look.Layer {
		for cut = 1; cut < 99 && th.Design.Corner(float32(cut), 999, 999) < spec.Corner.Card; cut++ {
		}
	} else {
		lithic.Fill(gtx, th, bounds, gtx.Dp(cut), th.R.Stone4)
	}
	lithic.SlabSurface(gtx, th, bounds, gtx.Dp(cut), th.R.Slab)
}

// ToneCard is a Card with the state of what it holds notched into its corner,
// which only Lithic does: elsewhere the card's words and icons say it.
func ToneCard(gtx layout.Context, th *theme.Theme, cut unit.Dp, tone model.Tone, body layout.Widget) layout.Dimensions {
	dims := Card(gtx, th, cut, body)
	if th.Spec().Look.Engraved {
		lithic.ToneMark(gtx, th, image.Rectangle{Max: dims.Size}, Tone(tone))
	}
	return dims
}

// Saved reports Ctrl S, which sends a form from any of its fields.
func Saved(gtx layout.Context) bool {
	saved := false
	for {
		got, ok := gtx.Event(key.Filter{Name: "S", Required: key.ModShortcut})
		if !ok {
			return saved
		}
		if press, ok := got.(key.Event); ok && press.State == key.Press {
			saved = true
		}
	}
}

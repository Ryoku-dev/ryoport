package common

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Row is one line of a Group: its words and the control at its end.
type Row struct {
	Title, Detail string
	Control       layout.Widget
	// Wide is a control a narrow pane sets under the words.
	Wide bool
	// Ruled draws the row in Lithic, which rules its own lines on the pane.
	Ruled layout.Widget
}

// Group is a list of rows in the style's own grouped rows, or Lithic's lines.
// It keeps each row's hover and focus from frame to frame.
type Group struct{ rows []*kit.SettingRow }

func (g *Group) Layout(gtx layout.Context, th *theme.Theme, rows ...Row) layout.Dimensions {
	for len(g.rows) < len(rows) {
		g.rows = append(g.rows, new(kit.SettingRow))
	}
	children := make([]layout.FlexChild, len(rows))
	for i, row := range rows {
		draw := row.Ruled
		if draw == nil || th.Spec().Look.Layer {
			state := g.rows[i]
			state.Title, state.Detail, state.First, state.Last = row.Title, row.Detail, i == 0, i == len(rows)-1
			state.Stacked = row.Wide && gtx.Constraints.Max.X < gtx.Dp(480)
			draw = func(gtx layout.Context) layout.Dimensions { return state.Layout(gtx, th, row.Control) }
		}
		children[i] = layout.Rigid(draw)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// Facts lays facts on the pane in Lithic and on a card elsewhere.
func Facts(th *theme.Theme, facts []kit.Fact) layout.Widget {
	return OnCard(th, kit.Facts(th, facts))
}

// OnCard sets body on a card where the style groups a page in cards, and
// leaves it on the pane in Lithic.
func OnCard(th *theme.Theme, body layout.Widget) layout.Widget {
	if th.Spec().Look.Engraved {
		return body
	}
	return func(gtx layout.Context) layout.Dimensions {
		return kit.SlabContent(gtx, th, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return body(gtx)
		})
	}
}

// Quiet is a quiet line that wraps.
func Quiet(th *theme.Theme, style theme.TextStyle, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return kit.Label{Style: style, Color: th.R.Fg3}.Layout(gtx, th, text)
	}
}

// Note is a quiet line about the rows under it.
func Note(th *theme.Theme, style theme.TextStyle, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		inset := layout.Inset{}
		if th.Spec().Look.Layer {
			inset.Bottom = th.Sp.S3
		}
		return inset.Layout(gtx, Quiet(th, style, text))
	}
}

package common

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

// Row is one line of a Group: its words and the control at its end.
type Row struct {
	Title, Detail string
	Control       layout.Widget
	// Wide is a control a narrow pane sets under the words.
	Wide bool
}

// Group is a list of rows in the style's own grouped rows, on a card in Lithic,
// whose rows have no plane. It keeps each row's hover and focus.
type Group struct{ rows []*kit.SettingRow }

func (g *Group) Layout(gtx layout.Context, th *theme.Theme, rows ...Row) layout.Dimensions {
	for len(g.rows) < len(rows) {
		g.rows = append(g.rows, new(kit.SettingRow))
	}
	if len(rows) == 0 {
		return layout.Dimensions{}
	}
	list := func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, len(rows))
		for i, row := range rows {
			state := g.rows[i]
			state.Title, state.Detail, state.First, state.Last = row.Title, row.Detail, i == 0, i == len(rows)-1
			state.Stacked = row.Wide && gtx.Constraints.Max.X < gtx.Dp(480)
			children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions { return state.Layout(gtx, th, row.Control) })
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	if th.Spec().Look.Layer {
		return list(gtx)
	}
	return appkit.Slab(gtx, th, list)
}

// Facts lays facts on a card.
func Facts(th *theme.Theme, facts []kit.Fact) layout.Widget {
	return OnCard(th, kit.Facts(th, facts))
}

// OnCard sets body on a card as wide as it can be.
func OnCard(th *theme.Theme, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return appkit.Slab(gtx, th, func(gtx layout.Context) layout.Dimensions {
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

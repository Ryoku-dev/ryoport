package common

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Section is a titled part of a page.
func Section(th *theme.Theme, title string, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(SectionTitle(th, title, nil)),
			layout.Rigid(body),
		)
	}
}

// Aside is a section at the side of a stage, where the plate is its card.
func Aside(th *theme.Theme, title string, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return Stack(gtx, th.Sp.S2, kit.Text(th, th.T.Title, th.R.Fg, title), body)
	}
}

// Stack lays widgets in a column with gap between them, skipping nils.
func Stack(gtx layout.Context, gap unit.Dp, widgets ...layout.Widget) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(widgets))
	for _, widget := range widgets {
		if widget != nil {
			children = append(children, layout.Rigid(widget))
		}
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(gap)}.Layout(gtx, children...)
}

// Columns sets two widgets side by side when each gets at least minimum,
// and stacks them otherwise.
func Columns(gtx layout.Context, th *theme.Theme, minimum unit.Dp, left, right layout.Widget) layout.Dimensions {
	gap := gtx.Dp(th.Sp.S5)
	if gtx.Constraints.Max.X < 2*gtx.Dp(minimum)+gap {
		return layout.Flex{Axis: layout.Vertical, Gap: gap}.Layout(gtx, layout.Rigid(left), layout.Rigid(right))
	}
	return layout.Flex{Gap: gap}.Layout(gtx, layout.Flexed(1, left), layout.Flexed(1, right))
}

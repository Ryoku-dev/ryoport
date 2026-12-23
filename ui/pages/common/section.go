package common

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// SectionTitle heads a part of a page as the style heads a group of rows.
func SectionTitle(th *theme.Theme, title string, trailing layout.Widget) layout.Widget {
	style, ink, inset := th.T.Title, th.R.Fg, layout.Inset{Bottom: th.Sp.S3}
	if spec := th.Spec(); spec.Look.Layer {
		style, ink = th.T.Group, th.R.Paint(spec.Paint.Section)
		inset = layout.Inset{Left: unit.Dp(spec.Size.SectionInset), Bottom: unit.Dp(spec.Size.SlabTitleGap)}
	}
	return func(gtx layout.Context) layout.Dimensions {
		return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return headLine(gtx, th, kit.Text(th, style, ink, title), trailing)
		})
	}
}

// Figure is a chart or a meter under its name and reading, on a card of its
// own where the style has cards.
func Figure(th *theme.Theme, title string, reading, body layout.Widget) layout.Widget {
	return OnCard(th, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(cardTitle(th, title, reading)), layout.Rigid(body))
	})
}

func cardTitle(th *theme.Theme, title string, trailing layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return headLine(gtx, th, kit.Text(th, th.T.Title, th.R.Fg, title), trailing)
		})
	}
}

func headLine(gtx layout.Context, th *theme.Theme, label, trailing layout.Widget) layout.Dimensions {
	if trailing == nil {
		return label(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
		layout.Flexed(1, label),
		layout.Rigid(trailing),
	)
}

// Meter is a reading on one line, over a bar where it is a share of something.
func Meter(th *theme.Theme, name, reading string, share float64) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		line := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
				layout.Flexed(1, kit.Text(th, th.T.Body, th.R.Fg2, name)),
				layout.Rigid(kit.Text(th, th.T.Mono, th.R.Fg, reading)),
			)
		}
		if share < 0 {
			return line(gtx)
		}
		return Stack(gtx, th.Sp.S2, line, func(gtx layout.Context) layout.Dimensions {
			return kit.BladeMeter{Fraction: share, Ink: th.R.Fg2}.Layout(gtx, th)
		})
	}
}

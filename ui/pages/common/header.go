package common

import (
	"image"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

const (
	headerTile = unit.Dp(44)
)

type HeaderContent struct {
	Tone    model.Tone
	Mark    layout.Widget
	Name    string
	Outline float64
	Proof   []Span
	Note    string
	Acts    layout.Widget
	Below   layout.Widget
}

// Header is the top of a page: what it is about, how that is, and what to do
// with it, in one line where there is room.
type Header struct{ back kit.IconPlaque }

func (h *Header) Layout(gtx layout.Context, e *env.Env, c HeaderContent) layout.Dimensions {
	th := e.Th
	var rise layout.Widget
	if e.Sheet != nil {
		rise, e.Sheet.Rise = e.Sheet.Rise, nil
		// a page's first tab is a stage with plates at its side: the others leave
		// that room too, or the tabs would move from under the pointer
		if rise != nil && e.Sheet.Aside == 0 && stageFits(gtx) {
			e.Sheet.Aside = gtx.Dp(StageSide + stageGap)
		}
	}
	top := func(gtx layout.Context) layout.Dimensions {
		return Top(gtx, e, func(gtx layout.Context) layout.Dimensions { return h.title(gtx, e, c) }, rise, c.Acts)
	}
	if c.Below == nil {
		return top(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(top), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.Sp.S4, Left: th.Sp.S4, Right: th.Sp.S4}.Layout(gtx, c.Below)
	}))
}

func (h *Header) title(gtx layout.Context, e *env.Env, c HeaderContent) layout.Dimensions {
	th := e.Th
	name := func(gtx layout.Context) layout.Dimensions {
		if c.Outline >= 0 {
			return kit.BecomingName{Name: c.Name, Fraction: c.Outline, Tone: appkit.Tone(c.Tone), Compact: true}.Layout(gtx, th)
		}
		parts := []layout.FlexChild{layout.Rigid(kit.Text(th, th.T.Section, th.R.Fg, c.Name))}
		if e.Nav.Shows(e.Nav.Selected) {
			if r, ok := e.Snap.Resource(e.Nav.Selected); ok {
				if marks := Traits(r); len(marks) > 0 {
					parts = append(parts, layout.Rigid(kit.Marks(th, marks)))
				}
			}
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx, parts...)
	}
	lines := []layout.FlexChild{layout.Rigid(name)}
	if len(c.Proof) > 0 {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if e.Class == env.Expanded {
				return Sentence(gtx, th, th.T.Body, th.R.Fg2, c.Proof)
			}
			// one line leaves the room to the page
			words := ""
			for _, span := range c.Proof {
				words += span.Text
			}
			return kit.Label{Style: th.T.Body, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th, words)
		}))
	}
	if c.Note != "" {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 2}.Layout(gtx, th, c.Note)
		}))
	}
	words := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(2)}.Layout(gtx, lines...)
	}
	parts := make([]layout.FlexChild, 0, 3)
	// no list stands beside the page here, so the way back to it does
	if e.Class != env.Expanded && e.Nav.Page.Section() {
		if h.back.Clicked(gtx) {
			e.Nav.Back()
			gtx.Execute(op.InvalidateCmd{})
		}
		parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			h.back.Small, h.back.Kind, h.back.Icon, h.back.Description = true, kit.PlaqueTonal, icons.ArrowBack, i18n.T("Back")
			return h.back.Layout(gtx, th)
		}))
	}
	if c.Mark != nil && gtx.Constraints.Max.X > gtx.Dp(topNarrow)/2 {
		parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return markTile(gtx, th, c) }))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx, append(parts, layout.Rigid(words))...)
}

// markTile is the page's mark on a tile in the colour of its state, which is
// where the page shows it first.
func markTile(gtx layout.Context, th *theme.Theme, c HeaderContent) layout.Dimensions {
	size := image.Pt(gtx.Dp(headerTile), gtx.Dp(headerTile))
	fill := th.R.Field
	if c.Tone != model.ToneIdle {
		fill = th.R.MineralField(appkit.Tone(c.Tone))
	}
	kit.FillPart(gtx, th, image.Rectangle{Max: size}, th.Spec().Corner.Tile, fill)
	gtx.Constraints = layout.Exact(size)
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(size.Mul(6).Div(10))
		return c.Mark(gtx)
	})
}

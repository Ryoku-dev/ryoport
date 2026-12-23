package common

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

const (
	// headerWide is the room a header needs to set its acts beside the name.
	headerWide = unit.Dp(720)
	headerTile = unit.Dp(48)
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
type Header struct{}

func (h *Header) Layout(gtx layout.Context, e *env.Env, c HeaderContent) layout.Dimensions {
	th := e.Th
	return layout.Inset{Top: th.Sp.S4, Right: th.Sp.S4, Bottom: th.Sp.S3, Left: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		title := func(gtx layout.Context) layout.Dimensions { return h.title(gtx, e, c) }
		children := make([]layout.FlexChild, 0, 3)
		if c.Acts != nil && gtx.Constraints.Max.X >= gtx.Dp(headerWide) {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				room := gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S4)}.Layout(gtx,
					layout.Flexed(1, title),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, room*6/10)
						return c.Acts(gtx)
					}),
				)
			}))
		} else {
			children = append(children, layout.Rigid(title))
			if c.Acts != nil {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: th.Sp.S3}.Layout(gtx, c.Acts)
				}))
			}
		}
		if c.Below != nil {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S3}.Layout(gtx, c.Below)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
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
				if marks := kit.ResourceMarks(r.Disposable, r.Instant, r.Sealed); len(marks) > 0 {
					parts = append(parts, layout.Rigid(kit.Marks(th, marks)))
				}
			}
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx, parts...)
	}
	lines := []layout.FlexChild{layout.Rigid(name)}
	if len(c.Proof) > 0 {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return Sentence(gtx, th, th.T.Body, th.R.Fg2, c.Proof)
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
	if c.Mark == nil {
		return words(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return markTile(gtx, th, c) }),
		layout.Flexed(1, words),
	)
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

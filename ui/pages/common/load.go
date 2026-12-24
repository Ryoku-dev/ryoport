package common

import (
	"image"
	"image/color"
	"slices"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

// Reading is one figure of a Load. One with a Series shows what Words makes of
// its value, now or where the pointer is on the land under it.
type Reading struct {
	What   string
	Value  string
	Series *model.Series
	Words  func(share float64) string
	// Share fills the line under the figure; one below 0 has none.
	Share float64
}

// Load is how busy something is: its figures over the land its readings make.
// The first series given is the nearest hill.
type Load struct {
	// Sky is what stands between the figures and the land.
	Sky   layout.Widget
	hills appkit.Landscape
	parts []loadPart
}

type loadPart struct {
	count appkit.Count
	share appkit.Glide
}

const (
	loadFigure = unit.Dp(148)
	loadCard   = unit.Dp(248)
)

func (l *Load) Layout(gtx layout.Context, e *env.Env, readings []Reading, layers ...*model.Series) layout.Dimensions {
	th, size := e.Th, gtx.Constraints.Max
	for len(l.parts) < len(readings) {
		l.parts = append(l.parts, loadPart{})
	}
	pad, gap := gtx.Dp(th.Sp.S4), gtx.Dp(th.Sp.S5)
	room := size.X - 2*pad
	across := min(len(readings), max(1, (room+gap)/(gtx.Dp(loadFigure)+gap)))
	width := (room - (across-1)*gap) / max(1, across)
	high := 0
	for i, reading := range readings[:across] {
		offset := op.Offset(image.Pt(pad+i*(width+gap), pad)).Push(gtx.Ops)
		part := gtx
		// a figure that is also a hill has the hill's ink beside its name
		key := color.NRGBA{}
		if slices.Contains(layers, reading.Series) && reading.Series != nil {
			if key = loadInk(th); reading.Series != layers[0] {
				key = appkit.Behind(key)
			}
		}
		part.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, size.Y)}
		high = max(high, l.figure(part, e, &l.parts[i], reading, key).Size.Y)
		offset.Pop()
	}
	if l.Sky != nil {
		high += gtx.Dp(th.Sp.S4)
		offset := op.Offset(image.Pt(pad, pad+high)).Push(gtx.Ops)
		part := gtx
		part.Constraints = layout.Constraints{Max: image.Pt(room, size.Y)}
		high += l.Sky(part).Size.Y
		offset.Pop()
	}
	if len(layers) == 0 || layers[0] == nil || layers[0].Len() == 0 {
		return layout.Dimensions{Size: size}
	}
	top := pad + high + gtx.Dp(th.Sp.S3)
	if size.Y-top < gtx.Dp(32) {
		return layout.Dimensions{Size: size}
	}
	defer op.Offset(image.Pt(0, top)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size.X, size.Y-top))
	l.hills.Scrubs = true
	l.hills.Layout(gtx, th, loadInk(th), layers...)
	l.layoutSpan(gtx, e, layers[0])
	return layout.Dimensions{Size: size}
}

func loadInk(th *theme.Theme) color.NRGBA {
	if th.Spec().Look.Engraved {
		return palette.Mix(appkit.PlateInk(th), th.R.Gold, .9)
	}
	return LandInk(th, appkit.PlateInk(th))
}

// layoutSpan says from when to when the land goes, on its ground.
func (l *Load) layoutSpan(gtx layout.Context, e *env.Env, series *model.Series) {
	th, size := e.Th, gtx.Constraints.Max
	far := min(series.Len()-1, appkit.LandscapeSteps-1)
	_, at, ok := series.Back(far)
	if !ok || far < 1 || size.Y < gtx.Dp(72) {
		return
	}
	gtx.Constraints = layout.Exact(size)
	from := int(float32(size.X) * l.hills.From(far))
	inset := layout.Inset{Left: th.Sp.S4, Right: th.Sp.S4, Bottom: th.Sp.S3}
	layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
			return layout.Flex{Spacing: layout.SpaceBetween}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					if from > size.X*3/4 {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: gtx.Metric.PxToDp(from)}.Layout(gtx, kit.Text(th, th.T.Caption, th.R.Fg2, format.Ago(at, e.Now)))
				}),
				layout.Rigid(kit.Text(th, th.T.Caption, th.R.Fg2, i18n.T("now"))),
			)
		})
	})
}

// LoadCard is what land lays out on a card of its own, for a page that scrolls.
func LoadCard(th *theme.Theme, land layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(loadCard))
		gtx.Constraints = layout.Exact(size)
		return appkit.Plate{Ink: appkit.TileInk(th)}.Layout(gtx, th, land)
	}
}

func (l *Load) figure(gtx layout.Context, e *env.Env, part *loadPart, r Reading, key color.NRGBA) layout.Dimensions {
	th := e.Th
	value, share, what := r.Value, r.Share, r.What
	if r.Series != nil {
		now, _, ok := r.Series.Last()
		if back, on := l.hills.Back(); on && back > 0 {
			var at time.Time
			if now, at, ok = r.Series.Back(back); ok && part == &l.parts[0] {
				what += ", " + format.Ago(at, e.Now)
			}
		}
		value = i18n.T("Measuring")
		if ok {
			value = r.Words(part.count.To(gtx, th, now))
			share = now
		}
	}
	filled := part.share.To(gtx, th, float32(max(0, share)))
	return Stack(gtx, th.Sp.S1,
		kit.Text(th, th.T.Section, th.R.Fg, value),
		func(gtx layout.Context) layout.Dimensions {
			if key.A == 0 {
				return kit.Text(th, th.T.Body, th.R.Fg2, what)(gtx)
			}
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(6)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					mark := image.Pt(gtx.Dp(10), gtx.Dp(3))
					paint.FillShape(gtx.Ops, key, clip.Rect{Max: mark}.Op())
					return layout.Dimensions{Size: mark}
				}),
				layout.Flexed(1, kit.Text(th, th.T.Body, th.R.Fg2, what)),
			)
		},
		func(gtx layout.Context) layout.Dimensions {
			if r.Share < 0 {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				ink := th.R.Fg2
				if share > .9 {
					ink = th.R.Amber
				}
				return kit.BladeMeter{Fraction: float64(filled), Ink: ink}.Layout(gtx, th)
			})
		},
	)
}

// LandInk is the colour of land on plane ground that is as it should be.
func LandInk(th *theme.Theme, ground color.NRGBA) color.NRGBA {
	if th.Spec().Look.Engraved {
		return palette.Mix(ground, th.R.Fg, .62)
	}
	return palette.Mix(ground, th.R.Paint(th.Spec().Paint.Progress), .75)
}

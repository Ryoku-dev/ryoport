package fleet

import (
	"image"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// firstSystems are offered by their marks before there is any machine.
var firstSystems = [...]struct{ slug, name string }{
	{"ubuntu", "Ubuntu"}, {"fedora", "Fedora"}, {"debian", "Debian"}, {"windows", "Windows"},
	{"linuxmint", "Linux Mint"}, {"archlinux", "Arch Linux"}, {"nixos", "NixOS"}, {"alpine", "Alpine"},
}

// start is Home before there is anything to show on it: the ways to begin.
type start struct {
	asked   bool
	systems [len(firstSystems)]startPress
	all     kit.Plaque
	ways    [3]startPress
	list    appkit.List
}

type startPress struct {
	appkit.Press
	lift appkit.Glide
}

func (p *startPress) near(gtx layout.Context, e *env.Env) float32 {
	return p.lift.To(gtx, e.Th, map[bool]float32{true: 1}[p.Hovered()])
}

const (
	startWide = unit.Dp(860)
	startHigh = unit.Dp(560)
	// systemLow is one system's mark: the mark, its gap, its name and air.
	systemLow = unit.Dp(84)
)

// ready answers the systems on offer.
func (s *start) ready(gtx layout.Context, e *env.Env) {
	if !s.asked {
		s.asked = true
		e.Ops.LoadCatalog(false) // for the marks
	}
	for i := range s.systems {
		if s.systems[i].Clicked(gtx) {
			e.Nav.Create(firstSystems[i].slug)
			e.Ops.LoadCatalog(false)
		}
	}
}

func (h *Home) layoutStart(gtx layout.Context, e *env.Env) layout.Dimensions {
	s, th, size, gap := &h.start, e.Th, gtx.Constraints.Max, gtx.Dp(10)
	s.ready(gtx, e)
	if s.all.Clicked(gtx) {
		e.Nav.Go(store.PageCreate)
		e.Ops.LoadCatalog(false)
	}
	containers := i18n.T("Those you run with Docker or Podman show here by themselves.")
	if !e.Snap.Host.Containers.Reachable {
		title, body, _ := engineProblem(e.Snap)
		containers = title + ". " + body
	}
	ways := [len(s.ways)]struct {
		icon        *widget.Icon
		title, body string
		run         func()
	}{
		{icons.Dns, i18n.T("Add a server"), i18n.T("Watch and reach a computer over SSH. Its address and your name on it are enough."), func() { e.Nav.Open(env.Draft{Kind: env.DraftServer}) }},
		{icons.Album, i18n.T("Use an ISO you have"), i18n.T("Make a machine from an installer file on this computer."), func() { e.Nav.Open(env.Draft{Kind: env.DraftImport}) }},
		{icons.DeployedCode, i18n.T("Containers"), containers, func() { e.Nav.Go(store.PageContainers) }},
	}
	for i := range ways {
		if s.ways[i].Clicked(gtx) {
			ways[i].run()
		}
	}
	way := func(i int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			size, near := gtx.Constraints.Max, s.ways[i].near(gtx, e)
			common.Faint(gtx, th, near, func(size unit.Dp) layout.Widget { return appkit.Icon(th, ways[i].icon, size, th.R.Fg) })
			return s.ways[i].Layout(gtx, th, ways[i].title, 0, false, false, func(gtx layout.Context) layout.Dimensions {
				layout.NW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return wayWords(gtx, th, ways[i].title, ways[i].body)
				})
				return layout.Dimensions{Size: size}
			})
		}
	}
	if size.X >= gtx.Dp(startWide) && size.Y+e.Under >= gtx.Dp(startHigh) {
		full := image.Pt(size.X, size.Y+e.Under)
		head := gtx
		head.Constraints = layout.Exact(full)
		record := op.Record(gtx.Ops)
		top := h.layoutTop(head, e, 0).Size.Y
		above := record.Stop()
		left := full.X * 61 / 100
		each := (full.Y - top - 2*gap) / len(ways)
		// words that do not fit go to the list below, where a card is as high as its words
		fits := h.systemsHigh(head, e, left) <= full.Y-top-gtx.Dp(env.BarRoom)
		for i := range ways {
			fits = fits && wordsHigh(head, th, full.X-left-gap, ways[i].title, ways[i].body) <= each
		}
		if fits {
			e.Sheet.Own = true
			gtx, size = head, full
			above.Add(gtx.Ops)
			e.Sheet.Column = image.Pt(0, left)
			h.plate(gtx, e, 0, image.Rect(0, top, left, size.Y-gtx.Dp(env.BarRoom)), appkit.Bites{}, func(gtx layout.Context) layout.Dimensions { return h.layoutSystems(gtx, e) })
			for i := range ways {
				y := top + i*(each+gap)
				h.plate(gtx, e, 1+i, image.Rect(left+gap, y, size.X, y+each), appkit.Bites{}, way(i))
			}
			return layout.Dimensions{Size: size}
		}
	}
	card := func(height unit.Dp, w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(height)))
			return appkit.Plate{Ink: appkit.TileInk(th)}.Layout(gtx, th, w)
		}
	}
	systems := unit.Dp(420)
	if size.X < gtx.Dp(560) {
		systems = 660
	}
	wide := size.X - 2*gtx.Dp(th.Sp.S3)
	high := gtx.Metric.PxToDp(h.systemsHigh(gtx, e, wide))
	parts := []layout.Widget{card(max(systems, high), func(gtx layout.Context) layout.Dimensions { return h.layoutSystems(gtx, e) })}
	for i := range ways {
		parts = append(parts, card(cardHigh(gtx, th, wide, ways[i].title, ways[i].body), way(i)))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return h.layoutTop(gtx, e, 0) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return s.list.Layout(gtx, th, len(parts), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S3, Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return h.reveals.Part(gtx, th, i, parts[i])
				})
			})
		}),
	)
}

// wayWords lays a way's title and body out. The cards are drawn and measured
// with it, so their words are never cut.
func wayWords(gtx layout.Context, th *theme.Theme, title, body string) layout.Dimensions {
	return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(330))
		return common.Stack(gtx, th.Sp.S1,
			func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Section, Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, title)
			},
			func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, body)
			})
	})
}

// wordsHigh is how tall a way's words stand in a card wide across.
func wordsHigh(gtx layout.Context, th *theme.Theme, across int, title, body string) int {
	measure := gtx
	measure.Ops = new(op.Ops)
	measure.Constraints = layout.Constraints{Max: image.Pt(across, 1<<20)}
	return wayWords(measure, th, title, body).Size.Y
}

// cardHigh is how tall a way's card stands: 160 dp, or its words when they are taller.
func cardHigh(gtx layout.Context, th *theme.Theme, across int, title, body string) unit.Dp {
	return gtx.Metric.PxToDp(max(gtx.Dp(160), wordsHigh(gtx, th, across, title, body)))
}

// systemsWords lays the systems card's title, sentence and button out, drawn
// and measured by the same code.
func (h *Home) systemsWords(gtx layout.Context, e *env.Env) layout.Dimensions {
	s, th := &h.start, e.Th
	return common.Stack(gtx, th.Sp.S1,
		func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Name, Color: th.R.Fg, MaxLines: 3}.Layout(gtx, th, i18n.T("Make your first machine"))
		},
		func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, i18n.T("A computer inside this one, to try a system or keep work apart. Pick one and Ryoport downloads it and sets it up."))
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				s.all.Kind, s.all.Icon, s.all.Label = kit.PlaqueTonal, icons.Search, i18n.T("See every system")
				return s.all.Layout(gtx, th)
			})
		},
	)
}

// systemsHigh is the least height of the systems card: its words, and the
// marks with room for a name under each.
func (h *Home) systemsHigh(gtx layout.Context, e *env.Env, across int) int {
	pad, gap := gtx.Dp(e.Th.Sp.S5), gtx.Dp(e.Th.Sp.S3)
	measure := gtx.Disabled()
	measure.Ops = new(op.Ops)
	measure.Constraints = layout.Constraints{Max: image.Pt(max(0, across-2*pad), 1<<20)}
	words := h.systemsWords(measure, e).Size.Y
	lines := systemLines(gtx, across-2*pad)
	return words + 3*pad + lines*gtx.Dp(systemLow) + (lines-1)*gap
}

// markColumns is how many systems stand on a line: four, or two where that is
// narrow.
func markColumns(gtx layout.Context, across int) int {
	if across < gtx.Dp(380) {
		return 2
	}
	return 4
}

// systemLines is how many lines of marks there are in that width.
func systemLines(gtx layout.Context, across int) int {
	columns := markColumns(gtx, across)
	return (len(firstSystems) + columns - 1) / columns
}

// layoutSystems is the way to a first machine: the systems people ask for
// most, and all of them behind those.
func (h *Home) layoutSystems(gtx layout.Context, e *env.Env) layout.Dimensions {
	size, pad, gap := gtx.Constraints.Max, gtx.Dp(e.Th.Sp.S5), gtx.Dp(e.Th.Sp.S3)
	offset := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	words := gtx
	words.Constraints = layout.Constraints{Max: image.Pt(size.X-2*pad, size.Y)}
	high := h.systemsWords(words, e).Size.Y + 2*pad
	offset.Pop()
	h.layoutMarks(gtx, e, image.Rect(pad, high, size.X-pad, size.Y-pad), gap, 40)
	return layout.Dimensions{Size: size}
}

// layoutMarks sets out the systems by their marks in area, four to a row where
// that fits.
func (h *Home) layoutMarks(gtx layout.Context, e *env.Env, area image.Rectangle, gap int, high unit.Dp) {
	s, th := &h.start, e.Th
	columns, lines := markColumns(gtx, area.Dx()), systemLines(gtx, area.Dx())
	each := image.Pt((area.Dx()-(columns-1)*gap)/columns, min(gtx.Dp(190), (area.Dy()-(lines-1)*gap)/lines))
	for i, system := range firstSystems {
		one := &s.systems[i]
		bounds := image.Rectangle{Max: each}.Add(area.Min.Add(image.Pt(i%columns*(each.X+gap), i/columns*(each.Y+gap))))
		h.place(gtx, e, 1+i, bounds, func(gtx layout.Context) layout.Dimensions {
			corner, near := th.Spec().Corner.Card, one.near(gtx, e)
			mark := func(size unit.Dp) layout.Widget {
				if e.Logos == nil {
					return layout.Spacer{Width: size, Height: size}.Layout
				}
				return e.Logos.Widget(e.Snap.Catalog.Logos[system.slug], size, system.name, th.R.Fg)
			}
			ink := appkit.TileInk(th)
			if e.Dock.Empty() {
				ink = appkit.PlateInk(th)
			}
			kit.FillPart(gtx, th, image.Rectangle{Max: each}, corner, ink)
			return one.Layout(gtx, th, i18n.Tf("New %s machine", system.name), corner, false, false, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(each)
				layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle, Gap: gtx.Dp(high) / 4}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							defer op.Offset(image.Pt(0, -int(float32(gtx.Dp(4))*near))).Push(gtx.Ops).Pop()
							return mark(high)(gtx)
						}),
						layout.Rigid(kit.Text(th, th.T.Row, th.R.Fg, system.name)))
				})
				return layout.Dimensions{Size: each}
			})
		})
	}
}

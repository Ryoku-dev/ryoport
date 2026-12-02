package activity

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// The big view's widths, in dp of its own pane: full width up to wideMaxWidth,
// History beside the side column from wideColumnsFrom, three summary cards
// in a row from wideBandThreeFrom.
const (
	wideMaxWidth      = 1680
	wideColumnsFrom   = 1100
	wideBandThreeFrom = 960
	wideHistoryShare  = .62

	historyRowHeight  = 38
	historyDayHeight  = 36
	historyTimeWidth  = 44
	historyFlakeSize  = 10
	historyChipHeight = 22
	activeRowHeight   = 32
	activeLimit       = 5
	bandHeaderHeight  = 32
	bandChartHeight   = 72
)

type wideKind uint8

const (
	wideHeader wideKind = iota
	wideBand
	wideSide
	wideHistoryHead
	wideHistoryRow
)

// wideBlock is one item of the big view's list. History is a head block,
// which in two columns stands beside the side column, then one block per
// row, so the list only lays out the rows on screen.
type wideBlock struct {
	kind  wideKind
	index int
}

// wideGeometry is the big view's measures for one frame, in pixels.
type wideGeometry struct {
	two         bool
	left, right int
	gap         int
	title       int
	padTop      int
	padBottom   int
	tops        []int // each history entry's top in the card
	card        int   // the history card's height
}

// press is a row or chip that is one button: it lifts under the pointer,
// darkens while pressed, wears the focus ring and shows the hand cursor. A
// settled wash asks for no frame.
type press struct {
	kit.Click
	wash, focus anim.Tween
}

func (p *press) Layout(gtx layout.Context, th *theme.Theme, label string, cut int, selected, lit bool, body layout.Widget) layout.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := p.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		return body(gtx)
	})
	call := macro.Stop()
	bounds := image.Rectangle{Max: dims.Size}
	if selected {
		kit.Fill(gtx, th, bounds, cut, th.R.Select())
	}
	paintWash(gtx, th, &p.wash, bounds, cut, (p.Hovered() || lit) && gtx.Source.Enabled(), p.Pressed())
	call.Add(gtx.Ops)
	p.focus.Ease = anim.EaseChisel
	if gtx.Focused(&p.Click.Clickable) && gtx.Source.Enabled() {
		p.focus.Duration = th.Motion.FocusIn
		p.focus.Set(gtx, 1)
	} else {
		p.focus.Duration = th.Motion.FocusOut
		p.focus.Set(gtx, 0)
	}
	kit.FocusRingAlpha(gtx, th, bounds, cut, p.focus.Value(gtx))
	return dims
}

// paintWash fades the hover wash in and out and lays the press tone while
// pressed.
func paintWash(gtx layout.Context, th *theme.Theme, wash *anim.Tween, bounds image.Rectangle, cut int, hovered, pressed bool) {
	wash.Ease = anim.EaseChisel
	if hovered {
		wash.Duration = th.Motion.HoverIn
		wash.Set(gtx, 1)
	} else {
		wash.Duration = th.Motion.HoverOut
		wash.Set(gtx, 0)
	}
	if pressed {
		kit.Fill(gtx, th, bounds, cut, th.R.Press())
	} else if amount := wash.Value(gtx); amount > 0 {
		kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Hover(), amount))
	}
}

// eventRow is one history row's state: the row opens its resource when it
// has one, the chip filters to it, and a row that opens nothing still lights
// under the pointer so the eye keeps its line.
type eventRow struct {
	open  press
	chip  press
	hover gesture.Hover
	wash  anim.Tween
	lit   bool
}

func (v *View) eventRow(event model.Event) *eventRow {
	row := v.eventRows[event]
	if row == nil {
		row = new(eventRow)
		v.eventRows[event] = row
	}
	return row
}

func (v *View) activePress(id model.ID) *press {
	row := v.activeRows[id]
	if row == nil {
		row = new(press)
		v.activeRows[id] = row
	}
	return row
}

// handleWide takes the big view's clicks before the filter is read: a most
// active row or a chip sets the filter, the same row again or Show all
// clears it, and an event row opens its resource.
func (v *View) handleWide(gtx layout.Context, e *env.Env) {
	for _, item := range v.active {
		if row := v.activeRows[item.ID]; row != nil && row.Clicked(gtx) {
			if v.filter == item.ID {
				v.filter = ""
			} else {
				v.filter = item.ID
			}
		}
	}
	if v.showAll.Clicked(gtx) {
		v.filter = ""
	}
	for event, row := range v.eventRows {
		if row.chip.Clicked(gtx) && event.Target != "" {
			v.filter = event.Target
		}
		if row.open.Clicked(gtx) && event.Target != "" && e.Nav != nil {
			e.Nav.Select(event.Target)
		}
	}
}

func (v *View) layoutWide(gtx layout.Context, e *env.Env, labels []string, selected int) layout.Dimensions {
	th := e.Th
	width := min(gtx.Constraints.Max.X, gtx.Dp(wideMaxWidth))
	return activityCenteredPane(gtx, width, func(gtx layout.Context) layout.Dimensions {
		// the right inset keeps cards clear of the scroll rail
		rail := gtx.Dp(th.Sp.S4)
		g := v.measureWide(gtx, th, width, max(0, width-rail))
		var side layout.Dimensions
		var sideCall op.CallOp
		if g.two {
			macro := op.Record(gtx.Ops)
			child := gtx
			child.Constraints = layout.Constraints{Min: image.Pt(g.right, 0), Max: image.Pt(g.right, 1<<24)}
			side = v.layoutSide(child, e, true, g.title)
			sideCall = macro.Stop()
		}
		v.planWide(g, side.Size.Y)
		return v.wideList.Layout(gtx, th, len(v.blocks), func(gtx layout.Context, index int) layout.Dimensions {
			block := v.blocks[index]
			inset := layout.Inset{Right: th.Sp.S4}
			if block.kind == wideHeader || block.kind == wideBand || block.kind == wideSide {
				inset.Bottom = th.Sp.S5
			}
			return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				switch block.kind {
				case wideHeader:
					return v.layoutWideHeader(gtx, e, labels, selected)
				case wideBand:
					return v.layoutBand(gtx, e)
				case wideSide:
					return v.layoutSide(gtx, e, false, g.title)
				case wideHistoryHead:
					return v.layoutHistoryHead(gtx, e, g, side, sideCall, block.index)
				default:
					return v.layoutHistorySlice(gtx, e, g, block.index, 0)
				}
			})
		})
	})
}

// measureWide works out the columns and the history card's fixed rows. The
// columns part from the page's content width; inner is what is left of it
// beside the scroll rail.
func (v *View) measureWide(gtx layout.Context, th *theme.Theme, content, inner int) wideGeometry {
	g := wideGeometry{
		two:       gtx.Metric.PxToDp(content) >= wideColumnsFrom,
		left:      inner,
		right:     inner,
		gap:       gtx.Dp(th.Sp.S5),
		title:     gtx.Sp(th.T.Title.Line) + gtx.Dp(th.Sp.S2),
		padTop:    gtx.Dp(th.Sp.S1),
		padBottom: gtx.Dp(th.Sp.S2),
	}
	if g.two {
		g.left = int(float32(inner-g.gap) * wideHistoryShare)
		g.right = inner - g.gap - g.left
	}
	entries := v.historyEntries()
	g.tops = v.tops[:0]
	y := g.padTop
	for _, entry := range entries {
		g.tops = append(g.tops, y)
		if entry.kind == itemDay {
			y += gtx.Dp(historyDayHeight)
		} else {
			y += gtx.Dp(historyRowHeight)
		}
	}
	g.tops = append(g.tops, y)
	v.tops = g.tops
	g.card = y + g.padBottom
	return g
}

func (v *View) historyEntries() []activityItem {
	if v.historyStart < 0 {
		return nil
	}
	return v.items[v.historyStart:]
}

// planWide lays out the list's blocks. In two columns the head block takes
// as many history rows as stand beside the side column, so the column never
// leaves a gap in the card below it.
func (v *View) planWide(g wideGeometry, sideHeight int) {
	v.blocks = append(v.blocks[:0], wideBlock{kind: wideHeader}, wideBlock{kind: wideBand})
	if !g.two {
		v.blocks = append(v.blocks, wideBlock{kind: wideSide})
	}
	count := len(g.tops) - 1
	head := 0
	if g.two {
		for head < count && g.title+g.tops[head] < sideHeight {
			head++
		}
	}
	v.blocks = append(v.blocks, wideBlock{kind: wideHistoryHead, index: head})
	for index := head; index < count; index++ {
		v.blocks = append(v.blocks, wideBlock{kind: wideHistoryRow, index: index})
	}
}

func (v *View) layoutWideHeader(gtx layout.Context, e *env.Env, labels []string, selected int) layout.Dimensions {
	th := e.Th
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S4)}.Layout(gtx,
				layout.Flexed(1, kit.Text(th, th.T.Section, th.R.Fg, "Activity")),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.picker.Layout(gtx, th, "", labels, selected)
				}),
			)
		}),
		layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Proof, Color: th.R.Fg2, MaxLines: 2}.Layout(gtx, th, v.proof)
		}),
	)
}

// layoutBand is the summary: the last 14 days, the outcomes and the most
// active resources, three cards in a row, or two with Most active below.
func (v *View) layoutBand(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	gap := gtx.Dp(th.Sp.S4)
	inset := 2 * gtx.Dp(th.Sp.S4)
	full := gtx.Constraints.Max.X
	if gtx.Metric.PxToDp(full) >= wideBandThreeFrom {
		cell := max(0, (full-2*gap)/3)
		outcome, outcomeCall := recordCard(gtx, th, cell, func(gtx layout.Context) layout.Dimensions { return v.layoutOutcomes(gtx, e) })
		active, activeCall := recordCard(gtx, th, cell, func(gtx layout.Context) layout.Dimensions { return v.layoutActive(gtx, e) })
		height := max(outcome.Y, active.Y)
		chart, chartCall := recordCard(gtx, th, cell, func(gtx layout.Context) layout.Dimensions { return v.layoutDays(gtx, e, height-inset) })
		height = max(height, chart.Y)
		placeCard(gtx, th, image.Pt(0, 0), image.Pt(cell, height), chartCall)
		placeCard(gtx, th, image.Pt(cell+gap, 0), image.Pt(cell, height), outcomeCall)
		placeCard(gtx, th, image.Pt(2*(cell+gap), 0), image.Pt(full-2*(cell+gap), height), activeCall)
		return layout.Dimensions{Size: image.Pt(full, height)}
	}
	cell := max(0, (full-gap)/2)
	outcome, outcomeCall := recordCard(gtx, th, cell, func(gtx layout.Context) layout.Dimensions { return v.layoutOutcomes(gtx, e) })
	chart, chartCall := recordCard(gtx, th, full-cell-gap, func(gtx layout.Context) layout.Dimensions { return v.layoutDays(gtx, e, outcome.Y-inset) })
	top := max(outcome.Y, chart.Y)
	active, activeCall := recordCard(gtx, th, full, func(gtx layout.Context) layout.Dimensions { return v.layoutActive(gtx, e) })
	placeCard(gtx, th, image.Pt(0, 0), image.Pt(full-cell-gap, top), chartCall)
	placeCard(gtx, th, image.Pt(full-cell, 0), image.Pt(cell, top), outcomeCall)
	placeCard(gtx, th, image.Pt(0, top+gap), image.Pt(full, active.Y), activeCall)
	return layout.Dimensions{Size: image.Pt(full, top+gap+active.Y)}
}

// recordCard lays a card's content width wide inside the card inset,
// without its plane, so the cards of a row can share one height.
func recordCard(gtx layout.Context, th *theme.Theme, width int, body layout.Widget) (image.Point, op.CallOp) {
	macro := op.Record(gtx.Ops)
	child := gtx
	child.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
	dims := layout.UniformInset(th.Sp.S4).Layout(child, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return body(gtx)
	})
	return image.Pt(width, dims.Size.Y), macro.Stop()
}

// placeCard lays the card plane at size and the recorded content on it.
func placeCard(gtx layout.Context, th *theme.Theme, at, size image.Point, content op.CallOp) {
	offset := op.Offset(at).Push(gtx.Ops)
	kit.SlabSurface(gtx, th, image.Rectangle{Max: size}, gtx.Dp(th.Cut.Mid), th.R.Slab)
	content.Add(gtx.Ops)
	offset.Pop()
}

// bandHeader is a card's title with an optional figure or action at its
// right, in a fixed row so the cards' bodies start level.
func bandHeader(gtx layout.Context, th *theme.Theme, title string, trailing layout.Widget) layout.Dimensions {
	height := gtx.Dp(bandHeaderHeight)
	child := gtx
	child.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, height))
	// the row's height is the box's, not each child's, so they centre in it
	return layout.Center.Layout(child, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
			layout.Flexed(1, kit.Text(th, th.T.Title, th.R.Fg, title)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if trailing == nil {
					return layout.Dimensions{}
				}
				return trailing(gtx)
			}),
		)
	})
}

// layoutDays is the events per day over the last 14 days with today's count
// as its figure. The chart grows to fill height, the tallest card's content.
func (v *View) layoutDays(gtx layout.Context, e *env.Env, height int) layout.Dimensions {
	th := e.Th
	today := 0
	if len(v.daily) > 0 {
		today = int(v.daily[len(v.daily)-1])
	}
	peak := 0.
	for _, count := range v.daily {
		peak = max(peak, count)
	}
	header := gtx.Dp(bandHeaderHeight) + gtx.Dp(th.Sp.S3)
	labels := gtx.Dp(4) + gtx.Sp(th.T.MonoSm.Line)
	plot := max(gtx.Dp(bandChartHeight), height-header-labels)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return bandHeader(gtx, th, "Last 14 days", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx,
					layout.Rigid(kit.Text(th, th.T.Mono, th.R.Fg, strconv.Itoa(today))),
					layout.Rigid(kit.Text(th, th.T.Caption, th.R.Fg3, "today")),
				)
			})
		}),
		layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.EngravedChart{
				Values: v.daily,
				Min:    0,
				Max:    math.Max(4, peak*1.25),
				Height: unit.Dp(gtx.Metric.PxToDp(plot)),
				Ticks:  []string{"14 days ago", "7 days", "today"},
			}.Layout(gtx, th)
		}),
	)
}

// layoutOutcomes counts the window's events by how they ended, with a meter
// of the share that failed.
func (v *View) layoutOutcomes(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	type line struct {
		level model.EventLevel
		word  string
		count int
	}
	lines := [...]line{
		{model.EventOK, "OK", v.outcome.OK},
		{model.EventInfo, "Info", v.outcome.Info},
		{model.EventWarn, "Warning", v.outcome.Warn},
		{model.EventError, "Failed", v.outcome.Failed},
	}
	children := make([]layout.FlexChild, 0, len(lines)+6)
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return bandHeader(gtx, th, "By outcome", nil) }),
		layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
	)
	for _, item := range lines {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S1, Bottom: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.Flake(gtx, th, appkit.Tone(eventTone(item.level)), 1, historyFlakeSize)
					}),
					layout.Flexed(1, kit.Text(th, th.T.Body, th.R.Fg, item.word)),
					layout.Rigid(kit.Text(th, th.T.MonoSm, th.R.Fg2, strconv.Itoa(item.count))),
				)
			})
		}))
	}
	total := v.outcome.total()
	share := 0.
	caption := "Nothing happened in these 14 days."
	if total > 0 {
		share = float64(v.outcome.Failed) / float64(total)
		caption = strconv.Itoa(int(math.Round(share*100))) + "% of " + plural(total, "event", "events") + " failed"
	}
	children = append(children,
		layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
		layout.Rigid(kit.Text(th, th.T.Caption, th.R.Fg2, caption)),
		layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.BladeMeter{Fraction: share, Ink: th.R.Stone(palette.Failed)}.Layout(gtx, th)
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// layoutActive ranks the busiest resources of the window, whatever the
// filter. A row sets the filter, the chosen row or Show all clears it.
func (v *View) layoutActive(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	var trailing layout.Widget
	if v.filter != "" {
		trailing = func(gtx layout.Context) layout.Dimensions {
			v.showAll.Small = true
			v.showAll.Kind, v.showAll.Icon, v.showAll.Label = kit.PlaqueLine, nil, "Show all"
			return v.showAll.Layout(gtx, th)
		}
	}
	rows := make([]layout.FlexChild, 0, len(v.active)+2)
	rows = append(rows,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return bandHeader(gtx, th, "Most active", trailing) }),
		layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
	)
	if len(v.active) == 0 {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 2}.Layout(gtx, th, "No resource had any activity in these 14 days.")
		}))
	}
	for _, item := range v.active {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.layoutActiveRow(gtx, e, item)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (v *View) layoutActiveRow(gtx layout.Context, e *env.Env, item activeResource) layout.Dimensions {
	th := e.Th
	name, kind := resourceName(e, item.ID)
	chosen := v.filter == item.ID
	ink, quiet := th.R.Fg, th.R.Fg2
	if chosen {
		ink, quiet = appkit.SelectionInks(th)
	}
	label := "Show only " + name
	if chosen {
		label = "Show all resources"
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(activeRowHeight))
	return v.activePress(item.ID).Layout(gtx, th, label, gtx.Dp(appkit.RowCut(th)), chosen, false, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(size)
		return layout.Inset{Left: th.Sp.S2, Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
					layout.Rigid(kindIcon(kind, 16, quiet)),
					layout.Flexed(1, kit.Text(th, th.T.Body, ink, name)),
					layout.Rigid(kit.Text(th, th.T.MonoSm, quiet, strconv.Itoa(item.Count))),
				)
			})
		})
	})
}

// resourceName is a resource's name and kind, or its key when it is gone.
func resourceName(e *env.Env, id model.ID) (string, model.Kind) {
	if e.Snap != nil {
		if resource, ok := e.Snap.Resource(id); ok {
			return resource.Name, resource.Kind
		}
	}
	return id.Key(), id.Kind()
}

func kindIcon(kind model.Kind, size unit.Dp, ink color.NRGBA) layout.Widget {
	icon := common.KindIcon(kind)
	return func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(size)
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		if icon == nil {
			return layout.Dimensions{Size: image.Pt(px, px)}
		}
		return icon.Layout(gtx, ink)
	}
}

// layoutSide is what runs now and what waits on the reader: jobs, things
// that need you and the last hour. Empty sections are left out; with all
// three empty one quiet card says so, level with the history card.
func (v *View) layoutSide(gtx layout.Context, e *env.Env, beside bool, title int) layout.Dimensions {
	th := e.Th
	gtx.Constraints.Min.Y = 0
	if len(v.jobs) == 0 && len(v.alerts) == 0 && len(v.spans) == 0 {
		top := unit.Dp(0)
		if beside {
			top = unit.Dp(gtx.Metric.PxToDp(title))
		}
		return layout.Inset{Top: top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return appkit.Card(gtx, th, th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.Body, Color: th.R.Fg2, MaxLines: 2}.Layout(gtx, th, "Nothing is running or waiting on you.")
				})
			})
		})
	}
	sections := make([]layout.Widget, 0, 3)
	if len(v.jobs) > 0 {
		sections = append(sections, func(gtx layout.Context) layout.Dimensions {
			return sideSection(gtx, th, title, "In progress", func(gtx layout.Context) layout.Dimensions {
				return activityColumn(gtx, len(v.jobs), 0, func(gtx layout.Context, index int) layout.Dimensions {
					return v.layoutJob(gtx, e, v.jobs[index])
				})
			})
		})
	}
	if len(v.alerts) > 0 {
		sections = append(sections, func(gtx layout.Context) layout.Dimensions {
			return sideSection(gtx, th, title, "Needs you", func(gtx layout.Context) layout.Dimensions {
				return activityColumn(gtx, len(v.alerts), 0, func(gtx layout.Context, index int) layout.Dimensions {
					return v.layoutAlert(gtx, e, v.alerts[index])
				})
			})
		})
	}
	if len(v.spans) > 0 {
		sections = append(sections, func(gtx layout.Context) layout.Dimensions {
			return sideSection(gtx, th, title, "Last hour", func(gtx layout.Context) layout.Dimensions {
				return v.layoutTimelineCard(gtx, e)
			})
		})
	}
	return activityColumn(gtx, len(sections), th.Sp.S4, func(gtx layout.Context, index int) layout.Dimensions {
		return sections[index](gtx)
	})
}

// sideSection titles a block in a box as tall as History's title, so the
// first cards of both columns start level.
func sideSection(gtx layout.Context, th *theme.Theme, title int, name string, body layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return titleBox(gtx, th, title, name) }),
		layout.Rigid(body),
	)
}

// titleBox draws a section title in a box exactly height tall.
func titleBox(gtx layout.Context, th *theme.Theme, height int, name string) layout.Dimensions {
	child := gtx
	child.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, height)}
	kit.Text(th, th.T.Title, th.R.Fg, name)(child)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
}

func (v *View) layoutTimelineCard(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	return appkit.Card(gtx, th, th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			labelWidth := min(gtx.Dp(180), gtx.Constraints.Max.X*2/5)
			return activityColumn(gtx, len(v.spans)+1, 0, func(gtx layout.Context, index int) layout.Dimensions {
				if index == 0 {
					return layout.Inset{Left: unit.Dp(gtx.Metric.PxToDp(labelWidth))}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layoutTimelineScale(gtx, th)
					})
				}
				return v.layoutTimelineRowWidth(gtx, e, v.spans[index-1], labelWidth)
			})
		})
	})
}

// layoutHistoryHead is History's title and the top of its card with the
// first rows, beside the side column when there are two columns.
func (v *View) layoutHistoryHead(gtx layout.Context, e *env.Env, g wideGeometry, side layout.Dimensions, sideCall op.CallOp, rows int) layout.Dimensions {
	th := e.Th
	titleBox(withWidth(gtx, g.left), th, g.title, "History")
	height := g.title
	if len(g.tops) <= 1 {
		offset := op.Offset(image.Pt(0, g.title)).Push(gtx.Ops)
		dims := appkit.Card(withWidth(gtx, g.left), th, th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return v.layoutHistoryEmpty(gtx, e)
			})
		})
		offset.Pop()
		height += dims.Size.Y
	} else {
		offset := op.Offset(image.Pt(0, g.title)).Push(gtx.Ops)
		dims := v.layoutHistorySlice(gtx, e, g, -1, rows)
		offset.Pop()
		height += dims.Size.Y
	}
	if g.two {
		offset := op.Offset(image.Pt(g.left+g.gap, 0)).Push(gtx.Ops)
		sideCall.Add(gtx.Ops)
		offset.Pop()
		height = max(height, side.Size.Y)
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
}

func withWidth(gtx layout.Context, width int) layout.Context {
	gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
	return gtx
}

func (v *View) layoutHistoryEmpty(gtx layout.Context, e *env.Env) layout.Dimensions {
	if v.filter != "" {
		return kit.Empty{Icon: icons.History, Title: "Nothing recorded yet", Body: "This resource has no history. Pick another or show all resources."}.Layout(gtx, e.Th)
	}
	return kit.Empty{Icon: icons.History, Title: "No activity yet", Body: "Work on a machine or connect to a server and its history will appear here."}.Layout(gtx, e.Th)
}

// layoutHistorySlice draws part of the history card: the card's plane
// between this part's top and bottom, clipped so the card reads as one, and
// its rows. index -1 is the head part, the card's top padding and the first
// count rows; otherwise it is the one row at index.
func (v *View) layoutHistorySlice(gtx layout.Context, e *env.Env, g wideGeometry, index, count int) layout.Dimensions {
	th := e.Th
	entries := v.historyEntries()
	last := len(g.tops) - 1
	from, to := 0, 0
	first, end := index, index+1
	if index < 0 {
		first, end = 0, count
		to = g.tops[count]
	} else {
		from, to = g.tops[index], g.tops[index+1]
	}
	if end >= last {
		to = g.card
	}
	size := image.Pt(g.left, to-from)
	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	shift := op.Offset(image.Pt(0, -from)).Push(gtx.Ops)
	kit.SlabSurface(gtx, th, image.Rect(0, 0, g.left, g.card), gtx.Dp(th.Cut.Mid), th.R.Slab)
	shift.Pop()
	area.Pop()
	pad := gtx.Dp(th.Sp.S2)
	for entry := first; entry < end; entry++ {
		top := g.tops[entry] - from
		height := g.tops[entry+1] - g.tops[entry]
		offset := op.Offset(image.Pt(pad, top)).Push(gtx.Ops)
		child := gtx
		child.Constraints = layout.Exact(image.Pt(max(0, g.left-2*pad), height))
		item := entries[entry]
		if item.kind == itemDay {
			v.layoutDayHeader(child, th, item.text)
		} else {
			hairline := entry > 0 && entries[entry-1].kind == itemEvent
			group := v.groups[item.index>>16]
			v.layoutHistoryRow(child, e, group.Events[item.index&0xffff], hairline)
		}
		offset.Pop()
	}
	return layout.Dimensions{Size: size}
}

func (v *View) layoutDayHeader(gtx layout.Context, th *theme.Theme, label string) layout.Dimensions {
	return layout.Inset{Left: th.Sp.S2, Bottom: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.SW.Layout(gtx, kit.Text(th, th.T.Group, th.R.Fg3, label))
	})
}

// layoutHistoryRow is one event across the table: its time, its flake, its
// text with the resource chip and the detail right after it.
func (v *View) layoutHistoryRow(gtx layout.Context, e *env.Env, event model.Event, hairline bool) layout.Dimensions {
	th := e.Th
	row := v.eventRow(event)
	size := gtx.Constraints.Max
	cut := gtx.Dp(appkit.RowCut(th))
	if hairline {
		paint.FillShape(gtx.Ops, th.R.Vein, clip.Rect(image.Rect(0, 0, size.X, max(1, gtx.Dp(1)))).Op())
	}

	name, kind := "", model.Kind("")
	opens := false
	if event.Target != "" {
		var resource model.Resource
		resource, opens = e.Snap.Resource(event.Target)
		name, kind = resource.Name, resource.Kind
		if !opens {
			name, kind = event.Target.Key(), event.Target.Kind()
		}
	}
	showChip := event.Target != "" && v.filter != event.Target && !namesSubject(event.Text, name)

	// the chip is laid out first for its width and drawn after the row, a
	// sibling above it, so a press on it never reaches the row as well
	var chipCall op.CallOp
	var chipSize image.Point
	if showChip {
		macro := op.Record(gtx.Ops)
		child := gtx
		child.Constraints = layout.Constraints{Max: image.Pt(size.X/3, gtx.Dp(historyChipHeight))}
		chipSize = row.chip.Layout(child, th, "Show only "+name, gtx.Dp(th.Cut.Small), false, false, func(gtx layout.Context) layout.Dimensions {
			return v.layoutChip(gtx, th, name, kind)
		}).Size
		chipCall = macro.Stop()
	}

	chipX := 0
	body := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(size)
		pad := gtx.Dp(th.Sp.S2)
		x := pad
		center := func(dims layout.Dimensions, call op.CallOp, at int) {
			offset := op.Offset(image.Pt(at, (size.Y-dims.Size.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			offset.Pop()
		}
		place := func(width int, widget layout.Widget) layout.Dimensions {
			macro := op.Record(gtx.Ops)
			child := gtx
			child.Constraints = layout.Constraints{Max: image.Pt(max(0, width), size.Y)}
			dims := widget(child)
			center(dims, macro.Stop(), x)
			return dims
		}
		place(gtx.Dp(historyTimeWidth), kit.Text(th, th.T.MonoSm, th.R.Fg3, event.At.In(e.Now.Location()).Format("15:04")))
		x += gtx.Dp(historyTimeWidth) + gtx.Dp(th.Sp.S2)
		flake := place(size.X, func(gtx layout.Context) layout.Dimensions {
			return kit.Flake(gtx, th, appkit.Tone(eventTone(event.Level)), 1, historyFlakeSize)
		})
		x += flake.Size.X + gtx.Dp(th.Sp.S3)

		room := size.X - pad - x
		gapChip, gapDetail := gtx.Dp(th.Sp.S2), gtx.Dp(th.Sp.S3)
		chip := 0
		if showChip {
			chip = gapChip + chipSize.X
		}
		detailWant := 0
		var detail layout.Dimensions
		var detailCall op.CallOp
		if event.Detail != "" {
			macro := op.Record(gtx.Ops)
			child := gtx
			child.Constraints = layout.Constraints{Max: image.Pt(room*3/10, size.Y)}
			detail = kit.Text(th, th.T.Caption, th.R.Fg3, event.Detail)(child)
			detailCall = macro.Stop()
			detailWant = gapDetail + detail.Size.X
		}
		text := place(room-chip-detailWant, kit.Text(th, th.T.Body, th.R.Fg, event.Text))
		x += text.Size.X
		if showChip {
			chipX = x + gapChip
			x = chipX + chipSize.X
		}
		if event.Detail != "" {
			left := size.X - pad - x - gapDetail
			if left >= detail.Size.X {
				center(detail, detailCall, x+gapDetail)
			} else if left >= gtx.Dp(32) {
				place(left, kit.Text(th, th.T.Caption, th.R.Fg3, event.Detail))
			}
		}
		return layout.Dimensions{Size: size}
	}

	bounds := image.Rectangle{Max: size}
	if opens {
		row.open.Layout(gtx, th, event.Text, cut, false, row.chip.Hovered(), body)
	} else {
		macro := op.Record(gtx.Ops)
		body(gtx)
		call := macro.Stop()
		area := clip.Rect(bounds).Push(gtx.Ops)
		row.hover.Add(gtx.Ops)
		area.Pop()
		row.lit = row.hover.Update(gtx.Source)
		paintWash(gtx, th, &row.wash, bounds, cut, (row.lit || row.chip.Hovered()) && gtx.Source.Enabled(), false)
		call.Add(gtx.Ops)
	}
	if showChip {
		offset := op.Offset(image.Pt(chipX, (size.Y-chipSize.Y)/2)).Push(gtx.Ops)
		chipCall.Add(gtx.Ops)
		offset.Pop()
	}
	return layout.Dimensions{Size: size}
}

// layoutChip is a quiet chip: the resource's kind and name in a hairline.
func (v *View) layoutChip(gtx layout.Context, th *theme.Theme, name string, kind model.Kind) layout.Dimensions {
	height := gtx.Dp(historyChipHeight)
	macro := op.Record(gtx.Ops)
	child := gtx
	child.Constraints.Min = image.Point{}
	dims := layout.Inset{Left: th.Sp.S2, Right: th.Sp.S2}.Layout(child, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx,
			layout.Rigid(kindIcon(kind, 14, th.R.Fg3)),
			layout.Rigid(kit.Text(th, th.T.Caption, th.R.Fg2, name)),
		)
	})
	call := macro.Stop()
	size := image.Pt(dims.Size.X, height)
	kit.Stroke(gtx, th, image.Rectangle{Max: size}, gtx.Dp(th.Cut.Small), max(1, gtx.Dp(1)), th.R.Vein)
	offset := op.Offset(image.Pt(0, (height-dims.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
	return layout.Dimensions{Size: size}
}

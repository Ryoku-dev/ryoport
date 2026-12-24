package fleet

import (
	"image"
	"image/color"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// markRoom is what a mark after a name needs to stay on its line.
const markRoom = unit.Dp(76)

// row is the state of one row, or of a project's title.
type row struct {
	appkit.Press
	box     kit.Click
	buttons map[string]*actButton
	more    kit.IconPlaque
	menuTag appkit.Secondary
	// seen is the frame it was last drawn in.
	seen uint64
}

// drawn starts a row over that was off screen: what the pointer was on when
// it went would count as pointed at until the pointer comes by again.
func (r *row) drawn(e *env.Env) {
	if r.seen+1 < e.Frame {
		*r = row{}
	}
	r.seen = e.Frame
}

// pointed is while the pointer is on the row or on something over it.
func (r *row) pointed(e *env.Env) bool {
	if r.seen+1 < e.Frame {
		return false
	}
	// its area holds all of it: a button that goes leaves a gap in the rest
	near := r.menuTag.Over || r.Hovered() || r.box.Hovered() || r.more.Hovered()
	for _, b := range r.buttons {
		near = near || b.seen+1 >= e.Frame && b.Hovered()
	}
	return near
}

type actButton struct {
	kit.IconPlaque
	tip  appkit.Tip
	seen uint64
}

func (r *row) layout(gtx layout.Context, e *env.Env, t *Table, look shape, line entry) layout.Dimensions {
	id, th := line.r.ID, e.Th
	r.drawn(e)
	for {
		click, ok := r.Click.Update(gtx)
		if !ok {
			break
		}
		t.clicked(gtx, e, id, click.Modifiers, click.NumClicks)
	}
	if r.menu(gtx) {
		e.Nav.Cursor = id
		if len(e.Nav.Marked) > 1 && e.Nav.Marked[id] {
			e.Nav.OpenMenu(acts.Bulk(e, e.Nav.Targets()))
		} else {
			e.Nav.OpenMenu(acts.For(e, id))
		}
	}
	marked, shown := e.Nav.Marked[id], e.Nav.Shows(id)
	selected := marked || shown
	ink, quiet := th.R.Fg, th.R.Fg2
	if selected {
		ink, quiet = appkit.SelectionInks(th)
	}

	r.Listed = !marked
	r.Lead, r.Trail = nil, nil
	list := acts.For(e, id)
	switch {
	case t.Narrow:
	case t.Embedded:
		r.Lead = func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Dp(th.Sp.S3), 0)}
		}
	default:
		r.Lead = r.checkbox(e, id, marked, quiet)
	}
	r.Trail = r.slots(e, list, look.slots, !t.Narrow)
	_, claim, proof, progress, unknown, becoming := common.BecomingWords(e, line.r)
	if !becoming {
		claim, proof = common.StateWords(e, line.r)
	}
	height := rowHeight(th)
	if t.Narrow {
		height = besideHeight
	}
	gtx = full(gtx, height)
	dims := r.Press.Row(gtx, th, line.r.Name+", "+claim, line.first, line.last, selected, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		return layout.W.Layout(exact(gtx, size), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
			name := func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
					layout.Rigid(common.Mark(e, line.r, markSize, ink)),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
							layout.Rigid(kit.Text(th, th.T.Row, ink, line.r.Name)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								// sorted by a column the rows leave their groups
								if t.sort == "" || t.Page == store.PageHome || line.r.Group == "" || gtx.Constraints.Max.X < gtx.Dp(markRoom) {
									return layout.Dimensions{}
								}
								return kit.Text(th, th.T.Caption, quiet, line.r.Group)(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								marks := common.Traits(line.r)
								// a mark that would wrap is left to the page
								if len(marks) == 0 || gtx.Constraints.Max.X < gtx.Dp(markRoom) {
									return layout.Dimensions{}
								}
								return kit.Marks(th, marks)(gtx)
							}),
						)
					}),
				)
			}
			state := func(gtx layout.Context) layout.Dimensions {
				tone := line.r.State.Tone()
				words, style := claim, th.T.Body
				if t.Narrow {
					style = th.T.Caption
				}
				if proof != "" && (t.Narrow && !becoming || tone == model.ToneBad || line.r.State == model.StateOffline) {
					words += ", " + proof
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
					layout.Rigid(common.StateMark(e, line.r)),
					layout.Rigid(kit.Text(th, style, stateInk(e, tone, selected, quiet), words)),
				)
			}
			if t.Narrow {
				return layout.Inset{Left: th.Sp.S3, Right: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
						layout.Rigid(common.Mark(e, line.r, markSize, ink)),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(kit.Text(th, th.T.Row, ink, line.r.Name)),
								layout.Rigid(state),
							)
						}),
					)
				})
			}
			cells := make([]layout.Widget, len(look.columns))
			for i, c := range look.columns {
				cells[i] = func(gtx layout.Context) layout.Dimensions {
					return layoutCell(gtx, e, c.of(e, line.r), c.mono, quiet)
				}
			}
			return t.line(gtx, e, look, name, state, cells)
		})
	})
	if becoming {
		progressLine(gtx, e, dims.Size, progress, unknown)
	}
	// where the keys are, when that is not what is open
	if id == e.Nav.Cursor && !shown && !t.Embedded {
		kit.StrokePart(gtx, th, image.Rectangle{Max: dims.Size}, appkit.RowCorner(th), th.R.Fg3)
	}
	r.menuArea(gtx, dims.Size)
	return dims
}

func stateInk(e *env.Env, tone model.Tone, selected bool, quiet color.NRGBA) color.NRGBA {
	if !selected && (tone == model.ToneAttention || tone == model.ToneBad) {
		return e.Th.R.Stone(appkit.Tone(tone))
	}
	return quiet
}

func exact(gtx layout.Context, size image.Point) layout.Context {
	gtx.Constraints = layout.Exact(size)
	return gtx
}

// layoutProject is a compose project's title: it opens the project and acts
// on all of it.
func (r *row) layoutProject(gtx layout.Context, e *env.Env, t *Table, look shape, g Group) layout.Dimensions {
	th, id := e.Th, model.NewID(model.KindProject, g.Project)
	if r.Clicked(gtx) {
		e.Nav.Select(id)
	}
	if r.menu(gtx) {
		e.Nav.OpenMenu(acts.For(e, id))
	}
	shown := e.Nav.Shows(id)
	ink, quiet := th.R.Fg, th.R.Fg2
	if shown {
		ink, quiet = appkit.SelectionInks(th)
	}
	slots := make([][]string, len(look.slots))
	copy(slots, [][]string{{"stop", "start"}, {"restart"}, {"logs"}})
	r.Trail = r.slots(e, acts.For(e, id), slots, !t.Narrow)
	count, tone := ProjectCount(g.Rows)
	top := gtx.Dp(th.Sp.S2)
	offset := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	gtx = full(gtx, rowHeight(th))
	dims := r.Press.Row(gtx, th, i18n.Tf("Project %s", g.Project), true, true, shown, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
			return layout.Inset{Left: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
					layout.Rigid(appkit.Icon(th, icons.Hub, 16, quiet)),
					layout.Rigid(kit.Text(th, th.T.Title, ink, g.Project)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: th.Sp.S1}.Layout(gtx, kit.Text(th, th.T.Caption, stateInk(e, tone, shown || tone == model.ToneAlive, quiet), count))
					}),
				)
			})
		})
	})
	r.menuArea(gtx, dims.Size)
	offset.Pop()
	dims.Size.Y += top
	return dims
}

// slots are the acts at the end of a row, and the menu with all of them.
func (r *row) slots(e *env.Env, list []env.Act, places [][]string, menu bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Dp(slotWidth), gtx.Constraints.Max.Y)
		room := gtx.Constraints.Max.X
		x := 0
		put := func(w func(gtx layout.Context) layout.Dimensions) {
			offset := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			layout.Center.Layout(exact(gtx, size), w)
			offset.Pop()
			x += size.X
		}
		for _, ids := range places {
			act, ok := slot(list, ids)
			if !ok {
				x += size.X
				continue
			}
			put(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = room
				return r.button(gtx, e, act)
			})
		}
		if menu && len(list) > 0 {
			if r.more.Clicked(gtx) {
				e.Nav.OpenMenu(list)
			}
			put(func(gtx layout.Context) layout.Dimensions {
				r.more.Small, r.more.Kind, r.more.Icon, r.more.Description = true, kit.PlaqueQuiet, icons.MoreHoriz, i18n.T("Everything it can do")
				return r.more.Layout(gtx, e.Th)
			})
		} else if menu {
			x += size.X
		}
		return layout.Dimensions{Size: image.Pt(x, size.Y)}
	}
}

func (r *row) button(gtx layout.Context, e *env.Env, act env.Act) layout.Dimensions {
	if r.buttons == nil {
		r.buttons = make(map[string]*actButton)
	}
	b := r.buttons[act.ID]
	if b == nil {
		b = new(actButton)
		r.buttons[act.ID] = b
	}
	if b.seen+1 < e.Frame {
		*b = actButton{}
	}
	b.seen = e.Frame
	return b.layout(gtx, e, act)
}

// layout draws an act as an icon that says its name, and its reason when it
// cannot run, under the pointer.
func (b *actButton) layout(gtx layout.Context, e *env.Env, act env.Act) layout.Dimensions {
	tip := act.Label
	if act.Off() {
		tip += ": " + act.Why
	} else if b.Clicked(gtx) {
		act.Run()
	}
	b.Small, b.Kind, b.Icon, b.Description = true, kit.PlaqueQuiet, act.Icon, act.Label
	if act.ID == "password" {
		b.Kind = kit.PlaqueTonal
	}
	return b.tip.Layout(gtx, e.Th, e.Frame, e.Nav.Tip(tip), func(gtx layout.Context) layout.Dimensions {
		if act.Off() {
			gtx = gtx.Disabled()
		}
		return b.IconPlaque.Layout(gtx, e.Th)
	})
}

// checkbox chooses a row together with others.
func (r *row) checkbox(e *env.Env, id model.ID, marked bool, quiet color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if r.box.Clicked(gtx) {
			e.Nav.Mark(id)
			e.Nav.Cursor = id
		}
		size := image.Pt(gtx.Dp(leadWidth), gtx.Constraints.Max.Y)
		return r.box.Layout(exact(gtx, size), func(gtx layout.Context) layout.Dimensions {
			semantic.CheckBox.Add(gtx.Ops)
			semantic.SelectedOp(marked).Add(gtx.Ops)
			semantic.LabelOp(i18n.Tf("Choose %s", id.Key())).Add(gtx.Ops)
			pointer.CursorPointer.Add(gtx.Ops)
			return drawBox(gtx, e, size, marked, r.box.Hovered(), quiet)
		})
	}
}

func drawBox(gtx layout.Context, e *env.Env, size image.Point, on, lit bool, quiet color.NRGBA) layout.Dimensions {
	side := gtx.Dp(14)
	at := size.Sub(image.Pt(side, side)).Div(2)
	bounds := image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}
	corner := e.Th.Spec().Corner.RowInner / 4
	switch {
	case on:
		kit.StrokePart(gtx, e.Th, bounds, corner, quiet)
		offset := op.Offset(at).Push(gtx.Ops)
		appkit.Icon(e.Th, icons.Check, 14, quiet)(gtx)
		offset.Pop()
	case lit:
		kit.StrokePart(gtx, e.Th, bounds, corner, e.Th.R.Fg2)
	default:
		kit.StrokePart(gtx, e.Th, bounds, corner, e.Th.R.Vein)
	}
	return layout.Dimensions{Size: size}
}

// menu reports a secondary click on the row. The menu opens on the release: a
// press that opened it would also close it.
func (r *row) menu(gtx layout.Context) bool { return r.menuTag.Asked(gtx) }

func (r *row) menuArea(gtx layout.Context, size image.Point) { r.menuTag.Area(gtx, size) }

// progressLine runs along the bottom of a row that is being made.
func progressLine(gtx layout.Context, e *env.Env, size image.Point, progress float64, unknown bool) {
	height := max(1, gtx.Dp(2))
	track := image.Rect(0, size.Y-height, size.X, size.Y)
	bar := image.Rect(0, track.Min.Y, int(float64(size.X)*max(0, min(1, progress))), track.Max.Y)
	if unknown {
		segment := max(1, size.X/4)
		start := 0
		if e.Focused && !anim.Reduced() {
			start = int(float32(size.X+segment)*anim.Phase(gtx, 4*e.Th.Motion.Field)) - segment
		}
		bar.Min.X, bar.Max.X = start, start+segment
	}
	stack := clip.Rect(track).Push(gtx.Ops)
	kit.FillBlade(gtx, e.Th, bar, e.Th.R.Lapis)
	stack.Pop()
}

package app

import (
	"image"
	"strconv"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
	palettepage "github.com/ryoku-dev/ryoport/ui/pages/palette"
)

const (
	dockWidth     = unit.Dp(460)
	dockHeight    = palettepage.BarHeight
	paletteWidth  = unit.Dp(640)
	paletteHeight = unit.Dp(560)
)

// dock is the bar at the foot of the page, in a notch of its plate. It is the
// one search: it narrows the list on screen, and finds and runs anything.
// Pressed, it grows into the palette and the plate's edge makes room for it. While rows are chosen it holds what can be done to them,
// and while something is made it fills up with how far that is. On a page made
// of several plates it slides under one of them and is as wide as that, so
// nothing on them is cut.
type dock struct {
	open          anim.Tween
	width, height appkit.Glide
	middle        appkit.Glide
	column        image.Point
	making        appkit.Glide
	press         appkit.Press
	scrim         kit.Click
	bar           acts.Bar
	clear         kit.Plaque
	// whole gives back the list the bar's words narrowed.
	whole kit.IconPlaque
	// tall is how high the open bar stands, and list whether a list shows
	// behind it that must stay in sight.
	tall       appkit.Glide
	high       int
	list       bool
	tray       image.Point
	notice     notice
	rect, rest image.Rectangle
	amount     float32
	shown      bool
}

// Place settles where the bar is in this frame, in the window's pixels, over
// the foot of area, or of the column of it a page keeps for the bar. Pages are
// laid out round it.
func (d *dock) Place(gtx layout.Context, e *env.Env, area image.Rectangle) image.Rectangle {
	d.notice.update(gtx, e, d.press.Hovered())
	motion, target := &e.Th.Spec().Motion, float32(0)
	if e.Nav.Palette {
		target = 1
	}
	if target != d.target() {
		d.open.Duration, d.open.Curve = motion.DialogOut, motion.CurveTint
		if e.Nav.Palette {
			d.open.Duration, d.open.Curve = motion.DialogIn, motion.CurveOpen
		}
	}
	d.open.Set(gtx, target)
	d.amount = d.open.Value(gtx)

	size := image.Pt(min(gtx.Dp(dockWidth), area.Dx()*6/10), gtx.Dp(dockHeight))
	middle := area.Dx() / 2
	if column := d.column; column.Y > column.X && e.Class != env.Compact {
		size.X, middle = column.Y-column.X, (column.X+column.Y)/2
	}
	switch {
	case len(e.Nav.Marked) > 0 && d.tray.X > 0:
		size = d.tray
	case e.Class == env.Compact && !d.notice.showing && !looking(e.Nav):
		size = image.Point{X: size.X}
	case e.Class == env.Compact:
		size.X = area.Dx() - 2*gtx.Dp(e.Th.Sp.S5)
	}
	size.X = int(d.width.To(gtx, e.Th, float32(size.X)))
	size.Y = int(d.height.To(gtx, e.Th, float32(size.Y)))
	middle = int(d.middle.To(gtx, e.Th, float32(middle)))
	x := max(0, min(area.Dx()-size.X, middle-size.X/2)) + area.Min.X
	d.rest = image.Rect(x, area.Max.Y-size.Y, x+size.X, area.Max.Y)
	margin := gtx.Dp(e.Th.Sp.S5)
	full := image.Pt(min(gtx.Dp(paletteWidth), area.Dx()-2*margin), min(int(d.tall.To(gtx, e.Th, float32(min(d.high, gtx.Dp(paletteHeight))))), area.Dy()-2*margin))
	mix := func(from, to int) int { return from + int(float32(to-from)*d.amount) }
	size = image.Pt(mix(size.X, full.X), mix(size.Y, full.Y))
	x = area.Min.X + max(0, min(area.Dx()-size.X, mix(middle, area.Dx()/2)-size.X/2))
	d.rect = image.Rect(x, area.Max.Y-size.Y, x+size.X, area.Max.Y)
	return d.rect
}

// looking is a page to look round on, where the bar shows on a small window
// too. What is open there needs the room itself.
func looking(n *env.Nav) bool {
	return n.Selected == "" && n.Draft.Kind == env.DraftNone && n.Page != store.PageCreate && n.Page != store.PageSettings
}

func (d *dock) target() float32 {
	if d.shown {
		return 1
	}
	return 0
}

func (d *dock) Layout(gtx layout.Context, e *env.Env, p *palettepage.Palette) {
	th, open := e.Th, e.Nav.Palette
	if open && !d.shown {
		p.Open(gtx, e)
		d.high = gtx.Dp(paletteHeight)
	}
	d.shown = open
	if d.press.Clicked(gtx) {
		e.Nav.Find()
		gtx.Execute(op.InvalidateCmd{})
	}
	if d.scrim.Clicked(gtx) && open {
		e.Nav.Palette = false
		gtx.Execute(op.InvalidateCmd{})
	}
	if d.rect.Dy() <= 0 && !open {
		return
	}
	window, macro := gtx.Constraints.Max, op.Record(gtx.Ops)
	shown := min(1, max(0, d.amount))
	if open {
		d.list = e.Nav.Found.All > 0
	}
	shade := .8 * shown
	if d.list {
		shade = 0
	}
	if open {
		pass := pointer.PassOp{}.Push(gtx.Ops)
		d.scrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			paint.FillShape(gtx.Ops, palette.WithAlpha(th.R.Scrim, shade), clip.Rect{Max: window}.Op())
			return layout.Dimensions{Size: window}
		})
		pass.Pop()
	} else if shown > 0 {
		paint.FillShape(gtx.Ops, palette.WithAlpha(th.R.Scrim, shade), clip.Rect{Max: window}.Op())
	}

	spec := th.Spec()
	rest, panel := th.R.Paint(spec.Paint.Search), th.R.Paint(spec.Paint.Dialog)
	offset := op.Offset(d.rect.Min).Push(gtx.Ops)
	bounds := image.Rectangle{Max: d.rect.Size()}
	appkit.FillPart(gtx, th, bounds, spec.Corner.Search, spec.Corner.Dialog, shown, palette.Mix(rest, panel, shown))
	inside := clip.Rect(bounds).Push(gtx.Ops)
	body := gtx
	body.Constraints = layout.Exact(bounds.Size())
	switch {
	case open:
		p.Layout(body, e)
		if d.high != p.High {
			d.high = p.High
			gtx.Execute(op.InvalidateCmd{})
		}
	case len(e.Nav.Marked) > 0:
		d.layoutTray(body, e)
	case e.Class != env.Compact || d.notice.showing || looking(e.Nav):
		d.layoutBar(body, e)
	}
	inside.Pop()
	offset.Pop()
	call := macro.Stop()
	if open || shown > 0 {
		op.Defer(gtx.Ops, call)
		return
	}
	call.Add(gtx.Ops)
}

func (d *dock) layoutBar(gtx layout.Context, e *env.Env) layout.Dimensions {
	th, size := e.Th, gtx.Constraints.Max
	corner := th.Spec().Corner.Search
	words, note, ink := i18n.T("Find, go to, or run something"), "Ctrl K", th.R.Fg2
	found, narrowed := e.Nav.Found, e.Nav.Query != "" && e.Nav.Found.All > 0
	if found.All > 0 {
		words = i18n.Tf("Search %s or anything else", found.What)
	}
	if job, ok := running(e.Snap.Jobs); ok {
		words, note, ink = job.Title+": "+store.PhaseWords(job.Phase), format.Percent(job.Progress), th.R.Fg
		done := clip.Rect(image.Rect(0, 0, int(float32(size.X)*d.making.To(gtx, th, float32(job.Progress))), size.Y)).Push(gtx.Ops)
		kit.FillPart(gtx, th, image.Rectangle{Max: size}, corner, appkit.WorkInk(th))
		done.Pop()
	}
	if narrowed {
		words, note, ink = i18n.Tf("Only “%s”", e.Nav.Query), i18n.Tf("%s of %s", strconv.Itoa(found.Shown), strconv.Itoa(found.All)), th.R.Fg
	}
	if d.notice.showing {
		narrowed = false
		d.notice.light(gtx, e, size, corner)
	}
	inset := layout.Inset{Left: th.Sp.S4, Right: th.Sp.S4}
	hint := i18n.T("? for all keys")
	// the hint shares the line, so it shows only where the words next to it
	// stand whole: the flex keeps its four gaps whether or not the hint is there.
	gap := gtx.Dp(th.Sp.S3)
	free := size.X - 2*gtx.Dp(th.Sp.S4) - 4*gap - gtx.Dp(20) - textWidth(gtx, th, th.T.MonoSm, note)
	brief := note == "Ctrl K" && size.X >= gtx.Dp(400) &&
		free-gap >= textWidth(gtx, th, th.T.Body, words)+textWidth(gtx, th, th.T.Caption, hint)
	dims := d.press.Layout(gtx, th, i18n.T("Find or run anything"), corner, false, false, func(gtx layout.Context) layout.Dimensions {
		if d.notice.showing {
			return layout.Dimensions{Size: size}
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Pt(size.X, 0)
			return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
					layout.Rigid(appkit.Icon(th, icons.Search, 20, th.R.Fg)),
					layout.Flexed(1, kit.Text(th, th.T.Body, ink, words)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !brief {
							return layout.Dimensions{}
						}
						return kit.Text(th, th.T.Caption, th.R.Fg3, hint)(gtx)
					}),
					layout.Rigid(kit.Text(th, th.T.MonoSm, ink, note)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !narrowed {
							return layout.Dimensions{}
						}
						return layout.Dimensions{Size: image.Pt(gtx.Dp(28), 0)}
					}),
				)
			})
		})
	})
	if d.whole.Clicked(gtx) {
		e.Nav.Query = ""
		gtx.Execute(op.InvalidateCmd{})
	}
	if narrowed {
		layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return layout.Inset{Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				d.whole.Small, d.whole.Kind, d.whole.Icon, d.whole.Description = true, kit.PlaqueQuiet, icons.Close, i18n.T("Show the whole list")
				return d.whole.Layout(gtx, th)
			})
		})
	}
	if d.notice.showing {
		// over the bar's own press, so its Undo is not also a press of the bar
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Pt(size.X, 0)
			return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return d.notice.Layout(gtx, e) })
		})
	}
	return dims
}

// running is what is being made now, with a share to show.
func running(jobs []model.Job) (model.Job, bool) {
	for _, job := range jobs {
		if job.State == model.JobRunning && job.Progress > 0 {
			return job, true
		}
	}
	return model.Job{}, false
}

// layoutTray is what can be done to the rows that are chosen. It says how big
// it wants to be, and the bar grows or shrinks to that.
func (d *dock) layoutTray(gtx layout.Context, e *env.Env) {
	th := e.Th
	if d.clear.Clicked(gtx) {
		e.Nav.Marked = nil
		gtx.Execute(op.InvalidateCmd{})
	}
	buttons := []layout.Widget{kit.Text(th, th.T.Row, th.R.Fg, i18n.Tf("%s chosen", strconv.Itoa(len(e.Nav.Marked))))}
	buttons = append(buttons, d.bar.All(e, acts.Bulk(e, e.Nav.Targets()))...)
	buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
		d.clear.Small, d.clear.Kind, d.clear.Icon, d.clear.Label = true, kit.PlaqueQuiet, icons.Close, i18n.T("Clear")
		return d.clear.Layout(gtx, th)
	})
	side, over := gtx.Dp(th.Sp.S4), gtx.Dp(th.Sp.S2)
	room := gtx
	room.Constraints = layout.Constraints{Max: image.Pt(d.room(gtx, e)-2*side, 1<<16)}
	offset := op.Offset(image.Pt(side, over)).Push(gtx.Ops)
	dims := common.Acts(room, th.Sp.S2, buttons...)
	offset.Pop()
	if d.notice.showing {
		said := op.Offset(image.Pt(side, over+dims.Size.Y+over)).Push(gtx.Ops)
		line := gtx
		line.Constraints = layout.Constraints{Max: image.Pt(max(dims.Size.X, gtx.Dp(260)), 1<<16)}
		dims.Size.Y += over + d.notice.Layout(line, e).Size.Y
		dims.Size.X = max(dims.Size.X, gtx.Dp(260))
		said.Pop()
	}
	want := image.Pt(dims.Size.X+2*side, max(gtx.Dp(dockHeight), dims.Size.Y+2*over))
	if want != d.tray {
		d.tray = want
		gtx.Execute(op.InvalidateCmd{})
	}
}

// room is how wide the bar may get, which is measured from its middle.
func (d *dock) room(gtx layout.Context, e *env.Env) int {
	return min(gtx.Dp(880), 2*(d.rect.Min.X+d.rect.Dx()/2-d.edge(gtx, e)))
}

func (d *dock) edge(gtx layout.Context, e *env.Env) int {
	if e.Class == env.Compact {
		return gtx.Dp(e.Th.Sp.S3)
	}
	return railWidth(gtx, e) + gtx.Dp(e.Th.Sp.S5)
}

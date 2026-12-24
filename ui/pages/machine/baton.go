package machine

import (
	"image"
	"strconv"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

const (
	batonHigh  = unit.Dp(72)
	stepsShown = 5
)

// baton is the strip under a machine's screen that says who drives it, and
// the frame round the screen that lights up with each thing an agent does.
type baton struct {
	open       appkit.Glide
	step       anim.Tween
	seen       time.Time
	nudge      anim.Tween
	touch      kit.Click
	give, take kit.Plaque
	window     kit.Plaque
}

// drives reports whether an agent or the person has the running machine.
func drives(resource model.Resource, machine *store.Machine) bool {
	return machine != nil && machine.Control.Holder != control.Nobody && resource.State == model.StateRunning
}

// once runs t from 0 to 1 again.
func once(gtx layout.Context, e *env.Env, t *anim.Tween) {
	motion := &e.Th.Spec().Motion
	*t = anim.Tween{Duration: 3 * motion.EffectsSlow, Curve: motion.CurveTint}
	t.Set(gtx, 0)
	t.Set(gtx, 1)
}

// batonWords is who has control, and what the other side is at.
func batonWords(state control.State, now time.Time) (title, line string) {
	if state.Holder == control.Person {
		switch {
		case state.Agent == "":
			line = i18n.T("Agents can look, and do nothing")
		case state.Shell:
			line = i18n.Tf("%s waits, but still has a shell open in it", state.Agent)
		case !state.Refused.IsZero():
			line = i18n.Tf("%s tried to go on %s, and waits for you", state.Agent, format.Ago(state.Refused, now))
		default:
			line = i18n.Tf("%s can look, and waits until you give it back", state.Agent)
		}
		return i18n.T("You have control"), line
	}
	if state.Ask != "" {
		return i18n.Tf("%s needs you", state.Agent), state.Ask
	}
	line = i18n.T("It has done nothing yet")
	if n := len(state.Steps); n > 0 {
		line = stepWords(state.Steps[n-1]) + ", " + format.Ago(state.Steps[n-1].At, now)
	}
	return i18n.Tf("%s has control", state.Agent), line
}

func stepWords(step control.Step) string {
	switch {
	case step.What == control.Typed:
		if step.Count <= 1 {
			return i18n.Tf("%s 1 character", step.What)
		}
		return i18n.Tf("%s %d characters", step.What, step.Count)
	case step.Count > 1:
		return i18n.Tf("%s %s times", step.What, strconv.Itoa(step.Count))
	}
	return step.What
}

// frame lays screen over the room the strip leaves, with a line round the
// picture in the colour of who drives.
func (b *baton) frame(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine, screen layout.Widget) layout.Dimensions {
	th, size := e.Th, gtx.Constraints.Max
	held, target := drives(resource, machine), float32(0)
	if held {
		target = 1
	}
	open := b.open.To(gtx, th, target)
	high := int(float32(gtx.Dp(batonHigh)) * open)
	room := image.Pt(size.X, max(0, size.Y-high))
	gtx.Constraints = layout.Exact(room)
	screen(gtx)
	if !held {
		return layout.Dimensions{Size: size}
	}
	state := machine.Control
	if last := state.Last; !last.Equal(b.seen) {
		if !b.seen.IsZero() {
			once(gtx, e, &b.step)
		}
		b.seen = last
	}
	tone := appkit.Tone(common.DriverTone(state))
	lit := 1 - b.step.Value(gtx)
	if b.step.Duration == 0 {
		lit = 0
	}
	if shown := e.Snap.Screens[resource.ID.Key()]; shown != nil && shown.Image != nil {
		at, scale := appkit.PictureFit(shown.Image.Rect.Size(), room, true)
		wide := gtx.Dp(2)
		pic := image.Rectangle{Min: at.Round(), Max: at.Add(f32.Pt(float32(shown.Image.Rect.Dx()), float32(shown.Image.Rect.Dy())).Mul(scale)).Round()}
		ink := palette.WithAlpha(th.R.Stone(tone), open*(.6+.4*lit))
		wide += int(float32(gtx.Dp(3)) * lit)
		for _, side := range []image.Rectangle{
			{Min: pic.Min, Max: image.Pt(pic.Max.X, pic.Min.Y+wide)},
			{Min: image.Pt(pic.Min.X, pic.Max.Y-wide), Max: pic.Max},
			{Min: image.Pt(pic.Min.X, pic.Min.Y+wide), Max: image.Pt(pic.Min.X+wide, pic.Max.Y-wide)},
			{Min: image.Pt(pic.Max.X-wide, pic.Min.Y+wide), Max: image.Pt(pic.Max.X, pic.Max.Y-wide)},
		} {
			paint.FillShape(gtx.Ops, ink, clip.Rect(side).Op())
		}
	}
	if state.Holder == control.Agent {
		// a press on a screen one only watches points at the way in
		if b.touch.Clicked(gtx) {
			once(gtx, e, &b.nudge)
		}
		b.touch.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			pointer.CursorNotAllowed.Add(gtx.Ops)
			return layout.Dimensions{Size: room}
		})
	}
	defer op.Offset(image.Pt(0, room.Y)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(size.X, high)}.Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(size.X, gtx.Dp(batonHigh)))
	b.strip(gtx, e, resource, machine, lit)
	return layout.Dimensions{Size: size}
}

func (b *baton) strip(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine, lit float32) {
	th, size, state := e.Th, gtx.Constraints.Max, machine.Control
	for _, one := range []struct {
		button *kit.Plaque
		act    string
	}{{&b.take, "take"}, {&b.give, "give"}, {&b.window, "open"}} {
		if one.button.Clicked(gtx) {
			acts.Run(e, resource.ID, one.act)
		}
	}
	tone := appkit.Tone(common.DriverTone(state))
	paint.FillShape(gtx.Ops, th.R.MineralField(tone), clip.Rect{Max: size}.Op())
	mark, title, line := icons.SmartToy, "", ""
	if state.Holder == control.Person {
		mark = icons.Person
	}
	title, line = batonWords(state, e.Now)
	button := func(p *kit.Plaque, kind kit.PlaqueKind, icon *widget.Icon, label string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			p.Kind, p.Icon, p.Label = kind, icon, label
			return p.Layout(gtx, th)
		})
	}
	var buttons []layout.FlexChild
	if state.Holder == control.Person {
		if size.X > gtx.Dp(620) {
			buttons = append(buttons, button(&b.window, kit.PlaqueTonal, icons.DesktopWindows, i18n.T("Open its window")))
		}
		buttons = append(buttons, button(&b.give, kit.PlaqueGold, icons.SmartToy, i18n.T("Give back")))
	} else {
		buttons = append(buttons, button(&b.take, kit.PlaqueGold, icons.Person, i18n.T("Take control")))
	}
	inset := layout.Inset{Left: th.Sp.S4, Right: th.Sp.S4}
	inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				side := gtx.Dp(40)
				bounds := image.Rect(0, 0, side, side)
				out := bounds.Inset(-int(float32(gtx.Dp(7)) * (1 - lit)))
				if lit > 0 {
					kit.FillPart(gtx, th, out, th.Spec().Corner.Tile, palette.WithAlpha(th.R.Stone(tone), .35*lit))
				}
				kit.FillPart(gtx, th, bounds, th.Spec().Corner.Tile, palette.WithAlpha(th.R.Stone(tone), .2))
				gtx.Constraints = layout.Exact(bounds.Max)
				return layout.Center.Layout(gtx, appkit.Icon(th, mark, 24, th.R.Stone(tone)))
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return common.Stack(gtx, 0, kit.Text(th, th.T.Title, th.R.Fg, title), kit.Text(th, th.T.Body, th.R.Fg2, line))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				if nudged := b.nudge.Value(gtx); b.nudge.Duration > 0 && nudged < 1 {
					// there and back, twice
					swing := (1 - nudged) * float32(4*gtx.Dp(6)) * wave(nudged*2)
					defer op.Offset(image.Pt(int(swing), 0)).Push(gtx.Ops).Pop()
				}
				return layout.Flex{Gap: gtx.Dp(th.Sp.S2), Alignment: layout.Middle}.Layout(gtx, buttons...)
			}),
		)
	})
}

// wave goes from 0 to a quarter, down to minus a quarter and back for each
// whole t.
func wave(t float32) float32 {
	t -= float32(int(t))
	switch {
	case t < .25:
		return t
	case t < .75:
		return .5 - t
	}
	return t - 1
}

// steps are the last things an agent did, newest first.
func steps(e *env.Env, state control.State) layout.Widget {
	if state.Agent == "" || len(state.Steps) == 0 {
		return nil
	}
	th := e.Th
	return common.Aside(th, i18n.Tf("What %s did", state.Agent), func(gtx layout.Context) layout.Dimensions {
		var rows []layout.Widget
		for i := len(state.Steps) - 1; i >= 0 && len(rows) < stepsShown; i-- {
			step := state.Steps[i]
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Baseline, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: th.T.Body, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th, stepWords(step))
					}),
					layout.Rigid(kit.Text(th, th.T.Caption, th.R.Fg2, format.Ago(step.At, e.Now))),
				)
			})
		}
		return common.Stack(gtx, th.Sp.S2, rows...)
	})
}

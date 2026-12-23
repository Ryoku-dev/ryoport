package machine

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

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
)

// front is what the overview keeps: the machine's screen, what it takes, how
// far back it can go and the ways into it.
type front struct {
	stage  common.Stage
	screen common.Screen
	press  appkit.Press
	hint   appkit.Tint
	load   common.Load
	past   past
	ways   []way
}

type way struct {
	appkit.Press
	near appkit.Tint
}

// scene is the overview where the page has room for a stage.
func (v *View) scene(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) common.Scene {
	th := e.Th
	on := resource.State == model.StateRunning || resource.State == model.StatePaused
	scene := common.Scene{Hero: func(gtx layout.Context) layout.Dimensions { return v.layoutScreen(gtx, e, resource, machine) }}
	if on {
		v.net.update(machine, e.Snap.At)
		scene.Ratio = 16. / 9
		if shown := e.Snap.Screens[resource.ID.Key()]; shown != nil && shown.Image != nil && shown.Image.Rect.Dy() > 0 {
			scene.Ratio = float32(shown.Image.Rect.Dx()) / float32(shown.Image.Rect.Dy())
		}
		scene.Foot = func(gtx layout.Context) layout.Dimensions { return v.layoutTaken(gtx, e, resource, machine) }
	}
	scene.Side = []layout.Widget{func(gtx layout.Context) layout.Dimensions { return v.front.past.Layout(gtx, e, resource, machine) }}
	if v.restartNote(gtx, e, resource, machine) != nil {
		scene.Side = append([]layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return common.Stack(gtx, 0, kit.Text(th, th.T.Row, th.R.Fg, "Changes are saved"), kit.Text(th, th.T.Caption, th.R.Fg2, "They need a restart"))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					v.restart.Small, v.restart.Kind, v.restart.Label = true, kit.PlaqueTonal, "Restart now"
					return v.restart.Layout(gtx, th)
				}),
			)
		}}, scene.Side...)
	}
	rest := func(gtx layout.Context) layout.Dimensions {
		var parts []layout.Widget
		if ways := waysInto(machine); on && len(ways) > 0 {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return v.layoutWays(gtx, e, ways) })
		}
		parts = append(parts, asidePart(e, "About", kit.Facts(th, aboutFacts(e, resource, machine))))
		return common.Stack(gtx, th.Sp.S5, parts...)
	}
	scene.Side = append(scene.Side, rest)
	return scene
}

func asidePart(e *env.Env, title string, body layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return common.Stack(gtx, e.Th.Sp.S2, kit.Text(e.Th, e.Th.T.Title, e.Th.R.Fg, title), body)
	}
}

// layoutScreen is all of the machine's screen, which opens it when pressed.
// One that is off shows what it is and starts.
func (v *View) layoutScreen(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	th, size, f := e.Th, gtx.Constraints.Max, &v.front
	if f.press.Clicked(gtx) {
		acts.Main(e, resource.ID)
	}
	near := f.press.Hovered()
	f.screen.Layout(gtx, e, resource, false, true)
	main := mainAct(e, resource)
	if main.ID == "" {
		return layout.Dimensions{Size: size}
	}
	live := e.Snap.Screens[resource.ID.Key()] != nil && resource.State.Tone() != model.ToneIdle
	return f.press.Layout(gtx, th, main.Label+" "+resource.Name, 0, false, false, func(gtx layout.Context) layout.Dimensions {
		shown := f.hint.On(gtx, th, near)
		if !live {
			shown = 1
			layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return layout.UniformInset(th.Sp.S5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					words := kit.Text(th, th.T.Name, th.R.Fg, guestOS(e, machine))
					state, _ := common.StateWords(e, resource)
					return common.Stack(gtx, th.Sp.S1, kit.Text(th, th.T.Body, th.R.Fg2, state), words)
				})
			})
		}
		// what a press does, where the eye is already
		hint := gtx
		hint.Constraints = layout.Exact(size)
		opacity := paint.PushOpacity(gtx.Ops, shown)
		layout.Center.Layout(hint, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			offset := op.Offset(image.Pt(0, int(float32(gtx.Dp(8))*(1-shown)))).Push(gtx.Ops)
			defer offset.Pop()
			return hintPill(gtx, e, main)
		})
		opacity.Pop()
		return layout.Dimensions{Size: size}
	})
}

func mainAct(e *env.Env, resource model.Resource) env.Act {
	for _, act := range acts.For(e, resource.ID) {
		if act.Place == env.AsMain && !act.Off() {
			return act
		}
	}
	return env.Act{}
}

func hintPill(gtx layout.Context, e *env.Env, act env.Act) layout.Dimensions {
	th := e.Th
	record := op.Record(gtx.Ops)
	dims := layout.Inset{Top: th.Sp.S3, Bottom: th.Sp.S3, Left: th.Sp.S4, Right: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
			layout.Rigid(appkit.Icon(th, act.Icon, 22, th.R.Fg)), layout.Rigid(kit.Text(th, th.T.Title, th.R.Fg, act.Label)))
	})
	call := record.Stop()
	kit.FillPart(gtx, th, image.Rectangle{Max: dims.Size}, th.Spec().Corner.Search, palette.Mix(appkit.PlateInk(th), th.R.Field, .9))
	call.Add(gtx.Ops)
	return dims
}

// layoutTaken is what the running machine takes of this computer.
func (v *View) layoutTaken(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	cpu, mem := e.Snap.Series(resource.ID, model.MetricCPU), e.Snap.Series(resource.ID, model.MetricMem)
	memory, disk := format.ParseSize(machine.RAM), format.ParseSize(machine.Disk)
	readings := []common.Reading{{What: "processor", Series: cpu, Words: format.Percent}}
	if cpu == nil {
		readings[0].Value = "Measuring"
	}
	if mem != nil && memory > 0 {
		readings = append(readings, common.Reading{What: "of " + format.Bytes(memory) + " memory", Series: mem, Words: func(share float64) string {
			return format.Bytes(int64(share * float64(memory)))
		}})
	}
	if disk > 0 {
		readings = append(readings, common.Reading{What: "of " + format.Bytes(disk) + " disk", Value: format.Bytes(machine.DiskUsed), Share: float64(machine.DiskUsed) / float64(disk)})
	}
	readings = append(readings, common.Reading{What: "in, " + format.Rate(v.net.outbound) + " out", Value: format.Rate(v.net.inbound), Share: -1})
	return v.front.load.Layout(gtx, e, readings, cpu, mem)
}

// layoutWays is every way into the machine. Pressing one copies it.
func (v *View) layoutWays(gtx layout.Context, e *env.Env, ways []wayIn) layout.Dimensions {
	th, f := e.Th, &v.front
	for len(f.ways) < len(ways) {
		f.ways = append(f.ways, way{})
	}
	return asidePart(e, "Ways in", func(gtx layout.Context) layout.Dimensions {
		rows := make([]layout.Widget, len(ways))
		for i, in := range ways {
			row := &f.ways[i]
			if row.Clicked(gtx) {
				e.Nav.Copy(in.value, in.value)
			}
			rows[i] = func(gtx layout.Context) layout.Dimensions {
				near := row.near.On(gtx, th, row.Hovered())
				return row.Layout(gtx, th, "Copy "+in.value, appkit.RowCorner(th), false, false, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 6, Bottom: 6, Left: th.Sp.S2, Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return common.Stack(gtx, 2, kit.Text(th, th.T.Caption, th.R.Fg2, in.title), kit.Text(th, th.T.Mono, th.R.Fg, in.value))
							}),
							layout.Rigid(appkit.Icon(th, icons.ContentCopy, 18, palette.Mix(palette.WithAlpha(th.R.Fg2, .45), th.R.Fg, near))),
						)
					})
				})
			}
		}
		return layout.Inset{Left: -th.Sp.S2, Right: -th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return common.Stack(gtx, 0, rows...) })
	})(gtx)
}

// past is how far back the machine can go: now at the top, and each snapshot
// under it on one line. The line between now and the one under the pointer is
// what going back to it would undo.
type past struct {
	keep, all kit.Plaque
	stops     map[string]*stop
	reach     appkit.Glide
	undone    appkit.Tint
}

type stop struct {
	back  kit.Plaque
	hover kit.Click
}

const (
	stopHeight = unit.Dp(50)
	stopsMost  = 3
)

func (p *past) Layout(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	th := e.Th
	act, _ := acts.Find(acts.For(e, resource.ID), "snapshot")
	if p.keep.Clicked(gtx) && !act.Off() {
		act.Run()
	}
	if p.all.Clicked(gtx) {
		e.Nav.SetTab(model.KindMachine, tabSnapshots)
	}
	if p.stops == nil {
		p.stops = make(map[string]*stop)
	}
	kept := acts.Snapshots(machine)
	settled := resource.State == model.StateRunning || resource.State == model.StatePaused || resource.State == model.StateStopped
	shown := kept[:min(len(kept), stopsMost)]
	high, mark, left := gtx.Dp(stopHeight), gtx.Dp(10), gtx.Dp(28)
	reach := 0
	row := func(title, detail string, button *kit.Plaque, off bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, high))
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Inset{Left: gtx.Metric.PxToDp(left)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return common.Stack(gtx, 0, kit.Text(th, th.T.Row, th.R.Fg, title), kit.Text(th, th.T.Caption, th.R.Fg2, detail))
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if off {
								gtx = gtx.Disabled()
							}
							button.Small = true
							return button.Layout(gtx, th)
						}),
					)
				})
			})
		}
	}
	p.keep.Kind, p.keep.Label = kit.PlaqueTonal, "Keep this"
	detail := "Nothing kept yet"
	if act.Off() {
		detail = "Not now: " + act.Why
	} else if len(kept) > 0 {
		detail = "Changed since the last one"
	}
	rows := []layout.Widget{row("Now", detail, &p.keep, act.Off())}
	for i, snapshot := range shown {
		s := p.stops[snapshot.Name]
		if s == nil {
			s = new(stop)
			p.stops[snapshot.Name] = s
		}
		if s.back.Clicked(gtx) {
			acts.GoBack(e, resource, snapshot.Name)
		}
		if s.hover.Hovered() || s.back.Hovered() {
			reach = i + 1
		}
		s.back.Kind, s.back.Label = kit.PlaqueTonal, "Go back"
		line := row(snapshot.Name, snapshotAge(snapshot, e.Now), &s.back, !settled)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions { return s.hover.Layout(gtx, line) })
	}
	undone := p.undone.On(gtx, th, reach > 0)
	if reach == 0 && undone == 0 {
		p.reach = appkit.Glide{}
	}
	if reach > 0 {
		p.reach.To(gtx, th, float32(reach))
	}
	far := p.reach.Value(gtx)
	return common.Stack(gtx, th.Sp.S2,
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, kit.Text(th, th.T.Title, th.R.Fg, "Go back in time")),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(kept) == 0 {
						return layout.Dimensions{}
					}
					p.all.Small, p.all.Kind, p.all.Label = true, kit.PlaqueQuiet, "All "+strconv.Itoa(len(kept))
					return p.all.Layout(gtx, th)
				}),
			)
		},
		func(gtx layout.Context) layout.Dimensions {
			middle := func(i float32) int { return int(i*float32(high)) + high/2 }
			x, thick := mark/2, max(1, gtx.Dp(2))
			bar := func(to float32, ink color.NRGBA) {
				paint.FillShape(gtx.Ops, ink, clip.Rect(image.Rect(x-thick/2, middle(0), x-thick/2+thick, middle(to))).Op())
			}
			bar(float32(len(shown)), th.R.Vein)
			if undone > 0 {
				bar(far, palette.WithAlpha(th.R.Amber, undone))
			}
			for i := range len(shown) + 1 {
				ink := th.R.Fg3
				if i == 0 {
					ink = th.R.Gold
				} else if float32(i) <= far+.1 && undone > 0 {
					ink = palette.Mix(ink, th.R.Amber, undone)
				}
				kit.FillPart(gtx, th, image.Rect(0, middle(float32(i))-mark/2, mark, middle(float32(i))-mark/2+mark), 5, ink)
			}
			return common.Stack(gtx, 0, rows...)
		},
	)
}

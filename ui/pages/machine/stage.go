package machine

import (
	"image"
	"image/color"
	"strconv"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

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

// front is what the overview keeps: the machine's screen, what it takes, how
// far back it can go and the ways into it.
type front struct {
	stage  common.Stage
	screen common.Screen
	baton  baton
	door   common.Door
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
	if drives(resource, machine) {
		scene.More = batonHigh
		if did := steps(e, machine.Control); did != nil {
			scene.Side = append(scene.Side, did)
		}
	}
	scene.Side = append(scene.Side, func(gtx layout.Context) layout.Dimensions { return v.front.past.Layout(gtx, e, resource, machine) })
	if v.restartNote(gtx, e, resource, machine) != nil {
		scene.Side = append([]layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return common.Stack(gtx, 0, kit.Text(th, th.T.Row, th.R.Fg, i18n.T("Changes are saved")), func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: th.T.Caption, Color: th.R.Fg2}.Layout(gtx, th, i18n.T("They need a restart"))
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					v.restart.Small, v.restart.Kind, v.restart.Label = true, kit.PlaqueTonal, i18n.T("Restart now")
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
		parts = append(parts, common.Aside(e.Th, i18n.T("About"), kit.Facts(th, aboutFacts(e, resource, machine))))
		return common.Stack(gtx, th.Sp.S5, parts...)
	}
	scene.Side = append(scene.Side, rest)
	return scene
}

// layoutScreen is all of the machine's screen, which opens it when pressed.
// One that is off shows what it is and starts.
func (v *View) layoutScreen(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	th, f := e.Th, &v.front
	live := e.Snap.Screens[resource.ID.Key()] != nil && resource.State.Tone() != model.ToneIdle
	act, held := acts.MainOf(e, resource.ID), drives(resource, machine)
	switch {
	case held && machine.Control.Holder == control.Agent:
		act = env.Act{} // it can be watched, not touched
	case held:
		act, _ = acts.Find(acts.For(e, resource.ID), "open")
	}
	return f.baton.frame(gtx, e, resource, machine, func(gtx layout.Context) layout.Dimensions {
		f.screen.Layout(gtx, e, resource, false, true)
		return f.door.Layout(gtx, e, resource.Name, act, !live, func(gtx layout.Context) layout.Dimensions {
			if live {
				return layout.Dimensions{}
			}
			return layout.UniformInset(th.Sp.S5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				state, _ := common.StateWords(e, resource)
				if held {
					state = i18n.T("Its screen is blank")
				}
				return common.Stack(gtx, th.Sp.S1, kit.Text(th, th.T.Body, th.R.Fg2, state), kit.Text(th, th.T.Name, th.R.Fg, guestOS(e, machine)))
			})
		})
	})
}

// layoutTaken is what the running machine takes of this computer.
func (v *View) layoutTaken(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	cpu, mem := e.Snap.Series(resource.ID, model.MetricCPU), e.Snap.Series(resource.ID, model.MetricMem)
	memory, disk := format.ParseSize(machine.RAM), format.ParseSize(machine.Disk)
	readings := []common.Reading{{What: i18n.T("processor"), Series: cpu, Words: format.Percent}}
	if cpu == nil {
		readings[0].Value = i18n.T("Measuring")
	}
	if mem != nil && memory > 0 {
		what := i18n.Tf("of %s memory", format.Bytes(memory))
		if machine.RestartToApply {
			what = i18n.T("memory") // it may still run with another size
		}
		readings = append(readings, common.Reading{What: what, Series: mem, Words: func(share float64) string {
			return format.Bytes(int64(share * float64(memory)))
		}})
	}
	if disk > 0 {
		readings = append(readings, common.Reading{What: i18n.Tf("of %s disk", format.Bytes(disk)), Value: format.Bytes(machine.DiskUsed), Share: float64(machine.DiskUsed) / float64(disk)})
	}
	readings = append(readings, common.Reading{What: i18n.Tf("in, %s out", format.Rate(v.net.outbound)), Value: format.Rate(v.net.inbound), Share: -1})
	return v.front.load.Layout(gtx, e, readings, cpu, mem)
}

// layoutWays is every way into the machine. Pressing one copies it.
func (v *View) layoutWays(gtx layout.Context, e *env.Env, ways []wayIn) layout.Dimensions {
	th, f := e.Th, &v.front
	for len(f.ways) < len(ways) {
		f.ways = append(f.ways, way{})
	}
	return common.Aside(e.Th, i18n.T("Ways in"), func(gtx layout.Context) layout.Dimensions {
		rows := make([]layout.Widget, len(ways))
		for i, in := range ways {
			row := &f.ways[i]
			if row.Clicked(gtx) {
				e.Nav.Copy(in.value, in.value)
			}
			rows[i] = func(gtx layout.Context) layout.Dimensions {
				near := row.near.On(gtx, th, row.Hovered())
				return row.Layout(gtx, th, i18n.Tf("Copy %s", in.value), appkit.RowCorner(th), false, false, func(gtx layout.Context) layout.Dimensions {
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
	p.keep.Kind, p.keep.Label = kit.PlaqueTonal, i18n.T("Take one")
	detail := i18n.T("No snapshot yet")
	if resource.State.Tone() == model.ToneBusy {
		detail = i18n.T("Once it has settled")
	} else if act.Off() {
		detail = i18n.Tf("Not now: %s", act.Why)
	} else if len(kept) > 0 {
		detail = i18n.T("Changed since the last one")
	}
	rows := []layout.Widget{row(i18n.T("Now"), detail, &p.keep, act.Off())}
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
		s.back.Kind, s.back.Label = kit.PlaqueTonal, i18n.T("Go back")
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
				layout.Flexed(1, kit.Text(th, th.T.Title, th.R.Fg, i18n.T("Snapshots"))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(kept) == 0 {
						return layout.Dimensions{}
					}
					p.all.Small, p.all.Kind, p.all.Label = true, kit.PlaqueQuiet, i18n.Tf("All %s", strconv.Itoa(len(kept)))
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

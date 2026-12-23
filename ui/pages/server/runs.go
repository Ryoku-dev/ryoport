package server

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

const (
	runWide = unit.Dp(224)
	runHigh = unit.Dp(48)
	runGap  = unit.Dp(4)
	runHead = unit.Dp(34)
)

// runs are the things that run on a server, each a block that opens what can
// be done with it.
type runs struct {
	list   appkit.List
	blocks map[string]*runBlock
	watch  kit.Plaque
}

type runBlock struct {
	appkit.Press
	near appkit.Tint
}

// runSort is one sort of them.
type runSort struct {
	title, count string
	items        []runItem
	// trailing stands beside the title, and none is said where there are none.
	trailing layout.Widget
	none     string
}

type runItem struct {
	name, state, detail string
	icon                *widget.Icon
	press               func()
}

// sorts are what runs on server, by sort, with the services watched last.
func (u *runs) sorts(gtx layout.Context, e *env.Env, server *store.Server) []runSort {
	var out []runSort
	for _, machines := range []bool{false, true} {
		guests := hosted(server, machines)
		if len(guests) == 0 {
			continue
		}
		sort := runSort{title: map[bool]string{false: "Containers", true: "Machines"}[machines], count: running(guests)}
		for _, guest := range guests {
			sort.items = append(sort.items, runItem{name: guest.Name, state: guest.State, detail: guest.Detail, icon: icons.MoreHoriz,
				press: func() { e.Nav.OpenMenu(HostedActs(e, server.Alias, guest)) }})
		}
		out = append(out, sort)
	}
	if len(server.Guests) > 0 {
		sort, up := runSort{title: "Proxmox guests"}, 0
		for _, guest := range server.Guests {
			act := env.Act{ID: "start", Label: "Start", Icon: icons.PlayArrow, Run: func() { e.Ops.PVEAction(server.Alias, guest.Node, guest.Type, guest.VMID, "start") }}
			if strings.EqualFold(guest.Status, "running") {
				up++
				act = env.Act{ID: "stop", Label: "Shut down", Icon: icons.Stop, Run: func() { e.Ops.PVEAction(server.Alias, guest.Node, guest.Type, guest.VMID, "shutdown") }}
			}
			sort.items = append(sort.items, runItem{name: guest.Name, state: guest.Status, detail: format.Bytes(guest.Mem), icon: icons.MoreHoriz, press: func() { e.Nav.OpenMenu([]env.Act{act}) }})
		}
		sort.count = strconv.Itoa(up) + " of " + strconv.Itoa(len(server.Guests)) + " running"
		out = append(out, sort)
	}
	if len(server.Apps) > 0 {
		sort := runSort{title: "Web apps"}
		for _, app := range server.Apps {
			_, host, _ := strings.Cut(app.URL, "://")
			sort.items = append(sort.items, runItem{name: app.Name, state: app.State, detail: strings.TrimSuffix(host, "/"), icon: icons.OpenInNew, press: func() { e.Ops.OpenURL(app.URL) }})
		}
		out = append(out, sort)
	}
	if u.watch.Clicked(gtx) {
		watchService(e, server)
	}
	services := runSort{title: "Services", none: "Watch the ones that matter, and Ryoport says when one fails.", trailing: func(gtx layout.Context) layout.Dimensions {
		u.watch.Small, u.watch.Kind, u.watch.Icon, u.watch.Label = true, kit.PlaqueQuiet, icons.Add, "Watch one"
		return u.watch.Layout(gtx, e.Th)
	}}
	for _, name := range watched(server.Probe) {
		acts := []env.Act{
			{ID: "logs", Label: "Log", Icon: icons.Description, Run: func() { UnitLog(e, server, name) }},
			{ID: "restart", Label: "Restart", Icon: icons.RestartAlt, Run: func() { RestartUnit(e, server, name) }},
		}
		services.items = append(services.items, runItem{name: name, state: server.Probe.Services[name], icon: icons.MoreHoriz, press: func() { e.Nav.OpenMenu(acts) }})
	}
	return append(out, services)
}

// high is the room sorts need when they are wide.
func (u *runs) high(gtx layout.Context, e *env.Env, wide int, sorts []runSort) unit.Dp {
	gap, pad := gtx.Dp(e.Th.Sp.S4), 2*gtx.Dp(e.Th.Sp.S4)
	across := max(1, min(len(sorts), (wide-pad+gap)/(gtx.Dp(runWide)+gap)))
	high := 2 * e.Th.Sp.S4
	for at := 0; at < len(sorts); at += across {
		most := 1
		for _, sort := range sorts[at:min(len(sorts), at+across)] {
			most = max(most, len(sort.items))
		}
		high += runHead + unit.Dp(most)*(runHigh+runGap)
		if at > 0 {
			high += e.Th.Sp.S4
		}
	}
	return high
}

func (u *runs) Layout(gtx layout.Context, e *env.Env, server *store.Server, sorts []runSort) layout.Dimensions {
	th := e.Th
	gtx.Constraints.Min.Y = 0
	// a few sorts share the whole width
	room, gap, n := gtx.Metric.PxToDp(gtx.Constraints.Max.X), th.Sp.S4, unit.Dp(len(sorts))
	return appkit.Columns(gtx, max(runWide, (room-gap*(n-1))/n-1), th.Sp.S4, len(sorts), func(gtx layout.Context, i int) layout.Dimensions {
		sort := sorts[i]
		lines := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(runHead)))
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
					layout.Rigid(kit.Text(th, th.T.Title, th.R.Fg, sort.title)),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return kit.Label{Style: th.T.Caption, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th, sort.count)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if sort.trailing == nil {
							return layout.Dimensions{}
						}
						return sort.trailing(gtx)
					}),
				)
			})
		}}
		for _, item := range sort.items {
			lines = append(lines, func(gtx layout.Context) layout.Dimensions {
				return u.block(gtx, e, server.Alias+"/"+sort.title+"/"+item.name, item)
			})
		}
		if len(sort.items) == 0 {
			lines = append(lines, common.Quiet(th, th.T.Body, sort.none))
		}
		return common.Stack(gtx, runGap, lines...)
	})
}

// block is one of them. What is off is an outline, and what broke has the
// colour of that, as a container's block has on its own page.
func (u *runs) block(gtx layout.Context, e *env.Env, key string, item runItem) layout.Dimensions {
	th := e.Th
	if u.blocks == nil {
		u.blocks = make(map[string]*runBlock)
	}
	b := u.blocks[key]
	if b == nil {
		b = new(runBlock)
		u.blocks[key] = b
	}
	if b.Clicked(gtx) {
		item.press()
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(runHigh))
	gtx.Constraints = layout.Exact(size)
	bounds, corner := image.Rectangle{Max: size}, min(th.Spec().Corner.Tile, 8)
	tone, ink, quiet := serviceStatusTone(item.state), th.R.Fg, th.R.Fg2
	// how long it has been so says more than what it is made of
	what, since, _ := strings.Cut(item.detail, ", ")
	words := displayWord(item.state)
	if tone == model.ToneAlive && since != "" {
		words = displayWord(since)
	}
	if what != "" {
		words += ", " + what
	}
	switch tone {
	case model.ToneBad, model.ToneAttention:
		kit.FillPart(gtx, th, bounds, corner, th.R.MineralField(appkit.Tone(tone)))
		quiet = th.R.Stone(appkit.Tone(tone))
	case model.ToneIdle:
		kit.StrokePart(gtx, th, bounds, corner, th.R.Vein)
		ink = th.R.Fg2
	default:
		kit.FillPart(gtx, th, bounds, corner, th.R.Field)
	}
	near := b.near.On(gtx, th, b.Hovered())
	return b.Layout(gtx, th, item.name+", "+words, corner, false, false, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return kit.Flake(gtx, th, appkit.Tone(tone), 1, 9)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
					return common.Stack(gtx, 0, kit.Text(th, th.T.Row, ink, item.name),
						func(gtx layout.Context) layout.Dimensions {
							return kit.Label{Style: th.T.Caption, Color: quiet, MaxLines: 1}.Layout(gtx, th, words)
						})
				}),
				layout.Rigid(appkit.Icon(th, item.icon, 18, palette.WithAlpha(quiet, .45+.55*near))),
			)
		})
	})
}

// watched are the services Ryoport looks at, without those that failed: they
// stand with the failed units.
func watched(probe *remote.Probe) []string {
	var out []string
	for name := range probe.Services {
		if !slices.ContainsFunc(probe.FailedNames, func(unit string) bool {
			return strings.TrimSuffix(unit, ".service") == strings.TrimSuffix(name, ".service")
		}) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

func watchService(e *env.Env, server *store.Server) {
	e.Nav.AskText(env.Prompt{
		Title: "Watch a service on " + server.Alias, Body: "Ryoport shows its state here, and says so when it fails.", Label: "Service", Placeholder: "nginx", Action: "Watch",
		Check: func(name string) string {
			if name = strings.TrimSpace(name); name == "" || strings.ContainsAny(name, " \t'\"/;|&$") {
				return "Use the name systemctl knows it by, such as nginx."
			}
			return ""
		},
		Run: func(name string) {
			input := inputOf(server)
			if name = strings.TrimSpace(name); !slices.Contains(input.Watch, name) {
				input.Watch = append(input.Watch, name)
				e.Ops.SaveServer(input, server.Alias)
			}
		},
	})
}

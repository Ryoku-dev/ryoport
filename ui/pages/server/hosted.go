package server

import (
	"strconv"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// hostedList is the containers or the libvirt machines a server runs.
type hostedList struct {
	rows    common.Group
	buttons map[string]*hostedButtons
}

type hostedButtons struct {
	log, again kit.IconPlaque
	power      kit.Plaque
}

// hosted are what the server runs of one sort.
func hosted(server *store.Server, machines bool) []remote.Hosted {
	var out []remote.Hosted
	if server.Probe != nil {
		for _, guest := range server.Probe.Guests {
			if (guest.Engine == remote.Libvirt) == machines {
				out = append(out, guest)
			}
		}
	}
	return out
}

// HostedActs are the acts on something a server runs, the likeliest first.
func HostedActs(e *env.Env, alias string, guest remote.Hosted) []env.Act {
	act := func(action string) func() { return func() { e.Ops.HostedAction(alias, guest, action) } }
	stop := "Stop"
	if guest.Engine == remote.Libvirt {
		stop = "Shut down"
	}
	var out []env.Act
	if guest.Up() {
		ask := func(verb, action string) func() {
			return func() {
				e.Nav.Ask(env.Confirm{Title: verb + " " + guest.Name + " on " + alias + "?", Action: verb, Safe: true, Run: act(action)})
			}
		}
		out = append(out,
			env.Act{ID: "restart", Label: "Restart", Icon: icons.RestartAlt, Run: ask("Restart", "restart")},
			env.Act{ID: "stop", Label: stop, Icon: icons.Stop, Run: ask(stop, "stop")},
		)
	} else {
		out = append(out, env.Act{ID: "start", Label: "Start", Icon: icons.PlayArrow, Run: act("start")})
	}
	if command, err := remote.HostedCommand(guest.Engine, guest.Name, "logs"); err == nil {
		follow, _ := remote.HostedCommand(guest.Engine, guest.Name, "follow")
		out = append(out, env.Act{ID: "logs", Label: "Log", Icon: icons.Description, Run: func() { show(e, alias, "Log of "+guest.Name, command, follow) }})
	}
	return out
}

// show runs command on the server and opens a page with its answer alone.
// follow is the command that keeps on reading, for a terminal.
func show(e *env.Env, alias, title, command, follow string) {
	e.Ops.RunOn([]string{alias}, command)
	e.Nav.Open(env.Draft{Kind: env.DraftRun, Targets: alias, Title: title, Seed: command, Follow: follow})
}

func (h *hostedList) Layout(gtx layout.Context, e *env.Env, alias string, guests []remote.Hosted) layout.Dimensions {
	if h.buttons == nil {
		h.buttons = make(map[string]*hostedButtons)
	}
	th := e.Th
	rows := make([]common.Row, len(guests))
	for i, guest := range guests {
		key := alias + "/" + guest.Engine + "/" + guest.Name
		b := h.buttons[key]
		if b == nil {
			b = new(hostedButtons)
			h.buttons[key] = b
		}
		var parts []layout.FlexChild
		var power layout.FlexChild // last, so it stands in one column
		for _, act := range HostedActs(e, alias, guest) {
			if act.ID == "start" || act.ID == "stop" {
				if b.power.Clicked(gtx) {
					act.Run()
				}
				power = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					b.power.Small, b.power.Kind, b.power.Icon, b.power.Label = true, kit.PlaqueTonal, act.Icon, act.Label
					return b.power.Layout(gtx, th)
				})
				continue
			}
			button := &b.log
			if act.ID == "restart" {
				button = &b.again
			}
			if button.Clicked(gtx) {
				act.Run()
			}
			parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				button.Small, button.Kind, button.Icon, button.Description = true, kit.PlaqueQuiet, act.Icon, act.Label+" "+guest.Name
				return button.Layout(gtx, th)
			}))
		}
		rows[i] = stateRow(e, guest.Name, guest.State, guest.Detail, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx, append(parts, power)...)
		})
	}
	return h.rows.Layout(gtx, th, rows...)
}

// running says how many of guests run.
func running(guests []remote.Hosted) string {
	if len(guests) == 0 {
		return ""
	}
	up := 0
	for _, guest := range guests {
		if guest.State == "running" {
			up++
		}
	}
	return strconv.Itoa(up) + " of " + strconv.Itoa(len(guests)) + " running"
}

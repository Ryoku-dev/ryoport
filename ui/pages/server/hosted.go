package server

import (
	"slices"
	"strconv"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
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
func hosted(server *store.Server, kind model.Kind) []store.Hosted {
	return slices.DeleteFunc(store.HostedOn(server), func(h store.Hosted) bool { return h.ID.Kind() != kind })
}

// show runs command on the server and opens a page with its answer alone.
// follow is the command that keeps on reading, for a terminal.
func show(e *env.Env, alias, title, command, follow string) {
	e.Ops.ReadOn(alias, command)
	e.Nav.Open(env.Draft{Kind: env.DraftRun, Targets: alias, Title: title, Seed: command, Follow: follow})
}

func (h *hostedList) Layout(gtx layout.Context, e *env.Env, guests []store.Hosted) layout.Dimensions {
	if h.buttons == nil {
		h.buttons = make(map[string]*hostedButtons)
	}
	th := e.Th
	rows := make([]common.Row, len(guests))
	for i, guest := range guests {
		key := string(guest.ID)
		b := h.buttons[key]
		if b == nil {
			b = new(hostedButtons)
			h.buttons[key] = b
		}
		var parts []layout.FlexChild
		var power []layout.FlexChild // last, so it stands in one column
		for _, act := range acts.For(e, guest.ID) {
			if act.ID == "start" || act.ID == "stop" {
				if b.power.Clicked(gtx) {
					act.Run()
				}
				power = []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					b.power.Small, b.power.Kind, b.power.Icon, b.power.Label = true, kit.PlaqueTonal, act.Icon, act.Label
					return b.power.Layout(gtx, th)
				})}
				continue
			}
			button := map[string]*kit.IconPlaque{"logs": &b.log, "restart": &b.again}[act.ID]
			if button == nil {
				continue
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
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx, append(parts, power...)...)
		})
	}
	return h.rows.Layout(gtx, th, rows...)
}

// running says how many of guests run.
func running(guests []store.Hosted) string {
	if len(guests) == 0 {
		return ""
	}
	up := 0
	for _, guest := range guests {
		if guest.Up() {
			up++
		}
	}
	return i18n.Tf("%s of %s running", strconv.Itoa(up), strconv.Itoa(len(guests)))
}

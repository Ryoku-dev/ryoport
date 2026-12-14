package server

import (
	"fmt"
	"strings"

	appkit "github.com/ryoku-dev/ryoport/ui/kit"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type appsTab struct {
	open  []kit.Plaque
	guest []kit.Plaque

	apps, guests common.Group
}

func (a *appsTab) Layout(gtx layout.Context, e *env.Env, server *store.Server) layout.Dimensions {
	if len(a.open) < len(server.Apps) {
		a.open = append(a.open, make([]kit.Plaque, len(server.Apps)-len(a.open))...)
	}
	if len(a.guest) < len(server.Guests) {
		a.guest = append(a.guest, make([]kit.Plaque, len(server.Guests)-len(a.guest))...)
	}
	for i, app := range server.Apps {
		if a.open[i].Clicked(gtx) {
			e.Ops.OpenURL(app.URL)
		}
	}
	rows := make([]common.Row, len(server.Apps))
	for i, app := range server.Apps {
		rows[i] = appRow(e, app, func(gtx layout.Context) layout.Dimensions {
			a.open[i].Kind, a.open[i].Icon, a.open[i].Label = kit.PlaqueLine, icons.OpenInNew, "Open"
			return a.open[i].Layout(gtx, e.Th)
		})
	}
	children := make([]layout.FlexChild, 0, 4)
	children = append(children, layout.Rigid(common.SectionTitle(e.Th, "Web apps", nil)))
	if len(server.Apps) == 0 {
		children = append(children, layout.Rigid(common.Quiet(e.Th, e.Th.T.Body, "No web apps are configured.")))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.apps.Layout(gtx, e.Th, rows...) }))
	if server.Pve != nil {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: e.Th.Sp.S5}.Layout(gtx, common.SectionTitle(e.Th, "Proxmox guests", nil))
		}))
		if len(server.Guests) == 0 {
			children = append(children, layout.Rigid(common.Quiet(e.Th, e.Th.T.Body, "No Proxmox guests were found.")))
		}
		guests := make([]common.Row, len(server.Guests))
		for i, guest := range server.Guests {
			icon, label, action := icons.PlayArrow, "Start", "start"
			if strings.EqualFold(guest.Status, "running") {
				icon, label, action = icons.Stop, "Stop", "stop"
			}
			if a.guest[i].Clicked(gtx) {
				e.Ops.PVEAction(server.Alias, guest.Node, guest.Type, guest.VMID, action)
			}
			guests[i] = guestRow(e, guest, func(gtx layout.Context) layout.Dimensions {
				a.guest[i].Kind, a.guest[i].Icon, a.guest[i].Label = kit.PlaqueLine, icon, label
				return a.guest[i].Layout(gtx, e.Th)
			})
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.guests.Layout(gtx, e.Th, guests...) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func appRow(e *env.Env, app remote.AppCheck, action layout.Widget) common.Row {
	detail := ""
	if app.Ms > 0 {
		detail = format.Latency(int(app.Ms))
	}
	return stateRow(e, app.Name, app.State, detail, action)
}

func guestRow(e *env.Env, guest remote.Guest, action layout.Widget) common.Row {
	return stateRow(e, guest.Name, guest.Status, fmt.Sprintf("%s, VM %d", format.Bytes(guest.Mem), guest.VMID), action)
}

// stateRow is something a server runs, its state and the action on it.
func stateRow(e *env.Env, name, state, detail string, action layout.Widget) common.Row {
	tone, word := appkit.Tone(serviceStatusTone(state)), displayWord(state)
	control := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S4)}.Layout(gtx,
			layout.Rigid(kit.Claim(e.Th, tone, word)),
			layout.Rigid(action),
		)
	}
	return common.Row{Title: name, Detail: detail, Control: control, Wide: true, Ruled: func(gtx layout.Context) layout.Dimensions {
		proof := word
		if detail != "" {
			proof += ", " + detail
		}
		return layout.Inset{Top: e.Th.Sp.S2, Bottom: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Flake(gtx, e.Th, tone, -1, unit.Dp(10))
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg, name)),
						layout.Rigid(kit.Text(e.Th, e.Th.T.MonoSm, e.Th.R.Fg3, proof)),
					)
				}),
				layout.Rigid(action),
			)
		})
	}}
}

func displayWord(value string) string {
	if value == "" {
		return ""
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

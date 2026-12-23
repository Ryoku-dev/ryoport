package server

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

var serverTabs = [...]string{"Overview", "Access", "Tunnels", "Apps"}

type View struct {
	pane   common.Pane
	header common.Header
	bar    acts.Bar

	auth      authView
	overview  overviewTab
	access    accessTab
	tunnels   tunnelsTab
	apps      appsTab
	serverKey string
}

func New() *View { return &View{} }

func (v *View) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	resource, ok := e.Snap.Resource(e.Nav.Selected)
	server := e.Snap.Servers[resource.ID.Key()]
	if !ok || resource.Kind != model.KindServer || server == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	needsAuth := resource.State == model.StateNeedsAuth || (server.Probe != nil && server.Probe.NeedAuth)
	if v.serverKey != resource.ID.Key() {
		v.serverKey = resource.ID.Key()
		v.auth.password.SetText("")
		v.tunnels.reset()
		v.pane.List.Position = layout.Position{}
	}
	todo := acts.For(e, resource.ID)
	var below layout.Widget
	if needsAuth {
		// The password field is on the page, so the button that leads to it
		// is not.
		todo = slices.DeleteFunc(todo, func(act env.Act) bool { return act.ID == "password" })
		below = func(gtx layout.Context) layout.Dimensions { return v.auth.Layout(gtx, e, server) }
	}
	header := func(gtx layout.Context) layout.Dimensions {
		return v.header.Layout(gtx, e, common.HeaderContent{
			Tone:    headerTone(resource.State, needsAuth),
			Mark:    common.Mark(e, resource, unit.Dp(32), e.Th.R.Fg),
			Name:    resource.Name,
			Outline: -1,
			Proof:   proofSentence(server, e.Snap.Servers, resource.State, resource.Updated, e.Now),
			Note:    server.Notes,
			Acts:    func(gtx layout.Context) layout.Dimensions { return v.bar.Layout(gtx, e, todo) },
			Below:   below,
		})
	}
	selected := v.selectedTab(e)
	body := func(gtx layout.Context) layout.Dimensions {
		switch selected {
		case 1:
			return v.access.Layout(gtx, e, server)
		case 2:
			return v.tunnels.Layout(gtx, e, server)
		case 3:
			return v.apps.Layout(gtx, e, server)
		}
		return v.overview.Layout(gtx, e, resource, server)
	}
	var dims layout.Dimensions
	if scene, ok := v.overview.scene(gtx, e, resource, server); ok && selected == 0 && !needsAuth && v.overview.stage.Fits(gtx) {
		dims = v.overview.stage.Layout(gtx, e, v.pane.Headed(e, header, serverTabs[:], selected), scene)
	} else {
		dims = v.pane.Layout(gtx, e, header, serverTabs[:], selected, body)
	}
	if tab, changed := v.pane.Tab(gtx); changed && tab >= 0 && tab < len(serverTabs) {
		e.Nav.SetTab(model.KindServer, serverTabs[tab])
	}
	return dims
}

func (v *View) selectedTab(e *env.Env) int {
	name := e.Nav.Tab(model.KindServer)
	for i, tab := range serverTabs {
		if name == tab {
			return i
		}
	}
	return 0
}

func headerTone(state model.State, needsAuth bool) model.Tone {
	if needsAuth {
		return model.ToneAttention
	}
	return state.Tone()
}

func proofSentence(server *store.Server, peers map[string]*store.Server, state model.State, updated, now time.Time) []common.Span {
	if server == nil {
		return nil
	}
	var parts []string
	if state == model.StateNeedsAuth || (server.Probe != nil && server.Probe.NeedAuth) {
		if server.Reach != nil && server.Reach.Up {
			line := "Reachable"
			if server.Reach.RTTMs >= 0 {
				line += ", answers in " + format.Latency(server.Reach.RTTMs)
			}
			parts = append(parts, line+".")
		}
		user := server.User
		if user == "" {
			user = "the configured user"
		}
		failed := "Sign-in as " + user + " failed"
		if !updated.IsZero() {
			failed += " " + format.Ago(updated, now)
		}
		parts = append(parts, failed+".")
		return []common.Span{{Text: strings.Join(parts, " ")}}
	}
	if server.Reach != nil && server.Reach.Up {
		line := "Online"
		if server.Probe != nil && server.Probe.OK && server.Probe.UptimeS > 0 {
			line += " for " + format.Duration(time.Duration(server.Probe.UptimeS)*time.Second)
		}
		parts = append(parts, line+".")
		if server.Reach.RTTMs >= 0 {
			parts = append(parts, "Answers in "+format.Latency(server.Reach.RTTMs)+".")
		}
	} else {
		line := "No answer"
		if !server.DownSince.IsZero() {
			line += " for " + format.Duration(now.Sub(server.DownSince))
		}
		parts = append(parts, line+".")
	}
	if server.Probe != nil && server.Probe.FailedUnits > 0 {
		unit := "units"
		if server.Probe.FailedUnits == 1 {
			unit = "unit"
		}
		parts = append(parts, fmt.Sprintf("%d failed %s.", server.Probe.FailedUnits, unit))
	}
	distro := ""
	if server.Probe != nil {
		distro = strings.TrimSpace(server.Probe.Distro)
	}
	peer := sameHostPeer(server, peers)
	switch {
	case distro != "" && peer != "":
		parts = append(parts, distro+" on the same box as "+peer+".")
	case distro != "":
		parts = append(parts, distro+".")
	case peer != "":
		parts = append(parts, "On the same box as "+peer+".")
	}
	return []common.Span{{Text: strings.Join(parts, " ")}}
}

func sameHostPeer(server *store.Server, peers map[string]*store.Server) string {
	if server == nil || strings.TrimSpace(server.HostName) == "" {
		return ""
	}
	aliases := make([]string, 0, len(peers))
	for alias, peer := range peers {
		if peer == nil || peer == server || alias == server.Alias {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(peer.HostName), strings.TrimSpace(server.HostName)) {
			aliases = append(aliases, alias)
		}
	}
	sort.Strings(aliases)
	if len(aliases) == 0 {
		return ""
	}
	return aliases[0]
}

package overview

import (
	"sort"
	"strconv"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// slowestShown is how many of the slowest answering servers the overview
// lists: enough to spot the odd one, not a second list.
const slowestShown = 5

// Servers is the Servers section's work pane while nothing in it is open:
// how many answer, what needs you, the slowest and the unreachable ones,
// and the way to add a server or a console.
type Servers struct {
	list       appkit.List
	addServer  kit.Plaque
	addConsole kit.Plaque
	alerts     alertRows
	rows       map[model.ID]*resourceRow

	needs       []attentionItem
	slowest     []model.Resource
	unreachable []model.Resource
	servers     int
	online      int
	consoles    int
	consolesUp  int
	waiting     int
}

func NewServers() *Servers {
	return &Servers{rows: make(map[model.ID]*resourceRow)}
}

func (s *Servers) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Th == nil || e.Snap == nil || e.Nav == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	s.refresh(e.Snap)
	s.handle(gtx, e)
	return sectionFrame(gtx, e, &s.list, []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return s.layoutHeader(gtx, e) },
		func(gtx layout.Context) layout.Dimensions {
			if len(s.needs) == 0 {
				return layout.Dimensions{}
			}
			return section(gtx, e, "Needs you", func(gtx layout.Context) layout.Dimensions { return s.alerts.Layout(gtx, e, s.needs) })
		},
		func(gtx layout.Context) layout.Dimensions { return s.layoutReach(gtx, e) },
		func(gtx layout.Context) layout.Dimensions {
			return s.layoutList(gtx, e, "Slowest to answer", s.slowest)
		},
		func(gtx layout.Context) layout.Dimensions {
			return s.layoutList(gtx, e, "Not answering", s.unreachable)
		},
	})
}

func (s *Servers) refresh(snapshot *store.Snapshot) {
	s.needs = attention(snapshot, func(id model.ID) bool { return id != "" && store.PageFor(id.Kind()) == store.PageServers })
	s.alerts.prune(s.needs)
	s.slowest, s.unreachable = s.slowest[:0], s.unreachable[:0]
	s.servers, s.online, s.consoles, s.consolesUp, s.waiting = 0, 0, 0, 0, 0
	for _, resource := range snapshot.Resources {
		switch resource.Kind {
		case model.KindServer:
			s.servers++
			switch {
			case runningNow(resource):
				s.online++
				if server := snapshot.Servers[resource.ID.Key()]; server != nil && server.Reach != nil && server.Reach.RTTMs >= 0 {
					s.slowest = append(s.slowest, resource)
				}
			case resource.State == model.StateNeedsAuth:
				s.waiting++
			default:
				s.unreachable = append(s.unreachable, resource)
			}
		case model.KindConsole:
			s.consoles++
			if runningNow(resource) {
				s.consolesUp++
			} else {
				s.unreachable = append(s.unreachable, resource)
			}
		}
	}
	rtt := func(r model.Resource) int { return snapshot.Servers[r.ID.Key()].Reach.RTTMs }
	sort.SliceStable(s.slowest, func(i, j int) bool { return rtt(s.slowest[i]) > rtt(s.slowest[j]) })
	if len(s.slowest) > slowestShown {
		s.slowest = s.slowest[:slowestShown]
	}
	for id := range s.rows {
		if !containsID(s.slowest, id) && !containsID(s.unreachable, id) {
			delete(s.rows, id)
		}
	}
}

func (s *Servers) handle(gtx layout.Context, e *env.Env) {
	if s.addServer.Clicked(gtx) {
		e.Nav.Open(env.Draft{Kind: env.DraftServer})
	}
	if s.addConsole.Clicked(gtx) {
		e.Nav.Open(env.Draft{Kind: env.DraftConsole})
	}
	s.alerts.handle(gtx, e, s.needs)
	for _, list := range [][]model.Resource{s.slowest, s.unreachable} {
		for _, resource := range list {
			if row := s.rows[resource.ID]; row != nil {
				if row.press.Clicked(gtx) {
					e.Nav.Select(resource.ID)
				}
				if row.action.Clicked(gtx) {
					activateResource(e, resource)
				}
			}
		}
	}
}

func (s *Servers) layoutHeader(gtx layout.Context, e *env.Env) layout.Dimensions {
	sentence := "No servers yet."
	switch {
	case s.servers > 0 && s.online == s.servers:
		sentence = "Every server answers."
	case s.servers > 0:
		sentence = countOf(s.online, s.servers, "server") + " answer."
	case s.consoles > 0:
		sentence = countOf(s.consolesUp, s.consoles, "console") + " reachable."
	}
	proof := "Add a server you reach over SSH, or a serial, Telnet, RDP or VNC console."
	if s.servers+s.consoles > 0 {
		proof = "Open one from the list to connect, browse its files or change it."
		if s.servers > 0 && s.consoles > 0 {
			proof = countOf(s.consolesUp, s.consoles, "console") + " reachable. " + proof
		}
	}
	return actHeader(gtx, e, sentence, proof,
		actPlaque(&s.addServer, kit.PlaqueGold, icons.Dns, "Add server"),
		actPlaque(&s.addConsole, kit.PlaqueLine, icons.SettingsEthernet, "Add console"),
	)
}

func (s *Servers) layoutReach(gtx layout.Context, e *env.Env) layout.Dimensions {
	if s.servers+s.consoles == 0 {
		return layout.Dimensions{}
	}
	return section(gtx, e, "Reachability", func(gtx layout.Context) layout.Dimensions {
		return appkit.Card(gtx, e.Th, e.Th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(e.Th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				lines := []struct {
					tone  model.Tone
					count int
					word  string
				}{
					{model.ToneAlive, s.online + s.consolesUp, " answering"},
					{model.ToneAttention, s.waiting, " waiting for a password"},
					{model.StateOffline.Tone(), len(s.unreachable), " not answering"},
				}
				children := make([]layout.FlexChild, 0, len(lines))
				for _, line := range lines {
					if line.count == 0 {
						continue
					}
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return factLine(gtx, e, line.tone, strconv.Itoa(line.count)+line.word)
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		})
	})
}

func (s *Servers) layoutList(gtx layout.Context, e *env.Env, title string, resources []model.Resource) layout.Dimensions {
	if len(resources) == 0 {
		return layout.Dimensions{}
	}
	return section(gtx, e, title, func(gtx layout.Context) layout.Dimensions {
		return flatColumn(gtx, e.Th, len(resources), func(gtx layout.Context, index int) layout.Dimensions {
			resource := resources[index]
			row := s.rows[resource.ID]
			if row == nil {
				row = new(resourceRow)
				s.rows[resource.ID] = row
			}
			return serverRow(gtx, e, resource, row)
		})
	})
}

// serverRow is a server or console with its claim and the latency or the
// reason it does not answer, the row a button that opens it.
func serverRow(gtx layout.Context, e *env.Env, resource model.Resource, row *resourceRow) layout.Dimensions {
	label, icon := common.PrimaryLabel(resource)
	var trailing layout.Widget
	if label != "" {
		trailing = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: e.Th.Sp.S3, Left: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				row.action.Small = true
				row.action.Kind, row.action.Icon, row.action.Label = kit.PlaqueGold, icon, label
				return row.action.Layout(gtx, e.Th)
			})
		}
	}
	claim, proof := common.StateWords(e, resource)
	figure := proof
	if server := e.Snap.Servers[resource.ID.Key()]; server != nil && server.Reach != nil && server.Reach.RTTMs >= 0 {
		figure = format.Latency(server.Reach.RTTMs)
	}
	return row.press.Card(gtx, e.Th, resource.Name, 0, resource.State.Tone(), func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: e.Th.Sp.S3, Bottom: e.Th.Sp.S3, Left: e.Th.Sp.S4, Right: e.Th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			state := kit.Claim(e.Th, appkit.Tone(resource.State.Tone()), claim)
			narrow := gtx.Constraints.Max.X < gtx.Dp(300)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
				layout.Rigid(common.Mark(e, resource, 32, e.Th.R.Fg)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					// beside its button a narrow card has room for the name and the state
					if narrow {
						return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
							layout.Rigid(kit.Text(e.Th, e.Th.T.Title, e.Th.R.Fg, resource.Name)),
							layout.Rigid(state),
						)
					}
					return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.Label{Style: e.Th.T.Title, Color: e.Th.R.Fg, MaxLines: 1}.Layout(gtx, e.Th, resource.Name)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.Label{Style: e.Th.T.MonoSm, Color: e.Th.R.Fg2, MaxLines: 1}.Layout(gtx, e.Th, resource.Detail)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if narrow {
						return layout.Dimensions{}
					}
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.End, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
						layout.Rigid(state),
						layout.Rigid(kit.Text(e.Th, e.Th.T.MonoSm, e.Th.R.Fg3, figure)),
					)
				}),
			)
		})
	}, trailing)
}

package fleet

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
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
	// homeSide is the pane width from which what happened stands beside the
	// table.
	homeSide = unit.Dp(1040)
	// homeNeeds is how many things that need the reader show before the rest
	// fold, so what runs stays in sight.
	homeNeeds = 4
)

// Home is everything in one table: what needs the reader over it, what is
// pinned and what runs first, and what happened last beside it.
type Home struct {
	table  Table
	alerts common.Alerts
	needs  appkit.List
	all    bool
	fold   kit.Plaque
	foot   chosen

	create kit.Plaque
	find   kit.IconPlaque
	events appkit.List
	event  []appkit.Press
	log    kit.Plaque
	starts [3]appkit.Press
}

func NewHome() *Home { return &Home{table: Table{Page: store.PageHome}} }

func (h *Home) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Th == nil || e.Snap == nil || e.Nav == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	th := e.Th
	e.Nav.Rows = h.table.order
	side := th.Sp.S5
	if gtx.Constraints.Max.X < gtx.Dp(560) {
		side = th.Sp.S3
	}
	needs := homeAttention(e)
	return layout.Inset{Top: th.Sp.S3, Right: side, Left: side, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		main := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return h.layoutNeeds(gtx, e, needs) }),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return h.layoutFleet(gtx, e) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return h.foot.Layout(gtx, e, hostLine(e)) }),
			)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return h.layoutHead(gtx, e, len(needs)) }),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if gtx.Constraints.Max.X < gtx.Dp(homeSide) || len(e.Snap.Events) == 0 {
					return main(gtx)
				}
				return layout.Flex{Gap: gtx.Dp(th.Sp.S4)}.Layout(gtx,
					layout.Flexed(1, main),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = gtx.Dp(280)
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return h.layoutRecent(gtx, e)
					}),
				)
			}),
		)
	})
}

// homeAttention is every alert, and every row counted as a problem that no
// alert names, so the number on Home is the number of lines under it.
func homeAttention(e *env.Env) []model.Alert {
	out := common.Attention(e.Snap, nil)
	named := make(map[model.ID]bool, len(out))
	for _, alert := range out {
		named[alert.Target] = true
	}
	for _, r := range e.Snap.Resources {
		if !IsProblem(r) || named[r.ID] {
			continue
		}
		out = append(out, problemAlert(e, r))
	}
	return out
}

// problemAlert says what is wrong with a row as an alert would.
func problemAlert(e *env.Env, r model.Resource) model.Alert {
	claim, proof := common.StateWords(e, r)
	alert := model.Alert{ID: "row:" + string(r.ID), Target: r.ID, Severity: model.SeverityWarn, Title: r.Name + ": " + claim, Body: proof}
	if r.State.Tone() == model.ToneBad {
		alert.Severity = model.SeverityBad
	}
	if r.Kind != model.KindServer {
		return alert
	}
	alert.Body = ""
	server := e.Snap.Servers[r.ID.Key()]
	switch {
	case r.State == model.StateOffline:
		alert.Title = r.Name + " doesn't answer"
		if proof != "" {
			alert.Body = "Silent for " + proof
		}
	case server != nil && server.Probe != nil:
		alert.Body = strings.Join(server.Probe.FailedNames, ", ")
	}
	return alert
}

func (h *Home) layoutHead(gtx layout.Context, e *env.Env, needs int) layout.Dimensions {
	th := e.Th
	if h.create.Clicked(gtx) {
		e.Nav.OpenMenu(acts.New(e, ""))
	}
	if h.find.Clicked(gtx) {
		e.Nav.Palette = true
	}
	return layout.Inset{Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return headline(gtx, e, "Home", homeSentence(e.Snap, needs))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if e.Class == env.Expanded {
					return layout.Dimensions{}
				}
				h.find.Small, h.find.Kind, h.find.Icon, h.find.Description = true, kit.PlaqueTonal, icons.Search, "Find or run"
				return h.find.Layout(gtx, th)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				h.create.Small, h.create.Kind, h.create.Icon, h.create.Label = true, kit.PlaqueGold, icons.Add, "New"
				return h.create.Layout(gtx, th)
			}),
		)
	})
}

// homeSentence is how everything is in one line.
func homeSentence(s *store.Snapshot, needs int) sentence {
	total, up := 0, 0
	for _, r := range s.Resources {
		if r.Kind == model.KindConsole {
			continue
		}
		total++
		if IsUp(r) {
			up++
		}
	}
	out := sentence{}
	if total > 0 {
		out.text = strconv.Itoa(up) + " of " + strconv.Itoa(total) + " up"
	}
	out.need(needs)
	return out
}

func (h *Home) layoutNeeds(gtx layout.Context, e *env.Env, needs []model.Alert) layout.Dimensions {
	th := e.Th
	if len(needs) == 0 {
		return layout.Dimensions{}
	}
	if h.fold.Clicked(gtx) {
		h.all = !h.all
		gtx.Execute(op.InvalidateCmd{})
	}
	limit, shown := homeNeeds, needs
	if e.Class == env.Compact {
		limit = homeNeeds / 2
	}
	if !h.all && len(needs) > limit {
		shown = needs[:limit]
	}
	return layout.Inset{Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		half := gtx.Constraints.Max.Y / 2
		return common.Stack(gtx, th.Sp.S1,
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.Y = half
				return h.needs.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions { return h.alerts.Layout(gtx, e, shown) })
			},
			func(gtx layout.Context) layout.Dimensions {
				if len(needs) <= limit {
					return layout.Dimensions{}
				}
				h.fold.Small, h.fold.Kind, h.fold.Icon, h.fold.Label = true, kit.PlaqueQuiet, icons.ExpandMore, "Show "+strconv.Itoa(len(needs)-limit)+" more"
				if h.all {
					h.fold.Icon, h.fold.Label = icons.ExpandLess, "Show fewer"
				}
				return h.fold.Layout(gtx, th)
			},
		)
	})
}

func (h *Home) layoutFleet(gtx layout.Context, e *env.Env) layout.Dimensions {
	if len(e.Snap.Resources) > 0 {
		return h.table.Layout(gtx, e, homeGroups(e.Snap.Resources))
	}
	e.Nav.Rows = nil
	if !e.Snap.Loaded[store.SourceMachines] {
		return kit.Skeleton{Active: true, Rows: 6}.Layout(gtx, e.Th)
	}
	return h.layoutStart(gtx, e)
}

// homeGroups puts what is pinned first, then what is up by its kind, then
// everything that is not, each by name.
func homeGroups(resources []model.Resource) []Group {
	groups := []Group{{Title: "Pinned"}, {Title: "Machines"}, {Title: "Servers"}, {Title: "Consoles"}, {Title: "Containers"}, {Title: "Not running"}}
	for _, r := range resources {
		at := 5
		switch {
		case r.Pinned:
			at = 0
		case !IsUp(r):
		case r.Kind == model.KindServer:
			at = 2
		case r.Kind == model.KindConsole:
			at = 3
		case r.Kind == model.KindContainer:
			at = 4
		default:
			at = 1
		}
		groups[at].Rows = append(groups[at].Rows, r)
	}
	return tidy(groups)
}

// hostLine is how this computer is, where no sidebar says it.
func hostLine(e *env.Env) string {
	stats := e.Snap.HostStats
	if e.Class == env.Expanded || stats.MemoryTotal == 0 {
		return ""
	}
	line := ""
	if stats.CPUValid {
		line = "Processor " + format.Percent(stats.CPUFraction) + ", "
	}
	line += "memory " + format.Bytes(int64(stats.MemoryUsed)) + " of " + format.Bytes(int64(stats.MemoryTotal))
	if stats.VMDiskTotal > 0 {
		line += ", " + format.Bytes(int64(stats.VMDiskFree)) + " of disk free"
	}
	return line
}

func (h *Home) layoutRecent(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	if h.log.Clicked(gtx) {
		e.Nav.Go(store.PageActivity)
	}
	events := e.Snap.Events[:min(20, len(e.Snap.Events))]
	if len(h.event) < len(events) {
		h.event = make([]appkit.Press, 20)
	}
	return appkit.Sheet(gtx, th,
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S1, Bottom: th.Sp.S1, Left: th.Sp.S3, Right: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, kit.Text(th, th.T.Detail, th.R.Fg2, "Recent")),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						h.log.Small, h.log.Kind, h.log.Label = true, kit.PlaqueQuiet, "All activity"
						return h.log.Layout(gtx, th)
					}),
				)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return h.events.Layout(gtx, th, len(events), func(gtx layout.Context, i int) layout.Dimensions {
				return h.layoutEvent(gtx, e, &h.event[i], events[i], i == 0, i == len(events)-1)
			})
		},
	)
}

func (h *Home) layoutEvent(gtx layout.Context, e *env.Env, press *appkit.Press, event model.Event, first, last bool) layout.Dimensions {
	th := e.Th
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S2, Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Alignment: layout.Baseline, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					ink := th.R.Fg2
					if event.Level == model.EventError {
						ink = th.R.Fg
					}
					return kit.Label{Style: th.T.Body, Color: ink, MaxLines: 2}.Layout(gtx, th, event.Text)
				}),
				layout.Rigid(kit.Text(th, th.T.Caption, th.R.Fg3, format.Ago(event.At, e.Now))),
			)
		})
	}
	if _, ok := e.Snap.Resource(event.Target); !ok {
		return body(gtx)
	}
	if press.Clicked(gtx) {
		e.Nav.Select(event.Target)
	}
	return press.Row(gtx, th, event.Text, first, last, false, body)
}

// layoutStart is what an empty Home offers: the three ways to begin.
func (h *Home) layoutStart(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	ways := [3]struct {
		icon        *widget.Icon
		title, body string
		run         func()
	}{
		{icons.Computer, "Make a virtual machine", "Pick a system from the catalogue. Ryoport downloads it and sets it up.", func() {
			e.Nav.Go(store.PageCreate)
			e.Ops.LoadCatalog(false)
		}},
		{icons.Dns, "Add a server", "Watch and reach a computer over SSH. Its address and your name on it are enough.", func() { e.Nav.Open(env.Draft{Kind: env.DraftServer}) }},
		{icons.Album, "Use an ISO you have", "Make a machine from an installer file on this computer.", func() { e.Nav.Open(env.Draft{Kind: env.DraftImport}) }},
	}
	for i := range ways {
		if h.starts[i].Clicked(gtx) {
			ways[i].run()
		}
	}
	containers := "Containers you run with Docker or Podman show here by themselves."
	if !e.Snap.Host.Containers.Reachable {
		title, body, _ := engineProblem(e.Snap)
		containers = title + ". " + body
	}
	return common.Stack(gtx, th.Sp.S4,
		func(gtx layout.Context) layout.Dimensions {
			return appkit.Columns(gtx, 240, th.Sp.S3, len(ways), func(gtx layout.Context, i int) layout.Dimensions {
				way := ways[i]
				return h.starts[i].Card(gtx, th, way.title, unit.Dp(th.Spec().Corner.Card), model.ToneIdle, func(gtx layout.Context) layout.Dimensions {
					semantic.DescriptionOp(way.body).Add(gtx.Ops)
					return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(132))
						return common.Stack(gtx, th.Sp.S2,
							appkit.Icon(th, way.icon, 32, th.R.Gold),
							kit.Text(th, th.T.Title, th.R.Fg, way.title),
							common.Note(th, th.T.Body, way.body),
						)
					})
				}, nil)
			})
		},
		common.Note(th, th.T.Body, containers),
	)
}

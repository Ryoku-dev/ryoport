package overview

import (
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// sectionMaxWidth keeps a section overview's column readable in a wide pane.
const sectionMaxWidth = 960

// Machines is the Machines section's work pane while no machine is open:
// how many run, the engine and the disk they live on, each running machine
// with its CPU, and the way to make a new one.
type Machines struct {
	list    appkit.List
	create  kit.Plaque
	instant kit.Plaque
	iso     kit.Plaque
	alerts  alertRows
	rows    map[model.ID]*resourceRow
	charts  map[model.ID]*easedChart

	needs   []attentionItem
	running []model.Resource
	total   int
}

func NewMachines() *Machines {
	return &Machines{rows: make(map[model.ID]*resourceRow), charts: make(map[model.ID]*easedChart)}
}

func (m *Machines) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Th == nil || e.Snap == nil || e.Nav == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	m.refresh(e.Snap)
	m.handle(gtx, e)
	blocks := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return m.layoutHeader(gtx, e) },
		func(gtx layout.Context) layout.Dimensions {
			if len(m.needs) == 0 {
				return layout.Dimensions{}
			}
			return section(gtx, e, "Needs you", func(gtx layout.Context) layout.Dimensions { return m.alerts.Layout(gtx, e, m.needs) })
		},
		func(gtx layout.Context) layout.Dimensions { return m.layoutEngine(gtx, e) },
		func(gtx layout.Context) layout.Dimensions { return m.layoutRunning(gtx, e) },
	}
	return sectionFrame(gtx, e, &m.list, blocks)
}

// sectionFrame lays a section overview's blocks in one centred scrolling
// column, spaced as Home is.
func sectionFrame(gtx layout.Context, e *env.Env, list *appkit.List, blocks []layout.Widget) layout.Dimensions {
	return layout.Inset{Top: e.Th.Sp.S5, Bottom: e.Th.Sp.S5, Left: e.Th.Sp.S5, Right: e.Th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		width := min(gtx.Constraints.Max.X, gtx.Dp(sectionMaxWidth))
		return centered(gtx, width, func(gtx layout.Context) layout.Dimensions {
			return list.Layout(gtx, e.Th, len(blocks), func(gtx layout.Context, index int) layout.Dimensions {
				child := gtx
				child.Constraints.Min.Y = 0
				// keep cards clear of the scroll rail
				child.Constraints.Max.X = max(0, gtx.Constraints.Max.X-gtx.Dp(e.Th.Sp.S4))
				child.Constraints.Min.X = min(child.Constraints.Min.X, child.Constraints.Max.X)
				dims := blocks[index](child)
				if dims.Size.Y == 0 || index == len(blocks)-1 {
					return dims
				}
				dims.Size.Y += gtx.Dp(e.Th.Sp.S5)
				return dims
			})
		})
	})
}

func (m *Machines) refresh(snapshot *store.Snapshot) {
	inSection := func(id model.ID) bool { return store.PageFor(id.Kind()) == store.PageMachines && id != "" }
	m.needs = attention(snapshot, inSection)
	for _, alert := range snapshot.Alerts {
		if alert.Target == "" && sectionOfAlert(alert) == store.PageMachines {
			m.needs = append(m.needs, attentionItem{alert: alert, tone: model.ToneAttention})
		}
	}
	m.alerts.prune(m.needs)
	m.running, m.total = m.running[:0], 0
	for _, resource := range snapshot.Resources {
		if !store.PageMachines.Lists(resource.Kind) {
			continue
		}
		m.total++
		if runningNow(resource) {
			m.running = append(m.running, resource)
		}
	}
	for id := range m.rows {
		if !containsID(m.running, id) {
			delete(m.rows, id)
			delete(m.charts, id)
		}
	}
}

func (m *Machines) handle(gtx layout.Context, e *env.Env) {
	if m.create.Clicked(gtx) {
		e.Nav.Go(store.PageCreate)
		if e.Ops != nil {
			e.Ops.LoadCatalog(false)
		}
	}
	if m.instant.Clicked(gtx) {
		e.Nav.Open(env.Draft{Kind: env.DraftInstant})
	}
	if m.iso.Clicked(gtx) {
		e.Nav.Open(env.Draft{Kind: env.DraftImport})
	}
	m.alerts.handle(gtx, e, m.needs)
	for _, resource := range m.running {
		if row := m.rows[resource.ID]; row != nil {
			if row.press.click.Clicked(gtx) {
				e.Nav.Select(resource.ID)
			}
			if row.action.Clicked(gtx) {
				activateResource(e, resource)
			}
		}
	}
}

func (m *Machines) layoutHeader(gtx layout.Context, e *env.Env) layout.Dimensions {
	sentence := "No machines yet."
	switch {
	case len(m.running) == 1:
		sentence = "One machine is running."
	case len(m.running) > 1:
		sentence = strconv.Itoa(len(m.running)) + " machines are running."
	case m.total > 0:
		sentence = "No machine is running."
	}
	proof := "Make one from the catalogue, start an instant cloud machine or import an ISO."
	if m.total > 0 {
		proof = countOf(len(m.running), m.total, "machine") + " running. Open one from the list to start, watch or change it."
	}
	return actHeader(gtx, e, sentence, proof,
		actPlaque(&m.create, kit.PlaqueGold, icons.Add, "New machine"),
		actPlaque(&m.instant, kit.PlaqueLine, icons.Cloud, "Instant machine"),
		actPlaque(&m.iso, kit.PlaqueLine, icons.Upload, "Import an ISO"),
	)
}

// actPlaque sets a plaque up and returns it for actHeader.
func actPlaque(plaque *kit.Plaque, kind kit.PlaqueKind, icon *widget.Icon, label string) *kit.Plaque {
	plaque.Kind, plaque.Icon, plaque.Label = kind, icon, label
	plaque.Small = true
	return plaque
}

// actHeader is an overview's sentence at the big size, its proof, and the
// act row of what can be made here.
func actHeader(gtx layout.Context, e *env.Env, sentence, proof string, acts ...*kit.Plaque) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return common.Sentence(gtx, e.Th, e.Th.T.Sentence, e.Th.R.Fg, []common.Span{{Text: sentence}})
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S2}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: e.Th.T.Proof, Color: e.Th.R.Fg2, MaxLines: 3}.Layout(gtx, e.Th, proof)
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, len(acts))
			for _, act := range acts {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return act.Layout(gtx, e.Th) }))
			}
			return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx, children...)
		}),
	)
}

func (m *Machines) layoutEngine(gtx layout.Context, e *env.Env) layout.Dimensions {
	return section(gtx, e, "Engine and disk", func(gtx layout.Context) layout.Dimensions {
		return appkit.Card(gtx, e.Th, e.Th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(e.Th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return stack(gtx, e.Th.Sp.S3,
					func(gtx layout.Context) layout.Dimensions { return diskMeter(gtx, e, e.Snap.HostStats) },
					func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								line, tone := engineLine(e.Snap)
								return factLine(gtx, e, tone, line)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !e.Snap.Host.Passthrough {
									return layout.Dimensions{}
								}
								line, tone := gpuLine(e.Snap)
								return factLine(gtx, e, tone, line)
							}),
						)
					},
				)
			})
		})
	})
}

func (m *Machines) layoutRunning(gtx layout.Context, e *env.Env) layout.Dimensions {
	return section(gtx, e, "Running", func(gtx layout.Context) layout.Dimensions {
		if len(m.running) == 0 {
			text := "No machine is running. Start one from the list."
			if m.total == 0 {
				text = "Machines you make show here while they run, each with its CPU over the last minutes."
			}
			return quietSlab(gtx, e, text)
		}
		return flatColumn(gtx, len(m.running), func(gtx layout.Context, index int) layout.Dimensions {
			resource := m.running[index]
			row, chart := m.rows[resource.ID], m.charts[resource.ID]
			if row == nil {
				row, chart = new(resourceRow), new(easedChart)
				m.rows[resource.ID], m.charts[resource.ID] = row, chart
			}
			return machineCard(gtx, e, resource, row, chart)
		})
	})
}

// machineCard is a running machine with its CPU chart under its name, the
// whole card a button that opens it.
func machineCard(gtx layout.Context, e *env.Env, resource model.Resource, row *resourceRow, chart *easedChart) layout.Dimensions {
	label, icon := common.PrimaryLabel(resource)
	var trailing layout.Widget
	if label != "" {
		trailing = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: e.Th.Sp.S4, Left: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				row.action.Small = true
				row.action.Kind, row.action.Icon, row.action.Label = kit.PlaqueGold, icon, label
				return row.action.Layout(gtx, e.Th)
			})
		}
	}
	return row.press.Layout(gtx, e.Th, e.Th.Cut.Mid, resource.Name, resource.State.Tone(), 0, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(e.Th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
						layout.Rigid(common.Mark(e, resource, 34, e.Th.R.Fg)),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return kit.Label{Style: e.Th.T.Title, Color: e.Th.R.Fg, MaxLines: 1}.Layout(gtx, e.Th, resource.Name)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return kit.Label{Style: e.Th.T.Caption, Color: e.Th.R.Fg2, MaxLines: 1}.Layout(gtx, e.Th, runningProof(e, resource))
								}),
							)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					series := e.Snap.Series(resource.ID, model.MetricCPU)
					if series == nil || series.Len() < 2 {
						return spark(gtx, e, nil, 1, unit.Dp(40), "CPU appears after the next reading.")
					}
					return chart.Layout(gtx, e.Th, series, kit.EngravedChart{Min: 0, Max: 1, Height: 40})
				}),
			)
		})
	}, trailing)
}

package container

import (
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

var chartTicks = []string{"earlier", "now"}

type overviewTab struct {
	rows  common.Group
	ports []kit.Plaque
	// The chart values are copied out of the snapshot once per snapshot,
	// not once per frame.
	snap     *store.Snapshot
	id       model.ID
	cpu, mem []float64
}

func (o *overviewTab) series(e *env.Env, id model.ID) {
	if o.snap == e.Snap && o.id == id {
		return
	}
	o.snap, o.id, o.cpu, o.mem = e.Snap, id, nil, nil
	if series := e.Snap.Series(id, model.MetricCPU); series != nil {
		o.cpu = series.Values()
	}
	if series := e.Snap.Series(id, model.MetricMem); series != nil {
		o.mem = series.Values()
	}
}

func (o *overviewTab) Layout(gtx layout.Context, e *env.Env, r model.Resource, c *store.Container) layout.Dimensions {
	o.series(e, r.ID)
	ports := c.Ports
	if len(o.ports) < len(ports) {
		o.ports = make([]kit.Plaque, len(ports))
	}
	for i, port := range ports {
		if port.Published() && o.ports[i].Clicked(gtx) {
			e.Ops.OpenContainerPort(r.ID.Key(), port)
		}
	}
	th := e.Th
	load := func(gtx layout.Context) layout.Dimensions {
		return stack(gtx, th.Sp.S5,
			func(gtx layout.Context) layout.Dimensions { return o.layoutCPU(gtx, e, c) },
			func(gtx layout.Context) layout.Dimensions { return o.layoutMemory(gtx, e, c) },
			section(th, "Traffic", common.Facts(th, trafficFacts(e, r.ID, c))),
		)
	}
	if c.State != "running" && len(o.cpu) < 2 && len(o.mem) < 2 {
		// Nothing was measured, so two empty charts would only take room.
		load = section(th, "Load", func(gtx layout.Context) layout.Dimensions {
			return appkit.Card(gtx, th, th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, "Not running. CPU, memory and traffic show here while it runs.")
				})
			})
		})
	}
	facts := func(gtx layout.Context) layout.Dimensions {
		return stack(gtx, th.Sp.S5,
			section(th, "About", common.Facts(th, aboutFacts(c, e))),
			section(th, "Ports", func(gtx layout.Context) layout.Dimensions { return o.layoutPorts(gtx, e, c) }),
			section(th, "Networks", func(gtx layout.Context) layout.Dimensions { return layoutNetworks(gtx, e, c) }),
			o.events(e, r.ID),
		)
	}
	return columns(gtx, th, unit.Dp(300), load, facts)
}

func (o *overviewTab) layoutCPU(gtx layout.Context, e *env.Env, c *store.Container) layout.Dimensions {
	th := e.Th
	figure := ""
	if c.State == "running" && c.Stats != nil && c.CPUValid && len(o.cpu) > 1 {
		figure = wholePercent(o.cpu[len(o.cpu)-1]) + " of " + countWord(max(c.Stats.OnlineCPUs, 1), "core", "cores")
	}
	return common.Figure(th, "CPU", kit.Text(th, th.T.Mono, th.R.Fg, figure), func(gtx layout.Context) layout.Dimensions {
		return kit.EngravedChart{Values: o.cpu, Min: 0, Max: chartTop(o.cpu), Height: unit.Dp(150), Ticks: chartTicks, Empty: chartEmpty(c)}.Layout(gtx, th)
	})(gtx)
}

func (o *overviewTab) layoutMemory(gtx layout.Context, e *env.Env, c *store.Container) layout.Dimensions {
	th := e.Th
	figure := ""
	if c.State == "running" && c.Stats != nil {
		figure = format.Bytes(int64(c.Stats.MemoryUsed))
		if c.Stats.MemoryLimit > 0 {
			figure += " of " + format.Bytes(int64(c.Stats.MemoryLimit))
		}
	}
	return common.Figure(th, "Memory", kit.Text(th, th.T.Mono, th.R.Fg, figure), func(gtx layout.Context) layout.Dimensions {
		return kit.EngravedChart{Values: o.mem, Min: 0, Max: chartTop(o.mem), Height: unit.Dp(150), Ticks: chartTicks, Empty: chartEmpty(c)}.Layout(gtx, th)
	})(gtx)
}

func chartEmpty(c *store.Container) string {
	if c.State == "running" {
		return "Measuring"
	}
	return "Not running"
}

func trafficFacts(e *env.Env, id model.ID, c *store.Container) []kit.Fact {
	if c.State != "running" || c.Stats == nil {
		return []kit.Fact{{Label: "Network", Value: "Not running"}, {Label: "Disk", Value: "Not running"}}
	}
	stats := c.Stats
	network := format.Bytes(int64(stats.NetRx)) + " in, " + format.Bytes(int64(stats.NetTx)) + " out"
	if rate, ok := lastRate(e, id, model.MetricNet); ok {
		network += ", " + format.Rate(rate) + " now"
	}
	disk := format.Bytes(int64(stats.BlockRead)) + " read, " + format.Bytes(int64(stats.BlockWrite)) + " written"
	if rate, ok := lastRate(e, id, model.MetricDisk); ok {
		disk += ", " + format.Rate(rate) + " now"
	}
	return []kit.Fact{
		{Label: "Network", Value: network, Mono: true},
		{Label: "Disk", Value: disk, Mono: true},
		{Label: "Processes", Value: strconv.FormatUint(stats.PIDs, 10), Mono: true},
	}
}

func lastRate(e *env.Env, id model.ID, metric model.Metric) (float64, bool) {
	series := e.Snap.Series(id, metric)
	if series == nil {
		return 0, false
	}
	value, _, ok := series.Last()
	return value, ok
}

func aboutFacts(c *store.Container, e *env.Env) []kit.Fact {
	facts := []kit.Fact{{Label: "Image", Value: c.Image, Mono: true}}
	if !c.Created.IsZero() {
		facts = append(facts, kit.Fact{Label: "Created", Value: format.Ago(c.Created, e.Now)})
	}
	if !c.StartedAt.IsZero() {
		facts = append(facts, kit.Fact{Label: "Started", Value: format.Ago(c.StartedAt, e.Now)})
	}
	if c.State != "running" && !c.FinishedAt.IsZero() {
		facts = append(facts, kit.Fact{Label: "Stopped", Value: format.Ago(c.FinishedAt, e.Now)})
	}
	facts = append(facts, kit.Fact{Label: "Restarts", Value: restartsFact(c)})
	if len(c.Command) > 0 {
		facts = append(facts, kit.Fact{Label: "Command", Value: commandLine(c.Command), Mono: true})
	}
	if c.Compose.Project != "" {
		facts = append(facts, kit.Fact{Label: "Project", Value: c.Compose.Project})
	}
	if c.Compose.Service != "" {
		facts = append(facts, kit.Fact{Label: "Service", Value: c.Compose.Service})
	}
	if c.Compose.WorkingDir != "" {
		facts = append(facts, kit.Fact{Label: "Folder", Value: c.Compose.WorkingDir, Mono: true})
	}
	return facts
}

func (o *overviewTab) layoutPorts(gtx layout.Context, e *env.Env, c *store.Container) layout.Dimensions {
	th := e.Th
	if len(c.Ports) == 0 {
		return kit.Text(th, th.T.Body, th.R.Fg2, "It exposes no ports.")(gtx)
	}
	rows := make([]common.Row, len(c.Ports))
	for i, port := range c.Ports {
		control := func(gtx layout.Context) layout.Dimensions {
			if !port.Published() {
				return kit.Text(th, th.T.Caption, th.R.Fg3, "Inside only")(gtx)
			}
			button := &o.ports[i]
			button.Small = true
			button.Kind, button.Icon, button.Label = kit.PlaqueLine, icons.OpenInNew, "Open"
			return button.Layout(gtx, th)
		}
		rows[i] = common.Row{Title: portLabel(port), Control: control, Ruled: lineRow(th, func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Mono, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th, portLabel(port))
		}, control)}
	}
	return o.rows.Layout(gtx, th, rows...)
}

func layoutNetworks(gtx layout.Context, e *env.Env, c *store.Container) layout.Dimensions {
	th := e.Th
	if len(c.Networks) == 0 {
		return kit.Text(th, th.T.Body, th.R.Fg2, "It is on no network.")(gtx)
	}
	facts := make([]kit.Fact, 0, len(c.Networks))
	for _, network := range c.Networks {
		address := network.IP
		if network.IPv6 != "" {
			if address != "" {
				address += ", "
			}
			address += network.IPv6
		}
		if address == "" {
			address = "No address"
		}
		facts = append(facts, kit.Fact{Label: network.Name, Value: address, Mono: address != "No address"})
	}
	return common.Facts(th, facts)(gtx)
}

func (o *overviewTab) events(e *env.Env, id model.ID) layout.Widget {
	lines := make([]common.TimeLine, 0, 5)
	for _, event := range e.Snap.Events {
		if len(lines) == cap(lines) {
			break
		}
		if event.Target == id {
			lines = append(lines, common.TimeLine{Text: event.Text, At: event.At})
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return section(e.Th, "Since you last looked", common.TimeLines(e, lines))
}

// lineRow is one row of a list on Lithic's pane: the content and its trailing
// control.
func lineRow(th *theme.Theme, content, trailing layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
				layout.Flexed(1, content),
				layout.Rigid(trailing),
			)
		})
	}
}

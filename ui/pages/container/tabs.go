package container

import (
	"image"
	"slices"
	"strconv"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
	"github.com/ryoku-dev/ryoport/ui/pages/fleet"
)

type overviewTab struct {
	rows    common.Group
	ports   []portButtons
	project common.Group
	open    kit.Plaque
	file    kit.IconPlaque
	folder  kit.IconPlaque

	stage common.Stage
	load  common.Load

	log    kit.Plaque
	read   model.ID
	readAt time.Time
}

type portButtons struct {
	open kit.Plaque
	copy kit.IconPlaque
}

// lastLines is how much of its log a container in trouble shows at once.
const lastLines = 5

// lastWords is the end of a container's log and what to call it: its errors
// where it is in trouble, or else the last it said.
func (o *overviewTab) lastWords(e *env.Env, r model.Resource, c *store.Container, most int) (string, []docker.LogLine) {
	if o.read != r.ID || c.State == "running" && e.Now.Sub(o.readAt) > 5*time.Second {
		o.read, o.readAt = r.ID, e.Now
		e.Ops.RefreshContainerLogs(r.ID.Key(), logTail)
	}
	title, lines := i18n.T("The last it said"), c.Logs
	if fleet.IsProblem(r) {
		var wrong []docker.LogLine
		for _, line := range c.Logs {
			if levelOf(line.Text) == levelError {
				wrong = append(wrong, line)
			}
		}
		if len(wrong) > 0 {
			title, lines = i18n.T("Its last errors"), wrong
		}
	}
	return title, lines[max(0, len(lines)-most):]
}

func (o *overviewTab) wholeLog(e *env.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if o.log.Clicked(gtx) {
			e.Nav.SetTab(model.KindContainer, tabLogs)
			gtx.Execute(op.InvalidateCmd{})
		}
		o.log.Small, o.log.Kind, o.log.Icon, o.log.Label = true, kit.PlaqueQuiet, icons.Description, i18n.T("The whole log")
		return o.log.Layout(gtx, e.Th)
	}
}

func logRows(e *env.Env, lines []docker.LogLine, most int) []layout.Widget {
	th, rows := e.Th, make([]layout.Widget, len(lines))
	for i, line := range lines {
		ink := th.R.Fg
		if levelOf(line.Text) == levelError {
			ink = th.R.Stone(palette.Failed)
		}
		rows[i] = func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.MonoSm, Color: ink, MaxLines: most}.Layout(gtx, th, line.Text)
		}
	}
	return rows
}

// layoutWords is the end of the log of a container in trouble, which is what
// the reader came for.
func (o *overviewTab) layoutWords(e *env.Env, r model.Resource, c *store.Container) layout.Widget {
	if !fleet.IsProblem(r) {
		return nil
	}
	title, lines := o.lastWords(e, r, c, lastLines)
	if len(lines) == 0 {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(common.SectionTitle(e.Th, title, o.wholeLog(e))),
			layout.Rigid(common.OnCard(e.Th, func(gtx layout.Context) layout.Dimensions {
				return common.Stack(gtx, e.Th.Sp.S1, logRows(e, lines, 3)...)
			})),
		)
	}
}

// scene is the overview where the page has room for a stage: what the
// container takes, or how it ended, and its way in and where it comes from at
// the side.
func (o *overviewTab) scene(gtx layout.Context, e *env.Env, r model.Resource, c *store.Container) common.Scene {
	o.ready(gtx, e, r, c)
	scene := common.Scene{
		Hero: func(gtx layout.Context) layout.Dimensions { return o.layoutLand(gtx, e, r, c) },
		Side: []layout.Widget{func(gtx layout.Context) layout.Dimensions { return o.layoutFacts(gtx, e, r, c) }},
	}
	if _, lines := o.lastWords(e, r, c, lastLines); len(lines) > 0 && c.State != "running" {
		// nothing to measure, so why it ended has all the room
		scene.Hero = func(gtx layout.Context) layout.Dimensions { return o.layoutEnd(gtx, e, r, c) }
	}
	return scene
}

// layoutEnd is how a container ended: that in large words over its mark, and
// under them the end of its log, with as many lines as there is room for.
func (o *overviewTab) layoutEnd(gtx layout.Context, e *env.Env, r model.Resource, c *store.Container) layout.Dimensions {
	th, size := e.Th, gtx.Constraints.Max
	pad, line := gtx.Dp(th.Sp.S5), gtx.Sp(th.T.MonoSm.Line)+gtx.Dp(th.Sp.S1)
	if fleet.IsProblem(r) {
		appkit.Glow(gtx, th.R.Stone(palette.Failed), size, .1)
	}
	common.Backdrop(gtx, e, r, 0)
	claim, proof := common.StateWords(e, r)
	if proof != "" {
		claim += ", " + proof
	}
	gtx.Constraints = layout.Constraints{Max: image.Pt(size.X-2*pad, size.Y)}
	record := op.Record(gtx.Ops)
	words := kit.Label{Style: th.T.Name, Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, claim).Size.Y
	put := func(y int, call op.CallOp) {
		defer op.Offset(image.Pt(pad, y)).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
	}
	put(pad, record.Stop())
	most := max(lastLines, (size.Y-words-4*pad-gtx.Dp(56))/max(1, line))
	lines := c.Logs[max(0, len(c.Logs)-most):]
	record = op.Record(gtx.Ops)
	inside := op.Record(gtx.Ops)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	high := layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return common.Stack(gtx, th.Sp.S1, append([]layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, kit.Text(th, th.T.Title, th.R.Fg, i18n.T("The last it said"))), layout.Rigid(o.wholeLog(e)))
		}}, logRows(e, lines, 1)...)...)
	}).Size.Y
	log := inside.Stop()
	appkit.Well(gtx, th, image.Rect(0, 0, size.X-2*pad, high))
	log.Add(gtx.Ops)
	put(min(size.Y-pad-high, 2*pad+words), record.Stop())
	return layout.Dimensions{Size: size}
}

func (o *overviewTab) layoutLand(gtx layout.Context, e *env.Env, r model.Resource, c *store.Container) layout.Dimensions {
	cpu, mem := e.Snap.Series(r.ID, model.MetricCPU), e.Snap.Series(r.ID, model.MetricMem)
	if c.State != "running" || c.Stats == nil {
		claim, proof := common.StateWords(e, r)
		if proof != "" {
			claim += ", " + proof
		}
		return common.Still(gtx, e, r, claim)
	}
	stats := c.Stats
	readings := []common.Reading{{What: ofCores(max(stats.OnlineCPUs, 1)), Series: cpu, Words: format.Percent}}
	if cpu == nil {
		readings[0].Value = i18n.T("Measuring")
	}
	memory := common.Reading{What: i18n.T("memory"), Value: format.Bytes(int64(stats.MemoryUsed)), Share: -1}
	if limit := float64(stats.MemoryLimit); limit > 0 {
		memory.What, memory.Share = i18n.Tf("of %s memory", format.Bytes(int64(limit))), float64(stats.MemoryUsed)/limit
		if mem != nil {
			memory.Series, memory.Words = mem, func(share float64) string { return format.Bytes(int64(share * limit)) }
		}
	}
	rate := func(metric model.Metric, what string) common.Reading {
		now, _ := lastRate(e, r.ID, metric)
		return common.Reading{What: what, Value: format.Rate(now), Share: -1}
	}
	readings = append(readings, memory, rate(model.MetricNet, i18n.T("network")), rate(model.MetricDisk, i18n.T("disk")))
	return o.load.Layout(gtx, e, readings, cpu, mem)
}

// ready answers the presses of the overview.
func (o *overviewTab) ready(gtx layout.Context, e *env.Env, r model.Resource, c *store.Container) {
	if len(o.ports) < len(c.Ports) {
		o.ports = make([]portButtons, len(c.Ports))
	}
	for i, port := range c.Ports {
		if o.ports[i].open.Clicked(gtx) {
			e.Ops.OpenContainerPort(r.ID.Key(), port)
		}
		if o.ports[i].copy.Clicked(gtx) {
			e.Nav.Copy(i18n.T("the address"), "localhost:"+strconv.Itoa(port.HostPort))
		}
	}
}

func (o *overviewTab) Layout(gtx layout.Context, e *env.Env, r model.Resource, c *store.Container) layout.Dimensions {
	th := e.Th
	o.ready(gtx, e, r, c)
	load := func(gtx layout.Context) layout.Dimensions {
		return common.LoadCard(th, func(gtx layout.Context) layout.Dimensions { return o.layoutLand(gtx, e, r, c) })(gtx)
	}
	if c.State != "running" {
		load = common.Section(th, i18n.T("Load"), func(gtx layout.Context) layout.Dimensions {
			return appkit.Card(gtx, th, th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, i18n.T("Not running. CPU, memory and traffic show here while it runs."))
				})
			})
		})
	}
	facts := func(gtx layout.Context) layout.Dimensions { return o.layoutFacts(gtx, e, r, c) }
	return common.Stack(gtx, th.Sp.S5, o.layoutWords(e, r, c),
		func(gtx layout.Context) layout.Dimensions { return common.Columns(gtx, th, unit.Dp(300), load, facts) })
}

func (o *overviewTab) layoutFacts(gtx layout.Context, e *env.Env, r model.Resource, c *store.Container) layout.Dimensions {
	th := e.Th
	var traffic layout.Widget
	if c.State == "running" && c.Stats != nil {
		traffic = common.Section(th, i18n.T("Traffic"), common.Facts(th, trafficFacts(c)))
	}
	return common.Stack(gtx, th.Sp.S5,
		common.Section(th, i18n.T("Ports"), func(gtx layout.Context) layout.Dimensions { return o.layoutPorts(gtx, e, c) }),
		o.composeProject(gtx, e, c),
		traffic,
		common.Section(th, i18n.T("About"), common.Facts(th, aboutFacts(c, e))),
		common.Section(th, i18n.T("Networks"), func(gtx layout.Context) layout.Dimensions { return layoutNetworks(gtx, e, c) }),
		o.events(e, r.ID),
	)
}

// trafficFacts are totals: how fast it goes now stands over the chart.
func trafficFacts(c *store.Container) []kit.Fact {
	stats := c.Stats
	network := i18n.Tf("%s in, %s out", format.Bytes(int64(stats.NetRx)), format.Bytes(int64(stats.NetTx)))
	disk := i18n.Tf("%s read, %s written", format.Bytes(int64(stats.BlockRead)), format.Bytes(int64(stats.BlockWrite)))
	return []kit.Fact{
		{Label: i18n.T("Network"), Value: network},
		{Label: i18n.T("Disk"), Value: disk},
		{Label: i18n.T("Processes"), Value: strconv.FormatUint(stats.PIDs, 10)},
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
	facts := []kit.Fact{{Label: i18n.T("Image"), Value: c.Image, Mono: true}}
	if !c.Created.IsZero() {
		facts = append(facts, kit.Fact{Label: i18n.T("Created"), Value: format.Ago(c.Created, e.Now)})
	}
	if !c.StartedAt.IsZero() {
		facts = append(facts, kit.Fact{Label: i18n.T("Started"), Value: format.Ago(c.StartedAt, e.Now)})
	}
	if c.State != "running" && !c.FinishedAt.IsZero() {
		facts = append(facts, kit.Fact{Label: i18n.T("Stopped"), Value: format.Ago(c.FinishedAt, e.Now)})
	}
	facts = append(facts, kit.Fact{Label: i18n.T("Restarts"), Value: restartsFact(c)})
	if len(c.Command) > 0 {
		facts = append(facts, kit.Fact{Label: i18n.T("Command"), Value: commandLine(c.Command), Mono: true})
	}
	return facts
}

func (o *overviewTab) layoutPorts(gtx layout.Context, e *env.Env, c *store.Container) layout.Dimensions {
	th := e.Th
	if len(c.Ports) == 0 {
		return kit.Text(th, th.T.Body, th.R.Fg2, i18n.T("It exposes no ports."))(gtx)
	}
	rows := make([]common.Row, len(c.Ports))
	for i, port := range c.Ports {
		control := func(gtx layout.Context) layout.Dimensions {
			if !port.Published() {
				return kit.Text(th, th.T.Caption, th.R.Fg3, i18n.T("Inside only"))(gtx)
			}
			b := &o.ports[i]
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if c.State != "running" || !slices.ContainsFunc(acts.WebPorts(c), func(web docker.Port) bool { return web.HostPort == port.HostPort }) {
						return layout.Dimensions{}
					}
					b.open.Small, b.open.Kind, b.open.Icon, b.open.Label = true, kit.PlaqueTonal, icons.OpenInNew, i18n.T("Open")
					return b.open.Layout(gtx, th)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					b.copy.Small, b.copy.Kind, b.copy.Icon, b.copy.Description = true, kit.PlaqueQuiet, icons.ContentCopy, i18n.T("Copy the address")
					return b.copy.Layout(gtx, th)
				}),
			)
		}
		title, detail := portWords(port)
		rows[i] = common.Row{Title: title, Detail: detail, Control: control}
	}
	return o.rows.Layout(gtx, th, rows...)
}

func layoutNetworks(gtx layout.Context, e *env.Env, c *store.Container) layout.Dimensions {
	th := e.Th
	if len(c.Networks) == 0 {
		return kit.Text(th, th.T.Body, th.R.Fg2, i18n.T("It is on no network."))(gtx)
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
			address = i18n.T("No address")
		}
		facts = append(facts, kit.Fact{Label: network.Name, Value: address, Mono: address != i18n.T("No address")})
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
	return common.Section(e.Th, i18n.T("Recent"), common.TimeLines(e, lines))
}

// composeProject is the project a container is a service of, and the way to its
// files.
func (o *overviewTab) composeProject(gtx layout.Context, e *env.Env, c *store.Container) layout.Widget {
	name, th := c.Compose.Project, e.Th
	if name == "" {
		return nil
	}
	if o.open.Clicked(gtx) {
		e.Nav.Select(model.NewID(model.KindProject, name))
	}
	if o.file.Clicked(gtx) {
		e.Ops.OpenComposeFile(name)
	}
	if o.folder.Clicked(gtx) {
		e.Ops.OpenProjectFolder(name)
	}
	rows := []common.Row{{Title: name, Detail: i18n.Tf("This is its service %s", c.Compose.Service), Control: func(gtx layout.Context) layout.Dimensions {
		o.open.Small, o.open.Kind, o.open.Icon, o.open.Label = true, kit.PlaqueTonal, icons.Hub, i18n.T("Show project")
		return o.open.Layout(gtx, th)
	}}}
	icon := func(b *kit.IconPlaque, icon *widget.Icon, says string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			b.Small, b.Kind, b.Icon, b.Description = true, kit.PlaqueQuiet, icon, says
			return b.Layout(gtx, th)
		}
	}
	if len(c.Compose.Files) > 0 {
		rows = append(rows, common.Row{Title: i18n.T("Compose file"), Detail: c.Compose.Files[0], Control: icon(&o.file, icons.Edit, i18n.T("Open the compose file"))})
	}
	if c.Compose.WorkingDir != "" {
		rows = append(rows, common.Row{Title: i18n.T("Folder"), Detail: c.Compose.WorkingDir, Control: icon(&o.folder, icons.FolderOpen, i18n.T("Open the folder"))})
	}
	return common.Section(th, i18n.T("Project"), func(gtx layout.Context) layout.Dimensions { return o.project.Layout(gtx, th, rows...) })
}

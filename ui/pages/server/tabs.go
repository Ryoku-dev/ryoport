package server

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type overviewTab struct {
	units           map[string]*unitButtons
	failed, watched common.Group
	retry, edit     kit.Plaque
	watch           kit.Plaque
}

type unitButtons struct{ log, restart kit.Plaque }

func (o *overviewTab) Layout(gtx layout.Context, e *env.Env, r model.Resource, server *store.Server) layout.Dimensions {
	th, probe := e.Th, server.Probe
	recent := recentEvents(e, r.ID)
	about := common.Section(th, "About", common.Facts(th, aboutFacts(server)))
	silent := server.Reach != nil && !server.Reach.Up
	if silent || probe == nil && server.Reach == nil || probe != nil && !probe.OK {
		what := func(gtx layout.Context) layout.Dimensions { return o.layoutSilent(gtx, e, r, server) }
		if probe != nil && probe.NeedAuth && !silent {
			what = func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, "Its load, services and failed units show here once Ryoport can sign in.")
			}
		}
		return common.Columns(gtx, th, unit.Dp(300),
			func(gtx layout.Context) layout.Dimensions { return common.Stack(gtx, th.Sp.S5, what, recent) },
			about,
		)
	}
	if probe == nil {
		return kit.Skeleton{Active: true, Rows: 5}.Layout(gtx, th)
	}
	return common.Columns(gtx, th, unit.Dp(300),
		func(gtx layout.Context) layout.Dimensions {
			return common.Stack(gtx, th.Sp.S4, func(gtx layout.Context) layout.Dimensions { return o.layoutLoad(gtx, e, r.ID, probe) }, busiest(e, probe))
		},
		func(gtx layout.Context) layout.Dimensions {
			return common.Stack(gtx, th.Sp.S5, o.failedUnits(gtx, e, server), o.services(gtx, e, server), about, recent)
		},
	)
}

// layoutSilent says why nothing is known, with the two things to try.
func (o *overviewTab) layoutSilent(gtx layout.Context, e *env.Env, r model.Resource, server *store.Server) layout.Dimensions {
	th := e.Th
	if o.retry.Clicked(gtx) {
		e.Ops.Refresh()
	}
	if o.edit.Clicked(gtx) {
		e.Nav.Open(env.Draft{Kind: env.DraftServer, Target: r.ID})
	}
	title, why := "Looking for it", "Ryoport is asking "+server.HostName+" for the first time."
	switch {
	case server.Reach != nil && !server.Reach.Up:
		title, why = "It does not answer", server.Reach.Error
		if why == "" {
			why = "Nothing answers at " + server.HostName + ", port " + strconv.Itoa(server.Port) + "."
		}
	case server.Probe != nil && server.Probe.Error != "":
		title, why = "It answers, but signing in failed", server.Probe.Error
	}
	return common.OnCard(th, func(gtx layout.Context) layout.Dimensions {
		return common.Stack(gtx, th.Sp.S3,
			kit.Text(th, th.T.Title, th.R.Fg, title),
			func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, why)
			},
			func(gtx layout.Context) layout.Dimensions {
				o.retry.Small, o.retry.Kind, o.retry.Icon, o.retry.Label = true, kit.PlaqueTonal, icons.Refresh, "Try again"
				o.edit.Small, o.edit.Kind, o.edit.Icon, o.edit.Label = true, kit.PlaqueTonal, icons.Edit, "Edit how it is reached"
				return common.Acts(gtx, th.Sp.S2,
					func(gtx layout.Context) layout.Dimensions { return o.retry.Layout(gtx, th) },
					func(gtx layout.Context) layout.Dimensions { return o.edit.Layout(gtx, th) },
				)
			},
		)
	})(gtx)
}

func (o *overviewTab) layoutLoad(gtx layout.Context, e *env.Env, id model.ID, probe *remote.Probe) layout.Dimensions {
	th := e.Th
	var values []float64
	if series := e.Snap.Series(id, model.MetricCPU); series != nil {
		values = series.Values()
	}
	cpu := probe.CPUPercent / 100
	if len(values) > 0 {
		cpu = values[len(values)-1]
	}
	share := func(used, total int64) float64 {
		if total <= 0 {
			return 0
		}
		return float64(used) / float64(total)
	}
	of := func(used, total int64) string { return format.Bytes(used*1024) + " of " + format.Bytes(total*1024) }
	used := probe.MemTotalKb - probe.MemAvailKb
	load := []string{number(probe.Load1), number(probe.Load5), number(probe.Load15)}
	average := strings.Join(load, "  ")
	if probe.CPUs > 0 {
		average += "  on " + strconv.Itoa(probe.CPUs) + " cores"
	}
	return common.Stack(gtx, th.Sp.S4,
		common.Figure(th, "Processor", kit.Text(th, th.T.Mono, th.R.Fg, format.Percent(cpu)), func(gtx layout.Context) layout.Dimensions {
			return kit.EngravedChart{Values: values, Min: 0, Max: math.NaN(), Height: unit.Dp(138), Ticks: []string{"10 min ago", "5 min", "now"}, Empty: "Measuring"}.Layout(gtx, th)
		}),
		common.OnCard(th, func(gtx layout.Context) layout.Dimensions {
			return common.Stack(gtx, th.Sp.S4,
				common.Meter(th, "Memory", of(used, probe.MemTotalKb), share(used, probe.MemTotalKb)),
				common.Meter(th, "Disk", of(probe.DiskUsedKb, probe.DiskTotalKb), float64(probe.DiskPct)/100),
				common.Meter(th, "Load in 1, 5 and 15 min", average, -1),
			)
		}),
	)
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

func busiest(e *env.Env, probe *remote.Probe) layout.Widget {
	if len(probe.TopProcs) == 0 {
		return nil
	}
	facts := make([]kit.Fact, 0, len(probe.TopProcs))
	for _, line := range probe.TopProcs {
		name, share := line, ""
		if i := strings.LastIndexByte(line, ' '); i > 0 {
			name, share = line[:i], line[i+1:]
		}
		facts = append(facts, kit.Fact{Label: name, Value: share, Mono: true})
	}
	return common.Section(e.Th, "Busiest", common.Facts(e.Th, facts))
}

// failedUnits names what has failed on the server and has the two things one
// does about it.
func (o *overviewTab) failedUnits(gtx layout.Context, e *env.Env, server *store.Server) layout.Widget {
	probe := server.Probe
	if probe.FailedUnits == 0 {
		return nil
	}
	rows := make([]common.Row, 0, len(probe.FailedNames)+1)
	for _, name := range probe.FailedNames {
		rows = append(rows, common.Row{Title: name, Detail: "Failed", Control: o.unitControl(gtx, e, server, name), Wide: true})
	}
	if more := probe.FailedUnits - len(probe.FailedNames); more > 0 {
		title := strconv.Itoa(more) + " more failed"
		if len(probe.FailedNames) == 0 {
			title = strconv.Itoa(more) + " failed"
		}
		rows = append(rows, common.Row{Title: title, Detail: "See them with systemctl --failed"})
	}
	return common.Section(e.Th, "Failed units", func(gtx layout.Context) layout.Dimensions { return o.failed.Layout(gtx, e.Th, rows...) })
}

func (o *overviewTab) services(gtx layout.Context, e *env.Env, server *store.Server) layout.Widget {
	th, probe := e.Th, server.Probe
	names := make([]string, 0, len(probe.Services))
	for name := range probe.Services {
		names = append(names, name)
	}
	if o.watch.Clicked(gtx) {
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
	add := func(gtx layout.Context) layout.Dimensions {
		o.watch.Small, o.watch.Kind, o.watch.Icon, o.watch.Label = true, kit.PlaqueQuiet, icons.Add, "Watch one"
		return o.watch.Layout(gtx, th)
	}
	slices.Sort(names)
	rows := make([]common.Row, len(names))
	for i, name := range names {
		status := probe.Services[name]
		control := o.unitControl(gtx, e, server, name)
		rows[i] = common.Row{Title: name, Wide: true, Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
				layout.Rigid(kit.Claim(th, appkit.Tone(serviceStatusTone(status)), displayWord(status))),
				layout.Rigid(control),
			)
		}}
	}
	list := common.OnCard(th, common.Quiet(th, th.T.Body, "None yet. Watch the ones that matter, and Ryoport says when one fails."))
	if len(rows) > 0 {
		list = func(gtx layout.Context) layout.Dimensions { return o.watched.Layout(gtx, th, rows...) }
	}
	return func(gtx layout.Context) layout.Dimensions {
		return common.Stack(gtx, 0, common.SectionTitle(th, "Watched services", add), list)
	}
}

func (o *overviewTab) unitControl(gtx layout.Context, e *env.Env, server *store.Server, unit string) layout.Widget {
	if o.units == nil {
		o.units = make(map[string]*unitButtons)
	}
	key := server.Alias + "/" + unit
	b := o.units[key]
	if b == nil {
		b = new(unitButtons)
		o.units[key] = b
	}
	if b.log.Clicked(gtx) {
		e.Ops.RunOn([]string{server.Alias}, "systemctl status "+quoted(unit)+" --no-pager --full -n 60")
		e.Nav.Open(env.Draft{Kind: env.DraftRun, Targets: server.Alias})
	}
	if b.restart.Clicked(gtx) {
		e.Nav.Ask(env.Confirm{
			Title: "Restart " + unit + " on " + server.Alias + "?", Body: "It opens in a terminal, which may ask for your password there.", Action: "Restart " + unit,
			Run: func() { e.Ops.RunCommand(server.Alias, restartCommand(server.User, unit)) },
		})
	}
	return func(gtx layout.Context) layout.Dimensions {
		b.log.Small, b.log.Kind, b.log.Icon, b.log.Label = true, kit.PlaqueTonal, icons.Description, "Log"
		b.restart.Small, b.restart.Kind, b.restart.Icon, b.restart.Label = true, kit.PlaqueTonal, icons.RestartAlt, "Restart"
		return layout.Flex{Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.log.Layout(gtx, e.Th) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.restart.Layout(gtx, e.Th) }),
		)
	}
}

// restartCommand restarts a unit and leaves its state on screen until Enter,
// since the terminal closes when the command ends.
func restartCommand(user, unit string) string {
	sudo := "sudo "
	if user == "root" {
		sudo = ""
	}
	unit = quoted(unit)
	return sudo + "systemctl restart " + unit + "; systemctl status " + unit + ` --no-pager; printf '\nPress Enter to close\n'; read _`
}

// quoted keeps a unit's name whole in the shell: systemd writes some with
// backslashes.
func quoted(unit string) string { return "'" + strings.ReplaceAll(unit, "'", `'\''`) + "'" }

func aboutFacts(server *store.Server) []kit.Fact {
	var facts []kit.Fact
	add := func(label, value string, mono bool) {
		if value != "" {
			facts = append(facts, kit.Fact{Label: label, Value: value, Mono: mono})
		}
	}
	address := server.HostName
	if server.Port != 0 && server.Port != 22 {
		address += ":" + strconv.Itoa(server.Port)
	}
	if server.User != "" {
		address = server.User + "@" + address
	}
	add("Address", address, true)
	if p := server.Probe; p != nil && p.OK {
		add("System", p.Distro, false)
		add("Kernel", p.Kernel, true)
		if p.Logins > 0 {
			add("Signed in", strconv.Itoa(p.Logins), false)
		}
	}
	add("Through", server.ProxyJump, true)
	add("Group", server.Group, false)
	add("Tags", strings.Join(server.Tags, ", "), false)
	return facts
}

func recentEvents(e *env.Env, id model.ID) layout.Widget {
	var lines []common.TimeLine
	for _, event := range e.Snap.Events {
		if event.Target == id && len(lines) < 5 {
			lines = append(lines, common.TimeLine{Text: event.Text, At: event.At})
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return common.Section(e.Th, "Recent", common.TimeLines(e, lines))
}

func serviceStatusTone(status string) model.Tone {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "active", "running", "online", "ok", "up":
		return model.ToneAlive
	case "failed", "error", "offline", "down":
		return model.ToneBad
	case "warn", "warning", "degraded":
		return model.ToneAttention
	case "paused":
		return model.TonePaused
	}
	return model.ToneIdle
}

func cappedField(gtx layout.Context, widget layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(520)))
	return widget(gtx)
}

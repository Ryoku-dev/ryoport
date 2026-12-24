package server

import (
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type overviewTab struct {
	units       map[string]*unitButtons
	failed      common.Group
	retry, edit kit.Plaque
	runs        runs
	stage       common.Stage
	load        common.Load
}

type unitButtons struct{ log, restart kit.Plaque }

func (o *overviewTab) Layout(gtx layout.Context, e *env.Env, r model.Resource, server *store.Server) layout.Dimensions {
	th, probe := e.Th, server.Probe
	recent := common.Recent(e, r.ID)
	about := common.Section(th, i18n.T("About"), common.Facts(th, aboutFacts(server)))
	silent := server.Reach != nil && !server.Reach.Up
	if o.isSilent(server) {
		what := func(gtx layout.Context) layout.Dimensions { return o.layoutSilent(gtx, e, r, server) }
		if probe != nil && probe.NeedAuth && !silent {
			what = func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, i18n.T("Its load, services and failed units show here once Ryoport can sign in."))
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
	sorts := o.runs.sorts(gtx, e, server)
	return common.Stack(gtx, th.Sp.S5,
		common.LoadCard(th, func(gtx layout.Context) layout.Dimensions { return o.layoutLand(gtx, e, r.ID, probe) }),
		o.failedUnits(gtx, e, server),
		func(gtx layout.Context) layout.Dimensions { return o.runs.Layout(gtx, e, server, sorts) },
		about, recent,
	)
}

// scene is the overview where the page has room for a stage: how busy the
// server is in front, and what runs on it at the side.
func (o *overviewTab) scene(gtx layout.Context, e *env.Env, r model.Resource, server *store.Server) (common.Scene, bool) {
	th, probe := e.Th, server.Probe
	about := common.Section(th, i18n.T("About"), common.Facts(th, aboutFacts(server)))
	recent := common.Recent(e, r.ID)
	side := func(parts ...layout.Widget) []layout.Widget {
		return []layout.Widget{func(gtx layout.Context) layout.Dimensions { return common.Stack(gtx, th.Sp.S5, parts...) }}
	}
	if o.isSilent(server) {
		title, body := o.silent(gtx, e, r, server)
		return common.Scene{Hero: func(gtx layout.Context) layout.Dimensions { return common.Still(gtx, e, r, title, body...) }, Side: side(about, recent)}, true
	}
	if probe == nil {
		return common.Scene{}, false
	}
	sorts := o.runs.sorts(gtx, e, server)
	room := float32(gtx.Metric.PxToDp(gtx.Constraints.Max.Y + e.Under))
	left := gtx.Constraints.Max.X - gtx.Dp(common.StageSide)
	return common.Scene{
		Hero: func(gtx layout.Context) layout.Dimensions { return o.layoutLand(gtx, e, r.ID, probe) },
		Foot: func(gtx layout.Context) layout.Dimensions {
			return o.runs.list.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions { return o.runs.Layout(gtx, e, server, sorts) })
			})
		},
		// what runs is what one came for, and the load a strip over it
		FootHigh: unit.Dp(max(room*.5, min(float32(o.runs.high(gtx, e, left, sorts)), room*.6))),
		Side:     side(o.failedUnits(gtx, e, server), about, recent),
	}, true
}

func (o *overviewTab) isSilent(server *store.Server) bool {
	probe := server.Probe
	return server.Reach != nil && !server.Reach.Up || probe == nil && server.Reach == nil || probe != nil && !probe.OK
}

// layoutLand is how busy the server is, as large as there is room for.
func (o *overviewTab) layoutLand(gtx layout.Context, e *env.Env, id model.ID, probe *remote.Probe) layout.Dimensions {
	th := e.Th
	cpu, mem := e.Snap.Series(id, model.MetricCPU), e.Snap.Series(id, model.MetricMem)
	readings := []common.Reading{{What: i18n.T("processor"), Series: cpu, Words: format.Percent}}
	if cpu == nil {
		readings[0].Value, readings[0].Share = format.Percent(probe.CPUPercent/100), probe.CPUPercent/100
	}
	total := probe.MemTotalKb * 1024
	memory := common.Reading{What: i18n.Tf("of %s memory", format.Bytes(total)), Series: mem, Words: func(share float64) string { return format.Bytes(int64(share * float64(total))) }}
	if mem == nil && total > 0 {
		used := (probe.MemTotalKb - probe.MemAvailKb) * 1024
		memory.Value, memory.Share = format.Bytes(used), float64(used)/float64(total)
	}
	average := i18n.T("average load")
	if probe.CPUs > 0 {
		average = i18n.Tf("load on %s cores", strconv.Itoa(probe.CPUs))
	}
	readings = append(readings, memory,
		common.Reading{What: i18n.Tf("of %s disk", format.Bytes(probe.DiskTotalKb*1024)), Value: format.Bytes(probe.DiskUsedKb * 1024), Share: float64(probe.DiskPct) / 100},
		common.Reading{What: average, Value: number(probe.Load1), Share: loadShare(probe)},
	)
	o.load.Sky = nil
	if len(probe.TopProcs) > 0 {
		o.load.Sky = func(gtx layout.Context) layout.Dimensions {
			parts := []layout.Widget{kit.Text(th, th.T.Body, th.R.Fg2, i18n.T("Busiest now"))}
			for _, line := range probe.TopProcs {
				name, share := processShare(line)
				parts = append(parts, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Baseline, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx,
						layout.Rigid(kit.Text(th, th.T.Row, th.R.Fg, name)), layout.Rigid(kit.Text(th, th.T.Body, th.R.Fg2, share)))
				})
			}
			return common.Acts(gtx, th.Sp.S4, parts...)
		}
	}
	return o.load.Layout(gtx, e, readings, cpu, mem)
}

// loadShare is the load as a share of what the processor can take.
func loadShare(probe *remote.Probe) float64 {
	if probe.CPUs <= 0 {
		return -1
	}
	return min(1, probe.Load1/float64(probe.CPUs))
}

// layoutSilent says why nothing is known, with the two things to try.
func (o *overviewTab) layoutSilent(gtx layout.Context, e *env.Env, r model.Resource, server *store.Server) layout.Dimensions {
	title, body := o.silent(gtx, e, r, server)
	return common.OnCard(e.Th, func(gtx layout.Context) layout.Dimensions {
		return common.Stack(gtx, e.Th.Sp.S3, append([]layout.Widget{kit.Text(e.Th, e.Th.T.Title, e.Th.R.Fg, title)}, body...)...)
	})(gtx)
}

func (o *overviewTab) silent(gtx layout.Context, e *env.Env, r model.Resource, server *store.Server) (string, []layout.Widget) {
	th := e.Th
	if o.retry.Clicked(gtx) {
		e.Ops.Refresh()
	}
	if o.edit.Clicked(gtx) {
		e.Nav.Open(env.Draft{Kind: env.DraftServer, Target: r.ID})
	}
	title, why := i18n.T("Looking for it"), i18n.Tf("Ryoport is asking %s for the first time.", server.HostName)
	switch {
	case server.Reach != nil && !server.Reach.Up, server.Reach == nil && server.Probe != nil && server.Probe.Error != "":
		title = i18n.T("It does not answer")
		why = i18n.Tf("Nothing answers at %s, port %s. Is it on, and is the address right?", server.HostName, strconv.Itoa(server.Port))
	case server.Probe != nil && server.Probe.Error != "":
		title, why = i18n.T("It answers, but signing in failed"), server.Probe.Error
	}
	return title, []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, why)
		},
		func(gtx layout.Context) layout.Dimensions {
			o.retry.Small, o.retry.Kind, o.retry.Icon, o.retry.Label = true, kit.PlaqueTonal, icons.Refresh, i18n.T("Try again")
			o.edit.Small, o.edit.Kind, o.edit.Icon, o.edit.Label = true, kit.PlaqueTonal, icons.Edit, i18n.T("Edit how it is reached")
			return common.Acts(gtx, th.Sp.S2,
				func(gtx layout.Context) layout.Dimensions { return o.retry.Layout(gtx, th) },
				func(gtx layout.Context) layout.Dimensions { return o.edit.Layout(gtx, th) },
			)
		},
	}
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

// processShare reads one line of the probe's process list, "name:percent".
func processShare(line string) (name, share string) {
	if i := strings.LastIndexByte(line, ':'); i > 0 {
		return line[:i], line[i+1:] + "%"
	}
	return line, ""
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
		rows = append(rows, common.Row{Title: name, Detail: i18n.T("Failed"), Control: o.unitControl(gtx, e, server, name), Wide: true})
	}
	if more := probe.FailedUnits - len(probe.FailedNames); more > 0 {
		title := i18n.Tf("%s more failed", strconv.Itoa(more))
		if len(probe.FailedNames) == 0 {
			title = i18n.Tf("%s failed", strconv.Itoa(more))
		}
		rows = append(rows, common.Row{Title: title, Detail: i18n.T("See them with systemctl --failed")})
	}
	return common.Section(e.Th, i18n.T("Failed units"), func(gtx layout.Context) layout.Dimensions { return o.failed.Layout(gtx, e.Th, rows...) })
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
		UnitLog(e, server, unit)
	}
	if b.restart.Clicked(gtx) {
		RestartUnit(e, server, unit)
	}
	return func(gtx layout.Context) layout.Dimensions {
		b.log.Small, b.log.Kind, b.log.Icon, b.log.Label = true, kit.PlaqueTonal, icons.Description, i18n.T("Logs")
		b.restart.Small, b.restart.Kind, b.restart.Icon, b.restart.Label = true, kit.PlaqueTonal, icons.RestartAlt, i18n.T("Restart")
		return layout.Flex{Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.log.Layout(gtx, e.Th) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.restart.Layout(gtx, e.Th) }),
		)
	}
}

// UnitLog shows the last a service said.
func UnitLog(e *env.Env, server *store.Server, unit string) {
	show(e, server.Alias, i18n.Tf("Log of %s", unit), "systemctl status "+quoted(unit)+" --no-pager --full -n 60", "journalctl --follow --lines 60 --unit "+quoted(unit))
}

// RestartUnit asks, then restarts a service in a terminal.
func RestartUnit(e *env.Env, server *store.Server, unit string) {
	e.Nav.Ask(env.Confirm{
		Title: i18n.Tf("Restart %s on %s?", unit, server.Alias), Body: i18n.T("It opens in a terminal, which may ask for your password there."), Action: i18n.Tf("Restart %s", unit), Safe: true,
		Run: func() { e.Ops.RunCommand(server.Alias, restartCommand(server.User, unit)) },
	})
}

// restartCommand restarts a unit and leaves its state on screen until Enter,
// since the terminal closes when the command ends.
func restartCommand(user, unit string) string {
	sudo := i18n.T("sudo ")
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
	add(i18n.T("Address"), address, true)
	add(i18n.T("Signs in as"), server.User, true)
	if server.Reach != nil && server.Reach.Up && server.Reach.RTTMs >= 0 {
		add(i18n.T("Answers in"), format.Latency(server.Reach.RTTMs), false)
	}
	if p := server.Probe; p != nil && p.OK {
		add(i18n.T("System"), p.Distro, false)
		add(i18n.T("Kernel"), p.Kernel, true)
		if p.Logins > 0 {
			add(i18n.T("Signed in"), sessions(p.Logins), false)
		}
	}
	add(i18n.T("Through"), server.ProxyJump, true)
	add(i18n.T("Group"), server.Group, false)
	add(i18n.T("Tags"), strings.Join(server.Tags, ", "), false)
	return facts
}

func sessions(n int) string {
	if n == 1 {
		return i18n.T("1 session")
	}
	return i18n.Tf("%s sessions", strconv.Itoa(n))
}

func serviceStatusTone(status string) model.Tone {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "active", "running", "online", "ok", "up":
		return model.ToneAlive
	case "failed", "error", "offline", "down":
		return model.ToneBad
	case "warn", "warning", "degraded", "unhealthy":
		return model.ToneAttention
	case "paused":
		return model.TonePaused
	case "starting", "stopping", "restarting":
		return model.ToneBusy
	}
	return model.ToneIdle
}

func cappedField(gtx layout.Context, widget layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(520)))
	return widget(gtx)
}

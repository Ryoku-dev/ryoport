package container

import (
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// fixLimit frees the fix plaque if the store never reports back.
const fixLimit = 5 * time.Minute

const recentCount = 6

// Overview is the Containers section's work pane while nothing is selected.
type Overview struct {
	header common.Header
	list   appkit.List
	reveal reveal

	fix      kit.Plaque
	fixAt    time.Time
	fixFor   docker.Problem
	projects map[string]*appkit.Press
	loose    appkit.Press
	recent   []appkit.Press

	// Derived once per snapshot rather than once per frame.
	snap         *store.Snapshot
	projectList  []store.ContainerProject
	totals       store.ContainerTotals
	recentEvents []model.Event
}

func NewOverview() *Overview {
	return &Overview{projects: make(map[string]*appkit.Press), recent: make([]appkit.Press, recentCount)}
}

func (o *Overview) derive(snap *store.Snapshot) {
	if o.snap == snap {
		return
	}
	o.snap = snap
	o.projectList = store.ContainerProjects(snap)
	o.totals = store.SumContainers(snap)
	o.recentEvents = o.recentEvents[:0]
	for _, event := range snap.Events {
		if len(o.recentEvents) == recentCount {
			break
		}
		if event.Target.Kind() == model.KindContainer {
			o.recentEvents = append(o.recentEvents, event)
		}
	}
}

func (o *Overview) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Snap == nil || e.Nav == nil || e.Ops == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	o.derive(e.Snap)
	o.update(gtx, e)
	th := e.Th
	caps := e.Snap.Host.Containers
	header := func(gtx layout.Context) layout.Dimensions {
		return o.header.Layout(gtx, e, common.HeaderContent{
			Tone:    o.tone(caps),
			Mark:    appkit.Icon(th, icons.DeployedCode, 44, th.R.Fg),
			Name:    "Containers",
			Outline: -1,
			Proof:   []common.Span{{Text: o.proof(caps, len(e.Snap.Containers))}},
		})
	}
	body := func(gtx layout.Context) layout.Dimensions {
		switch {
		case !caps.Reachable:
			return o.layoutProblem(gtx, e, caps)
		case len(e.Snap.Containers) == 0:
			return stack(gtx, th.Sp.S5,
				func(gtx layout.Context) layout.Dimensions { return layoutEngine(gtx, e, caps) },
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.Empty{Icon: icons.DeployedCode, Title: "No containers yet.", Body: "Containers you run with Docker or Compose show up here the moment they exist."}.Layout(gtx, th)
					})
				},
			)
		}
		return stack(gtx, th.Sp.S6,
			func(gtx layout.Context) layout.Dimensions {
				return columns(gtx, th, unit.Dp(320),
					func(gtx layout.Context) layout.Dimensions { return o.layoutLoad(gtx, e) },
					func(gtx layout.Context) layout.Dimensions { return layoutEngine(gtx, e, caps) },
				)
			},
			func(gtx layout.Context) layout.Dimensions { return o.layoutProjects(gtx, e) },
			o.layoutRecent(e),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(header),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return o.list.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S5, Right: th.Sp.S5, Bottom: th.Sp.S5, Left: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return o.reveal.Layout(gtx, th, string(caps.Problem)+"|"+boolKey(caps.Reachable), body)
				})
			})
		}),
	)
}

func boolKey(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func (o *Overview) update(gtx layout.Context, e *env.Env) {
	for _, project := range o.projectList {
		if card := o.projects[project.Name]; card != nil && card.Clicked(gtx) && len(project.Names) > 0 {
			e.Nav.Select(model.NewID(model.KindContainer, project.Names[0]))
		}
	}
	if o.loose.Clicked(gtx) && len(o.totals.Standalone) > 0 {
		e.Nav.Select(model.NewID(model.KindContainer, o.totals.Standalone[0]))
	}
	for i := range o.recentEvents {
		if o.recent[i].Clicked(gtx) {
			if _, ok := e.Snap.Resource(o.recentEvents[i].Target); ok {
				e.Nav.Select(o.recentEvents[i].Target)
			}
		}
	}
	if o.fix.Clicked(gtx) {
		_, _, fix := problemWords(e.Snap.Host.Containers, e.Snap.Alerts)
		switch fix {
		case model.FixStartContainers:
			e.Ops.StartContainerEngine()
		case model.FixJoinDockerGroup:
			e.Ops.GrantContainerAccess()
		default:
			return
		}
		o.fixAt, o.fixFor = e.Now, e.Snap.Host.Containers.Problem
	}
}

func (o *Overview) tone(caps docker.Caps) model.Tone {
	switch {
	case !caps.Reachable:
		return model.ToneAttention
	case o.totals.Failed > 0:
		// One failed container among many needs you; it does not make the
		// whole engine a failure.
		return model.ToneAttention
	case o.totals.Running > 0:
		return model.ToneAlive
	}
	return model.ToneIdle
}

func (o *Overview) proof(caps docker.Caps, count int) string {
	if !caps.Reachable {
		switch {
		case caps.Socket == "" && caps.Installed:
			return "Ryoport found the " + string(caps.Engine) + " command but no engine socket."
		case caps.Socket == "":
			return "Ryoport found no container engine on this computer."
		case caps.Problem == docker.ProblemPermission:
			return "Ryoport may not open " + caps.Socket + "."
		}
		return "Nothing answers at " + caps.Socket + "."
	}
	if count == 0 {
		return caps.Engine.Label() + " is running with no containers."
	}
	t := o.totals
	parts := make([]string, 0, 4)
	if t.Running > 0 {
		parts = append(parts, countWord(t.Running, "running", "running"))
	}
	if t.Paused > 0 {
		parts = append(parts, countWord(t.Paused, "paused", "paused"))
	}
	if t.Stopped > 0 {
		parts = append(parts, countWord(t.Stopped, "stopped", "stopped"))
	}
	if t.Failed > 0 {
		parts = append(parts, countWord(t.Failed, "failed", "failed"))
	}
	if len(parts) == 0 {
		return countWord(count, "container", "containers") + " changing state."
	}
	line := strings.Join(parts, ", ")
	return strings.ToUpper(line[:1]) + line[1:] + "."
}

// problemWords is the empty state for an engine Ryoport cannot reach, and
// the fix the store's alert offers for it, if any.
func problemWords(caps docker.Caps, alerts []model.Alert) (title, body string, fix model.Fix) {
	var alert model.Alert
	for _, candidate := range alerts {
		if candidate.ID == "containers-permission" || candidate.ID == "containers-not-running" {
			alert = candidate
			break
		}
	}
	isDocker := caps.Engine != docker.EnginePodman
	switch caps.Problem {
	case docker.ProblemNotRunning:
		if isDocker {
			title = "Docker is installed but not running."
		} else {
			title = "Podman is installed but its API socket is not running."
		}
		body = alert.Body
		if body == "" {
			body = "Start it to manage your containers here."
		}
		return title, body, alert.Fix
	case docker.ProblemPermission:
		if !isDocker {
			return "Ryoport can't open the Podman socket.", alert.Body, alert.Fix
		}
		title = "You are not in the docker group yet."
		if alert.Fix == model.FixJoinDockerGroup {
			return title, "Ryoport can add you. It applies from your next login.", alert.Fix
		}
		body = alert.Body
		if body == "" {
			body = "Add your account to the docker group, then log out and back in."
		}
		return title, body, alert.Fix
	}
	return "No container engine is installed.", "Install Docker or Podman and your containers show up here.", model.FixNone
}

func fixLabel(fix model.Fix) (string, *widget.Icon) {
	switch fix {
	case model.FixStartContainers:
		return "Start Docker", icons.PlayArrow
	case model.FixJoinDockerGroup:
		return "Add me to the docker group", icons.Add
	}
	return "", nil
}

func (o *Overview) fixRunning(e *env.Env) bool {
	if o.fixAt.IsZero() || e.Snap.Host.Containers.Problem != o.fixFor || e.Now.Sub(o.fixAt) >= fixLimit {
		return false
	}
	for _, event := range e.Snap.Events {
		if event.At.Before(o.fixAt) {
			break
		}
		if event.Target == "" {
			return false
		}
	}
	return true
}

func (o *Overview) layoutProblem(gtx layout.Context, e *env.Env, caps docker.Caps) layout.Dimensions {
	title, body, fix := problemWords(caps, e.Snap.Alerts)
	empty := kit.Empty{Icon: icons.DeployedCode, Title: title, Body: body}
	if label, icon := fixLabel(fix); label != "" {
		o.fix.Kind, o.fix.Icon, o.fix.Label = kit.PlaqueGold, icon, label
		o.fix.Busy = o.fixRunning(e)
		empty.Actions = []*kit.Plaque{&o.fix}
	}
	return layout.Inset{Top: e.Th.Sp.S6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return empty.Layout(gtx, e.Th)
	})
}

func layoutEngine(gtx layout.Context, e *env.Env, caps docker.Caps) layout.Dimensions {
	th := e.Th
	facts := []kit.Fact{{Label: "Engine", Value: strings.TrimSpace(caps.Engine.Label() + " " + caps.Version)}}
	if caps.APIVersion != "" {
		facts = append(facts, kit.Fact{Label: "API", Value: caps.APIVersion, Mono: true})
	}
	if caps.Socket != "" {
		facts = append(facts, kit.Fact{Label: "Socket", Value: caps.Socket, Mono: true})
	}
	return section(th, "Engine", func(gtx layout.Context) layout.Dimensions {
		return appkit.Card(gtx, th, th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S2, Right: th.Sp.S4, Bottom: th.Sp.S2, Left: th.Sp.S4}.Layout(gtx, kit.Facts(th, facts))
		})
	})(gtx)
}

func (o *Overview) layoutLoad(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	t := o.totals
	cpu := ""
	if len(t.CPU) > 1 {
		cpu = wholePercent(t.CPU[len(t.CPU)-1]) + " of the host"
	}
	memory := "Nothing running"
	if t.Running > 0 {
		memory = format.Bytes(int64(t.MemoryUsed))
		if t.MemoryTotal > 0 {
			memory += " of " + format.Bytes(int64(t.MemoryTotal))
		}
	}
	return stack(gtx, th.Sp.S4,
		common.Figure(th, "CPU of running containers", kit.Text(th, th.T.Mono, th.R.Fg, cpu), func(gtx layout.Context) layout.Dimensions {
			empty := "Nothing running"
			if t.Running > 0 {
				empty = "Measuring"
			}
			return kit.EngravedChart{Values: t.CPU, Min: 0, Max: chartTop(t.CPU), Height: unit.Dp(120), Ticks: chartTicks, Empty: empty}.Layout(gtx, th)
		}),
		common.OnCard(th, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceBetween}.Layout(gtx,
						layout.Rigid(kit.Text(th, th.T.Body, th.R.Fg2, "Memory")),
						layout.Rigid(kit.Text(th, th.T.Mono, th.R.Fg, memory)),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					fraction := 0.0
					if t.MemoryTotal > 0 {
						fraction = float64(t.MemoryUsed) / float64(t.MemoryTotal)
					}
					return kit.BladeMeter{Fraction: fraction, Ink: th.R.Fg2}.Layout(gtx, th)
				}),
			)
		}),
	)
}

func (o *Overview) layoutProjects(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	count := len(o.projectList)
	if len(o.totals.Standalone) > 0 {
		count++
	}
	return section(th, "Projects", func(gtx layout.Context) layout.Dimensions {
		return appkit.Columns(gtx, 260, th.Sp.S3, count, func(gtx layout.Context, index int) layout.Dimensions {
			if index < len(o.projectList) {
				project := o.projectList[index]
				card := o.projects[project.Name]
				if card == nil {
					card = &appkit.Press{}
					o.projects[project.Name] = card
				}
				tone := model.ToneIdle
				switch {
				case project.Failed > 0:
					tone = model.ToneBad
				case project.Running > 0:
					tone = model.ToneAlive
				}
				return card.Card(gtx, th, "Open "+project.Name, th.Cut.Mid, tone, func(gtx layout.Context) layout.Dimensions {
					return projectBody(gtx, e, project.Name, countOf(project.Running, len(project.Names), project.Failed), project.WorkingDir, true, project.Names)
				}, nil)
			}
			names := o.totals.Standalone
			running, failed := 0, 0
			for _, name := range names {
				if resource, ok := e.Snap.Resource(model.NewID(model.KindContainer, name)); ok {
					switch resource.State.Tone() {
					case model.ToneAlive, model.ToneAttention:
						running++
					case model.ToneBad:
						failed++
					}
				}
			}
			tone := model.ToneIdle
			switch {
			case failed > 0:
				tone = model.ToneBad
			case running > 0:
				tone = model.ToneAlive
			}
			return o.loose.Card(gtx, th, "Open the first container outside a project", th.Cut.Mid, tone, func(gtx layout.Context) layout.Dimensions {
				return projectBody(gtx, e, "Not in a project", countOf(running, len(names), failed), "Started on their own", false, names)
			}, nil)
		})
	})(gtx)
}

func countOf(running, total, failed int) string {
	line := strconv.Itoa(running) + " of " + strconv.Itoa(total) + " running"
	if running == 0 {
		line = "None of " + strconv.Itoa(total) + " running"
	}
	if failed > 0 {
		line += ", " + strconv.Itoa(failed) + " failed"
	}
	return line
}

// projectBody names a group, how much of it runs, where it lives (a folder
// in mono, or plain words for containers with none) and its containers.
func projectBody(gtx layout.Context, e *env.Env, name, count, where string, whereMono bool, names []string) layout.Dimensions {
	th := e.Th
	return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Title, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th, name)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Body, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th, count)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				style := th.T.Caption
				if whereMono {
					style = th.T.MonoSm
				}
				return kit.Label{Style: style, Color: th.R.Fg3, MaxLines: 1}.Layout(gtx, th, where)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.Caption, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th, strings.Join(names, ", "))
				})
			}),
		)
	})
}

func (o *Overview) layoutRecent(e *env.Env) layout.Widget {
	th := e.Th
	return section(th, "Recent", func(gtx layout.Context) layout.Dimensions {
		return appkit.Card(gtx, th, th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S2, Right: th.Sp.S3, Bottom: th.Sp.S2, Left: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if len(o.recentEvents) == 0 {
					return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S2, Left: th.Sp.S2}.Layout(gtx, kit.Text(th, th.T.Body, th.R.Fg2, "Nothing has happened to a container since Ryoport opened."))
				}
				children := make([]layout.FlexChild, 0, len(o.recentEvents))
				for i, event := range o.recentEvents {
					i, event := i, event
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return o.recent[i].Layout(gtx, th, event.Text, appkit.RowCorner(th), false, false, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: th.Sp.S2, Right: th.Sp.S2, Bottom: th.Sp.S2, Left: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return kit.Flake(gtx, th, appkit.Tone(eventTone(event.Level)), 1, unit.Dp(9))
									}),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										return kit.Label{Style: th.T.Body, Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, event.Text)
									}),
									layout.Rigid(kit.Text(th, th.T.MonoSm, th.R.Fg3, format.Ago(event.At, e.Now))),
								)
							})
						})
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		})
	})
}

func eventTone(level model.EventLevel) model.Tone {
	switch level {
	case model.EventOK:
		return model.ToneAlive
	case model.EventWarn:
		return model.ToneAttention
	case model.EventError:
		return model.ToneBad
	}
	return model.ToneIdle
}

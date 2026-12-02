package container

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

type actID uint8

const (
	actNone actID = iota
	actTerminal
	actStart
	actResume
	actRestart
	actPause
	actStop
	actLogs
	actPort
	actKill
	actRemove
	actRemoveVolumes
)

// busyLimit frees a control whose action never reported back, so a lost
// answer cannot leave it disabled for good.
const busyLimit = time.Minute

// busy is the action this pane asked for and is still waiting on. It ends
// when the container's state moves, when the store records the result as an
// event, or after busyLimit.
type busy struct {
	id    model.ID
	act   actID
	since time.Time
	state string
}

func (b busy) holds(id model.ID, act actID, c *store.Container, events []model.Event, now time.Time) bool {
	if b.act != act || b.id != id || c.State != b.state || now.Sub(b.since) >= busyLimit {
		return false
	}
	for _, event := range events {
		if event.At.Before(b.since) {
			break
		}
		if event.Target == id {
			return false
		}
	}
	return true
}

type acts struct {
	terminal     kit.SplitPlaque
	terminalPop  kit.Popover
	terminalMenu kit.Menu
	primary      kit.Plaque
	logs         kit.Plaque
	browser      kit.Plaque
	browserPop   kit.Popover
	browserMenu  kit.Menu
	more         kit.IconPlaque
	morePop      kit.Popover
	moreMenu     kit.Menu

	busy busy
	// moreActs and ports are what the open menus list, read by index.
	moreActs []actID
	ports    []docker.Port
	shape    primaryAct
}

func (a *acts) close() {
	a.terminalPop.Open = false
	a.browserPop.Open = false
	a.morePop.Open = false
}

func (a *acts) isBusy(e *env.Env, id model.ID, act actID, c *store.Container) bool {
	return a.busy.holds(id, act, c, e.Snap.Events, e.Now)
}

func (a *acts) run(e *env.Env, id model.ID, act actID, c *store.Container, do func()) {
	a.busy = busy{id: id, act: act, since: e.Now, state: c.State}
	do()
}

func moreActsFor(c *store.Container) []actID {
	if canKill(c) {
		return []actID{actKill, actNone, actRemove, actRemoveVolumes}
	}
	return []actID{actRemove, actRemoveVolumes}
}

// update takes this frame's clicks before the row is drawn.
func (a *acts) update(gtx layout.Context, e *env.Env, r model.Resource, c *store.Container) {
	name := r.ID.Key()
	if shape := primaryFor(c); shape != a.shape {
		a.shape = shape
		a.close()
	}
	a.moreActs = moreActsFor(c)
	a.ports = publishedPorts(c)
	if a.terminal.Main.Clicked(gtx) {
		a.run(e, r.ID, actTerminal, c, func() { e.Ops.OpenContainerShell(name) })
	}
	if a.terminal.More.Clicked(gtx) {
		open := !a.terminalPop.Open
		a.close()
		a.terminalPop.Open = open
	}
	if item, ok := a.terminalMenu.Clicked(gtx); ok {
		a.terminalPop.Open = false
		switch item {
		case 0:
			a.run(e, r.ID, actRestart, c, func() { e.Ops.RestartContainer(name) })
		case 1:
			a.run(e, r.ID, actPause, c, func() { e.Ops.PauseContainer(name) })
		case 2:
			a.run(e, r.ID, actStop, c, func() { e.Ops.StopContainer(name, 0) })
		}
	}
	if a.primary.Clicked(gtx) {
		switch primaryFor(c) {
		case primaryStart:
			a.run(e, r.ID, actStart, c, func() { e.Ops.StartContainer(name) })
		case primaryResume:
			a.run(e, r.ID, actResume, c, func() { e.Ops.ResumeContainer(name) })
		}
	}
	if a.logs.Clicked(gtx) {
		a.run(e, r.ID, actLogs, c, func() { e.Ops.OpenContainerLogs(name) })
	}
	if a.browser.Clicked(gtx) {
		switch len(a.ports) {
		case 0:
		case 1:
			port := a.ports[0]
			a.run(e, r.ID, actPort, c, func() { e.Ops.OpenContainerPort(name, port) })
		default:
			open := !a.browserPop.Open
			a.close()
			a.browserPop.Open = open
		}
	}
	if item, ok := a.browserMenu.Clicked(gtx); ok {
		a.browserPop.Open = false
		if item >= 0 && item < len(a.ports) {
			port := a.ports[item]
			a.run(e, r.ID, actPort, c, func() { e.Ops.OpenContainerPort(name, port) })
		}
	}
	if a.more.Clicked(gtx) {
		open := !a.morePop.Open
		a.close()
		a.morePop.Open = open
	}
	if item, ok := a.moreMenu.Clicked(gtx); ok {
		a.morePop.Open = false
		if item >= 0 && item < len(a.moreActs) {
			switch act := a.moreActs[item]; act {
			case actKill:
				a.run(e, r.ID, actKill, c, func() { e.Ops.KillContainer(name) })
			case actRemove, actRemoveVolumes:
				a.askRemove(e, r.ID, act, c)
			}
		}
	}
}

// askRemove confirms before removing. A running container is removed with
// force, which stops it first; the dialog says so.
func (a *acts) askRemove(e *env.Env, id model.ID, act actID, c *store.Container) {
	name := id.Key()
	running := c.State == "running" || c.State == "paused" || c.State == "restarting"
	volumes := act == actRemoveVolumes
	title, body, action := removeWords(name, running, volumes)
	e.Nav.Ask(env.Confirm{
		Title:  title,
		Body:   body,
		Action: action,
		Run: func() {
			a.run(e, id, act, c, func() { e.Ops.RemoveContainer(name, running, volumes) })
		},
	})
}

func (a *acts) layout(gtx layout.Context, e *env.Env, r model.Resource, c *store.Container) layout.Dimensions {
	th := e.Th
	pending := pendingOf(c, r.State) != ""
	if a.busy.act != actNone && a.busy.id == r.ID && c.State == a.busy.state {
		gtx.Execute(op.InvalidateCmd{At: a.busy.since.Add(busyLimit)})
	}
	children := make([]layout.FlexChild, 0, 4)
	switch primaryFor(c) {
	case primaryTerminal:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			stopping := pending || a.isBusy(e, r.ID, actRestart, c) || a.isBusy(e, r.ID, actPause, c) || a.isBusy(e, r.ID, actStop, c)
			items := []kit.MenuItem{
				{Icon: icons.RestartAlt, Label: "Restart", Disabled: stopping},
				{Icon: icons.Pause, Label: "Pause", Disabled: stopping},
				{Icon: icons.Stop, Label: "Stop", Disabled: stopping},
			}
			return a.terminalPop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if pending || a.isBusy(e, r.ID, actTerminal, c) {
					gtx = gtx.Disabled()
				}
				a.terminal.Kind, a.terminal.Icon, a.terminal.Label, a.terminal.Open = kit.PlaqueGold, icons.Terminal, "Open terminal", a.terminalPop.Open
				return a.terminal.Layout(gtx, th)
			}, func(gtx layout.Context) layout.Dimensions {
				return a.terminalMenu.Layout(gtx, th, items)
			})
		}))
	case primaryStart, primaryResume:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			label, act := "Start", actStart
			if primaryFor(c) == primaryResume {
				label, act = "Resume", actResume
			}
			a.primary.Kind, a.primary.Icon, a.primary.Label = kit.PlaqueGold, icons.PlayArrow, label
			a.primary.Busy = pending || a.isBusy(e, r.ID, act, c)
			return a.primary.Layout(gtx, th)
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		a.logs.Kind, a.logs.Icon, a.logs.Label = kit.PlaqueLine, icons.Description, "Logs"
		a.logs.Busy = a.isBusy(e, r.ID, actLogs, c)
		return a.logs.Layout(gtx, th)
	}))
	if len(a.ports) > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			items := make([]kit.MenuItem, len(a.ports))
			for i, port := range a.ports {
				items[i] = kit.MenuItem{Icon: icons.OpenInNew, Label: portLabel(port)}
			}
			return a.browserPop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				icon := icons.OpenInNew
				if len(a.ports) > 1 {
					icon = icons.ExpandMore
				}
				a.browser.Kind, a.browser.Icon, a.browser.Label = kit.PlaqueLine, icon, "Open in browser"
				a.browser.Busy = a.isBusy(e, r.ID, actPort, c)
				return a.browser.Layout(gtx, th)
			}, func(gtx layout.Context) layout.Dimensions {
				return a.browserMenu.Layout(gtx, th, items)
			})
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		removing := pending || a.isBusy(e, r.ID, actRemove, c) || a.isBusy(e, r.ID, actRemoveVolumes, c) || a.isBusy(e, r.ID, actKill, c)
		items := make([]kit.MenuItem, len(a.moreActs))
		for i, act := range a.moreActs {
			switch act {
			case actKill:
				items[i] = kit.MenuItem{Icon: icons.Cancel, Label: "Kill", Danger: true, Disabled: removing}
			case actRemove:
				items[i] = kit.MenuItem{Icon: icons.Delete, Label: "Remove", Danger: true, Disabled: removing}
			case actRemoveVolumes:
				items[i] = kit.MenuItem{Icon: icons.Delete, Label: "Remove with volumes", Danger: true, Disabled: removing}
			default:
				items[i] = kit.MenuItem{Divider: true}
			}
		}
		return a.morePop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			a.more.Kind, a.more.Icon, a.more.Description = kit.PlaqueLine, icons.MoreHoriz, "More actions"
			return a.more.Layout(gtx, th)
		}, func(gtx layout.Context) layout.Dimensions {
			return a.moreMenu.Layout(gtx, th, items)
		})
	}))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx, children...)
}

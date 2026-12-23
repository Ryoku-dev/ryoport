// Package acts says what can be done to each resource. The headers, the
// menus, the keys, the palette and the bar for several chosen rows are all
// drawn from it.
package acts

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/console"
	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/qmp"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/internal/vm"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

// The menu's groups, in order.
const (
	groupUse = iota
	groupPower
	groupChange
	groupPlace
	groupRemove
)

// For is what can be done to the resource or project id, best first.
func For(e *env.Env, id model.ID) []env.Act {
	acts := plain(e, id)
	if id.Kind().Hosted() {
		// a slip on a server costs more, so these ask from a button too
		for i, act := range acts {
			if act.Ask != "" {
				acts[i].Ask, acts[i].Run = "", func() { ask(e, act) }
			}
		}
	}
	return acts
}

func plain(e *env.Env, id model.ID) []env.Act {
	if e == nil || e.Snap == nil {
		return nil
	}
	if id.Kind() == model.KindProject {
		return project(e, id.Key())
	}
	r, ok := e.Snap.Resource(id)
	if !ok {
		return nil
	}
	switch r.Kind {
	case model.KindMachine:
		return machine(e, r)
	case model.KindPassthrough:
		return passthrough(e, r)
	case model.KindServer:
		return server(e, r)
	case model.KindConsole:
		return consoleActs(e, r)
	case model.KindContainer:
		return container(e, r)
	case model.KindHostedContainer, model.KindHostedMachine:
		return hosted(e, r)
	}
	return nil
}

// Find is the act of that id, ready to run.
func Find(acts []env.Act, id string) (env.Act, bool) {
	for _, act := range acts {
		if act.ID == id {
			return act, !act.Off()
		}
	}
	return env.Act{}, false
}

// Main runs the one act a double click stands for.
func Main(e *env.Env, id model.ID) {
	if act := MainOf(e, id); act.Run != nil {
		act.Run()
	}
}

// MainOf is the act Main runs, or none.
func MainOf(e *env.Env, id model.ID) env.Act {
	for _, act := range For(e, id) {
		if act.Place == env.AsMain && !act.Off() {
			return act
		}
	}
	return env.Act{}
}

// Key runs the act of that letter on every target. Where a slip would hurt
// it asks first.
func Key(e *env.Env, key string, targets []model.ID) bool {
	for _, act := range all(e, targets) {
		if act.Key == key {
			ask(e, act)
			return true
		}
	}
	return false
}

// Run runs one act of a resource the way its key does.
func Run(e *env.Env, id model.ID, name string) {
	for _, act := range For(e, id) {
		if act.ID == name {
			ask(e, act)
			return
		}
	}
}

func ask(e *env.Env, act env.Act) {
	switch {
	case act.Off():
		if e.Say != nil {
			e.Say(act.Label+": "+act.Why, true)
		}
	case act.Ask != "":
		e.Nav.Ask(env.Confirm{Title: act.Ask, Action: act.Label, Safe: !act.Danger, Run: act.Run})
	default:
		act.Run()
	}
}

// bulk are the acts that make sense for several rows at once.
var bulk = []string{"start", "restart", "stop", "pause", "run", "remove"}

// Bulk is what can be done to several rows together: each act runs on the
// rows that offer it, and one that stops something asks once for all.
func Bulk(e *env.Env, targets []model.ID) []env.Act {
	out := slices.DeleteFunc(all(e, targets), func(act env.Act) bool { return !slices.Contains(bulk, act.ID) })
	for i, act := range out {
		if act.Ask != "" {
			out[i].Ask, out[i].Run = "", func() { ask(e, act) }
		}
	}
	return out
}

// all merges the targets' acts: one act a kind, run on every target that can.
func all(e *env.Env, targets []model.ID) []env.Act {
	if len(targets) == 1 {
		return For(e, targets[0])
	}
	var out []env.Act
	runs := make(map[string][]func())
	names := make(map[string][]string)
	for _, target := range targets {
		for _, act := range plain(e, target) {
			if act.Off() || !slices.Contains(bulk, act.ID) {
				continue
			}
			if runs[act.ID] == nil {
				out = append(out, act)
			}
			runs[act.ID] = append(runs[act.ID], act.Run)
			names[act.ID] = append(names[act.ID], e.Snap.NameOf(target))
		}
	}
	slices.SortStableFunc(out, func(a, b env.Act) int { return slices.Index(bulk, a.ID) - slices.Index(bulk, b.ID) })
	for i := range out {
		act := &out[i]
		do, on := runs[act.ID], names[act.ID]
		act.Label = strings.TrimSuffix(act.Label, "…")
		act.Run = func() {
			for _, run := range do {
				run()
			}
		}
		switch act.ID {
		case "run":
			act.Label = "Run a command"
			act.Run = func() { e.Nav.Open(env.Draft{Kind: env.DraftRun, Targets: strings.Join(on, "\n")}) }
		case "remove":
			// Each kind asks for itself, so several would ask over each other.
			act.Label, act.Ask, act.Run = "Remove", "", func() { removeAll(e, targets) }
		case "stop", "restart":
			act.Ask = act.Label + " " + listed(on) + "?"
		}
	}
	return out
}

func listed(names []string) string {
	// where they all run is said once
	if _, where, ok := strings.Cut(names[0], " on "); ok && len(names) > 1 {
		where = " on " + where
		if !slices.ContainsFunc(names, func(name string) bool { return !strings.HasSuffix(name, where) }) {
			short := make([]string, len(names))
			for i, name := range names {
				short[i] = strings.TrimSuffix(name, where)
			}
			return listed(short) + where
		}
	}
	if len(names) > 6 {
		return strings.Join(names[:5], ", ") + " and " + strconv.Itoa(len(names)-5) + " more"
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func removeAll(e *env.Env, targets []model.ID) {
	var names []string
	for _, id := range targets {
		if k := id.Kind(); k == model.KindContainer || k == model.KindServer || k == model.KindConsole {
			names = append(names, id.Key())
		}
	}
	if len(names) == 0 {
		return
	}
	e.Nav.Ask(env.Confirm{
		Title:  "Remove " + strconv.Itoa(len(names)) + "?",
		Body:   "This removes " + listed(names) + ". Containers are stopped first and keep their volumes. Servers and consoles are only forgotten by this computer.",
		Action: "Remove " + strconv.Itoa(len(names)),
		Run: func() {
			for _, id := range targets {
				switch id.Kind() {
				case model.KindContainer:
					e.Ops.RemoveContainer(id.Key(), true, false)
				case model.KindServer:
					e.Ops.RemoveServer(id.Key())
				case model.KindConsole:
					e.Ops.RemoveConsole(id.Key())
				}
			}
		},
	})
}

func pin(e *env.Env, r model.Resource) env.Act {
	label := "Pin to the top"
	if r.Pinned {
		label = "Unpin"
	}
	return env.Act{ID: "pin", Label: label, Icon: icons.PushPin, Group: groupPlace, Run: func() { e.Ops.SetPinned(r.ID, !r.Pinned) }}
}

func machine(e *env.Env, r model.Resource) []env.Act {
	name := r.Name
	m := e.Snap.Machines[name]
	if job, making := e.Snap.JobFor(r.ID); making {
		if !job.Cancelable {
			return nil
		}
		return []env.Act{{ID: "cancel", Label: "Cancel", Icon: icons.Close, Place: env.AsButton, Run: func() { e.Ops.Cancel(job.ID) }}}
	}
	engine := e.Snap.Host.Engine
	on := r.State == model.StateRunning || r.State == model.StatePaused
	busy := r.State == model.StateStarting || r.State == model.StateStopping
	off := !on && !busy
	var acts []env.Act
	add := func(act env.Act) { acts = append(acts, act) }
	needs := func(ok bool, why string) string {
		if ok {
			return ""
		}
		return why
	}
	const stopFirst = "shut it down first"
	noEngine := needs(engine.Ready, "the VM engine isn't ready")
	installed := needs(m != nil && m.Installed, "it has no disk yet")
	settled := needs(!busy, "wait until it has settled")

	switch {
	case off:
		add(env.Act{ID: "start", Label: "Start", Icon: icons.PlayArrow, Key: "S", Place: env.AsMain, Group: groupUse, Why: noEngine, Run: func() { e.Ops.Start(name, store.StartDisplay(e.Snap), false) }})
		spice := noEngine
		if spice == "" {
			spice = needs(engine.Spice, "no SPICE viewer is installed")
		}
		if store.StartDisplay(e.Snap) != vm.DisplayWindow {
			add(env.Act{ID: "start-window", Label: "Start in a window", Icon: icons.DesktopWindows, Group: groupUse, Why: noEngine, Run: func() { e.Ops.Start(name, vm.DisplayWindow, false) }})
		}
		if store.StartDisplay(e.Snap) != vm.DisplaySpice {
			add(env.Act{ID: "start-spice", Label: "Start with SPICE (shared clipboard)", Icon: icons.ScreenShare, Group: groupUse, Why: spice, Run: func() { e.Ops.Start(name, vm.DisplaySpice, false) }})
		}
		if store.StartDisplay(e.Snap) != vm.DisplayHeadless {
			add(env.Act{ID: "start-headless", Label: "Start in the background, no window", Icon: icons.Terminal, Group: groupUse, Why: noEngine, Run: func() { e.Ops.Start(name, vm.DisplayHeadless, false) }})
		}
		add(env.Act{ID: "start-disposable", Label: "Start and throw away what it writes", Icon: icons.ContentCut, Group: groupUse, Why: cmp.Or(noEngine, installed), Run: func() { e.Ops.Start(name, vm.DisplayWindow, true) }})
	case on:
		open := env.Act{ID: "open", Label: "Open", Icon: icons.DesktopWindows, Key: "O", Place: env.AsMain, Group: groupUse, Run: func() { e.Ops.Primary(r.ID) }}
		take := env.Act{ID: "take", Label: "Take control", Icon: icons.Person, Key: "O", Place: env.AsMain, Group: groupUse, Run: func() { e.Ops.TakeControl(name) }}
		switch {
		case m == nil || m.Control.Holder == control.Nobody:
			add(open)
		case m.Control.Holder == control.Person:
			label := "Give back control"
			if m.Control.Agent != "" {
				label = "Give back to " + m.Control.Agent
			}
			add(env.Act{ID: "give", Label: label, Icon: icons.SmartToy, Key: "G", Place: env.AsMain, Group: groupUse, Run: func() { e.Ops.GiveControlBack(name) }})
			open.Place = env.AsButton
			add(open)
		case e.Nav.Shows(r.ID):
			add(take)
		default:
			// an agent drives it: opening it is to look, on its page
			open.Label, open.Icon = "Watch", icons.Visibility
			open.Run = func() { e.Nav.Select(r.ID); e.Nav.SetTab(model.KindMachine, "Overview") }
			take.Place, take.Key = env.InMenu, ""
			add(open)
			add(take)
		}
		terminal := env.Act{ID: "terminal", Label: "Terminal", Icon: icons.Terminal, Key: "T", Place: env.AsButton, Group: groupUse, Why: needs(m != nil && m.SSHReady, "SSH isn't answering in it yet"), Run: func() { e.Ops.OpenSSH(name) }}
		if terminal.Off() && m != nil && m.Serial {
			// the serial console answers from the first line of the boot
			terminal.Why, terminal.Run = "", func() { e.Ops.OpenSerial(name) }
		}
		add(terminal)
		if m != nil && m.SSHReady && m.SSH != "" {
			command := SSHCommand(m)
			add(env.Act{ID: "copy-ssh", Label: "Copy the SSH command", Icon: icons.ContentCopy, Group: groupUse, Run: func() { e.Nav.Copy(command, command) }})
		}
		if m != nil && m.Serial {
			add(env.Act{ID: "serial", Label: "Serial console", Icon: icons.SettingsEthernet, Group: groupUse, Run: func() { e.Ops.OpenSerial(name) }})
		}
		add(env.Act{ID: "restart", Label: "Restart", Icon: icons.RestartAlt, Key: "R", Place: env.AsButton, Group: groupPower, Ask: "Restart " + name + "?", Run: func() { e.Ops.Restart(name) }})
		if r.State == model.StatePaused {
			add(env.Act{ID: "pause", Label: "Resume", Icon: icons.PlayArrow, Key: "P", Place: env.AsButton, Group: groupPower, Run: func() { e.Ops.Power(name, qmp.PowerResume) }})
		} else {
			add(env.Act{ID: "pause", Label: "Pause", Icon: icons.Pause, Key: "P", Group: groupPower, Run: func() { e.Ops.Power(name, qmp.PowerPause) }})
		}
		add(env.Act{ID: "stop", Label: "Shut down", Icon: icons.Stop, Key: "S", Place: env.AsButton, Group: groupPower, Ask: "Shut down " + name + "?", Run: func() { e.Ops.Stop(name, false) }})
	}
	if on || busy {
		place := env.InMenu
		if busy {
			place = env.AsButton
		}
		add(env.Act{ID: "force", Label: "Force off…", Icon: icons.StopCircle, Place: place, Danger: true, Group: groupPower, Run: func() {
			e.Nav.Ask(env.Confirm{Title: "Force " + name + " off?", Body: "This cuts its power. Anything not saved inside it is lost.", Action: "Force off", Run: func() { e.Ops.Stop(name, true) }})
		}})
	}

	cycle := ""
	if on {
		cycle = " It is shut down for that and started again, which takes about a minute."
	}
	add(env.Act{ID: "snapshot", Label: "Take a snapshot…", Icon: icons.Backup, Key: "B", Group: groupChange, Place: placeIf(off), Why: cmp.Or(settled, installed), Run: func() {
		e.Nav.AskText(env.Prompt{
			Title: "Take a snapshot of " + name, Body: "A snapshot keeps the disk as it is now, so you can go back to it." + cycle,
			Label: "Name", Value: e.Now.Format("2006-01-02-1504"), Action: "Take snapshot", Check: checkTag(m),
			Run: func(tag string) { e.Ops.CreateSnapshot(name, tag) },
		})
	}})
	if m != nil {
		if kept := Snapshots(m); len(kept) > 0 {
			add(env.Act{ID: "rollback", Label: "Go back to the last snapshot…", Icon: icons.Restore, Group: groupChange, Why: settled, Run: func() { GoBack(e, r, kept[0].Name) }})
		}
	}
	add(env.Act{ID: "clone", Label: "Clone…", Icon: icons.FilterNone, Key: "C", Group: groupChange, Why: cmp.Or(settled, installed), Run: func() {
		body := "The copy gets its own disk. Its forwarded ports are left out, so both can run at once."
		if on {
			body += " " + name + " is shut down while its disk is copied and started again after."
		}
		e.Nav.AskText(env.Prompt{
			Title: "Clone " + name, Body: body, Label: "Name of the copy", Value: free(e, name+"-copy"), Action: "Clone", Check: checkName(e, ""),
			Run: func(as string) {
				e.Ops.Clone(name, as)
				e.Nav.Select(model.NewID(model.KindMachine, as))
			},
		})
	}})
	add(env.Act{ID: "settings", Label: "Change its hardware", Icon: icons.Tune, Key: "E", Group: groupChange, Run: func() {
		e.Nav.Select(r.ID)
		e.Nav.SetTab(model.KindMachine, "Hardware")
	}})
	add(env.Act{ID: "rename", Label: "Rename…", Icon: icons.Edit, Group: groupChange, Why: needs(off && m != nil, stopFirst), Run: func() {
		e.Nav.AskText(env.Prompt{Title: "Rename " + name, Label: "New name", Value: name, Action: "Rename", Check: checkName(e, name), Run: func(as string) {
			if as != name {
				e.Ops.Rename(name, as)
			}
		}})
	}})
	add(env.Act{ID: "template", Label: "Make a template…", Icon: icons.Album, Group: groupChange, Why: cmp.Or(needs(off, stopFirst), installed), Run: func() {
		e.Nav.AskText(env.Prompt{
			Title: "Make a template from " + name, Body: "A template is a starting point for new machines. " + name + " itself does not change.",
			Label: "Name of the template", Value: name + "-template", Action: "Make template", Check: validName,
			Run: func(as string) { e.Ops.MakeTemplate(name, as) },
		})
	}})
	seal := env.Act{ID: "seal", Label: "Keep a clean copy to go back to", Icon: icons.Lock, Group: groupChange, Why: cmp.Or(needs(off, stopFirst), installed), Run: func() { e.Ops.Seal(name) }}
	if r.Sealed {
		seal.Label, seal.Icon = "Go back to the clean copy…", icons.LockOpen
		seal.Run = func() {
			e.Nav.Ask(env.Confirm{Title: "Go back to the clean copy of " + name + "?", Body: "Everything it wrote since the clean copy was made is lost.", Action: "Go back", Run: func() { e.Ops.RestoreSeal(name) }})
		}
	}
	add(seal)
	add(env.Act{ID: "folder", Label: "Open its folder", Icon: icons.FolderOpen, Key: "F", Group: groupPlace, Why: needs(m != nil, "it has no folder yet"), Run: func() { e.Ops.OpenFolder(name) }})
	add(pin(e, r))
	add(env.Act{ID: "delete", Label: "Delete…", Icon: icons.Delete, Key: "Del", Danger: true, Group: groupRemove, Why: needs(off, stopFirst), Run: func() {
		e.Nav.Ask(env.Confirm{Title: "Delete " + name + "?", Body: deleteWords(m), Action: "Delete " + name, TypeToConfirm: name, Run: func() { e.Ops.Delete(name, false) }})
	}})
	return acts
}

// GoBack asks before a machine's disk becomes what it was in a snapshot.
func GoBack(e *env.Env, r model.Resource, tag string) {
	body := "Everything " + r.Name + " wrote since is lost."
	if r.State == model.StateRunning || r.State == model.StatePaused {
		body += " It is switched off for that and started again."
	}
	e.Nav.Ask(env.Confirm{Title: "Go back to " + tag + "?", Body: body, Action: "Go back", Run: func() { e.Ops.RestoreSnapshot(r.Name, tag) }})
}

// Snapshots are the ones the reader took, newest first: the one the clean copy
// is kept in is not theirs.
func Snapshots(m *store.Machine) []vm.Snapshot {
	return slices.DeleteFunc(slices.Clone(m.Snapshots), func(s vm.Snapshot) bool { return s.Name == "sealed" })
}

// StopAll shuts down everything of a kind that runs, after asking. It is off
// while less than two of them do.
func StopAll(e *env.Env, kind model.Kind) (env.Act, bool) {
	var ids []model.ID
	for _, r := range e.Snap.Resources {
		if r.Kind == kind && r.State.Tone() == model.ToneAlive {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) < 2 {
		return env.Act{}, false
	}
	stop, ok := Find(all(e, ids), "stop")
	asks := stop
	asks.Run = func() { ask(e, stop) }
	return asks, ok
}

func placeIf(button bool) env.Place {
	if button {
		return env.AsButton
	}
	return env.InMenu
}

func deleteWords(m *store.Machine) string {
	body, verb := "Its disk", " is"
	if m != nil {
		if m.DiskUsed > 0 {
			body = "Its " + format.Bytes(m.DiskUsed) + " disk"
		}
		switch n := len(m.Snapshots); {
		case n == 1:
			body, verb = body+" and its snapshot", " are"
		case n > 1:
			body, verb = body+" and its "+strconv.Itoa(n)+" snapshots", " are"
		}
	}
	return body + verb + " deleted with it. It cannot be brought back."
}

// SSHCommand logs in to a running machine from a terminal of one's own.
func SSHCommand(m *store.Machine) string {
	command := "ssh -p " + m.SSH + " "
	if m.SSHUser != "" {
		command += m.SSHUser + "@"
	}
	return command + "localhost"
}

func validName(name string) string {
	if !vm.ValidName(name) {
		return "Use letters, numbers, dots, dashes or underscores."
	}
	return ""
}

func checkName(e *env.Env, but string) func(string) string {
	return func(name string) string {
		if problem := validName(name); problem != "" {
			return problem
		}
		if name != but && e.Snap.Machines[name] != nil {
			return "There is a machine with that name already."
		}
		return ""
	}
}

func checkTag(m *store.Machine) func(string) string {
	return func(tag string) string {
		if tag == "" {
			return "Give it a name."
		}
		if m != nil && slices.ContainsFunc(m.Snapshots, func(s vm.Snapshot) bool { return s.Name == tag }) {
			return "There is a snapshot with that name already."
		}
		return ""
	}
}

func free(e *env.Env, name string) string {
	for i, base := 2, name; e.Snap.Machines[name] != nil; i++ {
		name = base + "-" + strconv.Itoa(i)
	}
	return name
}

func passthrough(e *env.Env, r model.Resource) []env.Act {
	name := r.Name
	var acts []env.Act
	noGPU := ""
	if !e.Snap.GPU.Ready {
		noGPU = "the graphics card isn't ready to hand over"
	}
	if r.State == model.StateRunning {
		acts = append(acts,
			env.Act{ID: "open", Label: "Open", Icon: icons.ScreenShare, Key: "O", Place: env.AsMain, Group: groupUse, Why: noGPU, Run: func() { e.Ops.StartPassthrough(name) }},
			env.Act{ID: "stop", Label: "Shut down", Icon: icons.Stop, Key: "S", Place: env.AsButton, Group: groupPower, Ask: "Shut down " + name + "?", Run: func() { e.Ops.StopPassthrough(name) }},
		)
	} else {
		acts = append(acts, env.Act{ID: "start", Label: "Start", Icon: icons.PlayArrow, Key: "S", Place: env.AsMain, Group: groupUse, Why: noGPU, Run: func() { e.Ops.StartPassthrough(name) }})
	}
	disk := 0
	if p := e.Snap.Passthrough[name]; p != nil {
		disk = p.DiskGB
	}
	return append(acts,
		env.Act{ID: "gpu", Label: "Graphics card settings", Icon: icons.DeveloperBoard, Place: env.AsButton, Group: groupChange, Run: func() { e.Ops.OpenHubGPU() }},
		pin(e, r),
		env.Act{ID: "forget", Label: "Remove, keep the disk…", Icon: icons.Delete, Danger: true, Group: groupRemove, Run: func() {
			e.Nav.Ask(env.Confirm{Title: "Remove " + name + "?", Body: "Ryoport forgets this machine but keeps its disk, so it can be brought back.", Action: "Remove and keep the disk", Run: func() { e.Ops.RemovePassthrough(name, false) }})
		}},
		env.Act{ID: "delete", Label: "Delete with its disk…", Icon: icons.Delete, Key: "Del", Danger: true, Group: groupRemove, Run: func() {
			e.Nav.Ask(env.Confirm{Title: "Delete " + name + " and its disk?", Body: fmt.Sprintf("This deletes the machine and its %d GB disk. It cannot be brought back.", disk), Action: "Delete " + name + " and its disk", TypeToConfirm: name, Run: func() { e.Ops.RemovePassthrough(name, true) }})
		}},
	)
}

func server(e *env.Env, r model.Resource) []env.Act {
	alias := r.ID.Key()
	s := e.Snap.Servers[alias]
	needsPassword := r.State == model.StateNeedsAuth
	connect := env.Act{ID: "connect", Label: "Connect", Icon: icons.Terminal, Key: "T", Place: env.AsMain, Group: groupUse, Run: func() { e.Ops.Connect(alias) }}
	password := env.Act{ID: "password", Label: "Enter password", Icon: icons.Key, Group: groupChange, Run: func() { e.Nav.AskPassword(r.ID) }}
	if needsPassword {
		connect.Place, password.Place, password.Group = env.AsButton, env.AsMain, groupUse
	}
	acts := []env.Act{connect}
	if needsPassword {
		acts = []env.Act{password, connect}
	}
	address := "ssh " + alias
	acts = append(acts,
		env.Act{ID: "files", Label: "Files", Icon: icons.FolderOpen, Key: "F", Place: env.AsButton, Group: groupUse, Run: func() { e.Ops.OpenFiles(alias) }},
		env.Act{ID: "run", Label: "Run a command…", Icon: icons.KeyboardReturn, Key: "R", Place: env.AsButton, Group: groupUse, Run: func() { e.Nav.Open(env.Draft{Kind: env.DraftRun, Targets: alias}) }},
		env.Act{ID: "copy-ssh", Label: "Copy the SSH command", Icon: icons.ContentCopy, Group: groupUse, Run: func() { e.Nav.Copy(address, address) }},
		env.Act{ID: "edit", Label: "Edit", Icon: icons.Edit, Key: "E", Group: groupChange, Run: func() { e.Nav.Open(env.Draft{Kind: env.DraftServer, Target: r.ID}) }},
		env.Act{ID: "tunnel", Label: "Open a tunnel", Icon: icons.SwapHoriz, Group: groupChange, Run: func() { e.Nav.Select(r.ID); e.Nav.SetTab(model.KindServer, "Tunnels"); e.Nav.FocusTunnel() }},
		env.Act{ID: "hostkey", Label: "Forget its host key", Icon: icons.VpnKey, Group: groupChange, Run: func() {
			e.Nav.Ask(env.Confirm{Title: "Forget the host key of " + alias + "?", Body: "Do this only when you know the server was reinstalled. The next connection shows its new key and asks you to trust it.", Action: "Forget host key", Run: func() { e.Ops.ForgetHostKey(alias) }})
		}},
	)
	if s != nil && s.Auth == "password" && !needsPassword {
		acts = append(acts, env.Act{ID: "clear-password", Label: "Forget its password", Icon: icons.LockOpen, Group: groupChange, Run: func() { e.Ops.ClearPassword(alias) }})
	}
	return append(acts, pin(e, r),
		env.Act{ID: "remove", Label: "Remove…", Icon: icons.Delete, Key: "Del", Danger: true, Group: groupRemove, Run: func() {
			e.Nav.Ask(env.Confirm{Title: "Remove " + alias + "?", Body: "Its entry leaves your SSH configuration. The server itself is not touched, and you can undo this.", Action: "Remove " + alias, Run: func() { e.Ops.RemoveServer(alias) }})
		}},
	)
}

func consoleActs(e *env.Env, r model.Resource) []env.Act {
	id := r.ID.Key()
	var profile console.Profile
	var reach *console.Reach
	if c := e.Snap.Consoles[id]; c != nil {
		profile, reach = c.Profile, c.Reach
	}
	acts := []env.Act{
		{ID: "connect", Label: "Connect", Icon: icons.OpenInNew, Key: "T", Place: env.AsMain, Group: groupUse, Why: ConsoleBlocker(e.Snap.Host.Consoles, profile, reach), Run: func() { e.Ops.OpenConsole(id) }},
		{ID: "edit", Label: "Edit", Icon: icons.Edit, Key: "E", Place: env.AsButton, Group: groupChange, Run: func() { e.Nav.Open(env.Draft{Kind: env.DraftConsole, Target: r.ID}) }},
	}
	if profile.Kind == "rdp" || profile.Kind == "vnc" {
		acts = append(acts, env.Act{ID: "password", Label: "Set its password", Icon: icons.Key, Group: groupChange, Run: func() { e.Nav.AskPassword(r.ID) }})
		if profile.Auth != "" {
			acts = append(acts, env.Act{ID: "clear-password", Label: "Forget its password", Icon: icons.LockOpen, Group: groupChange, Run: func() { e.Ops.ClearConsolePassword(id) }})
		}
	}
	return append(acts, pin(e, r),
		env.Act{ID: "remove", Label: "Remove…", Icon: icons.Delete, Key: "Del", Danger: true, Group: groupRemove, Run: func() {
			e.Nav.Ask(env.Confirm{Title: "Remove " + r.Name + "?", Body: "Ryoport forgets how to reach it. The device itself is not touched, and you can undo this.", Action: "Remove " + r.Name, Run: func() { e.Ops.RemoveConsole(id) }})
		}},
	)
}

// ConsoleBlocker is why a console cannot be opened now, or nothing.
func ConsoleBlocker(caps console.Caps, profile console.Profile, reach *console.Reach) string {
	if profile.Kind == "serial" && reach != nil && !reach.Up && strings.HasPrefix(reach.Error, "device not present:") {
		return "it isn't plugged in"
	}
	if ConsoleClient(caps, profile.Kind) {
		return ""
	}
	if advice := strings.TrimSpace(caps.Advice[profile.Kind]); advice != "" {
		return advice
	}
	return "no client for it is installed"
}

// ConsoleClient reports whether this computer has a client for that kind.
func ConsoleClient(caps console.Caps, kind string) bool {
	switch kind {
	case "serial":
		return caps.Serial
	case "telnet":
		return caps.Telnet
	case "rdp":
		return caps.RDP
	case "vnc":
		return caps.VNC
	}
	return false
}

func container(e *env.Env, r model.Resource) []env.Act {
	name := r.ID.Key()
	c := e.Snap.Containers[name]
	if c == nil {
		return nil
	}
	settling := ""
	if r.State == model.StateStopping || r.State == model.StateStarting && c.State != "running" {
		settling = "wait until it has settled"
	}
	up := c.State == "running" || c.State == "restarting"
	paused := c.State == "paused"
	var acts []env.Act
	add := func(act env.Act) { acts = append(acts, act) }
	switch {
	case up:
		add(env.Act{ID: "terminal", Label: "Terminal", Icon: icons.Terminal, Key: "T", Place: env.AsMain, Group: groupUse, Why: settling, Run: func() { e.Ops.OpenContainerShell(name) }})
	case paused:
		add(env.Act{ID: "pause", Label: "Resume", Icon: icons.PlayArrow, Key: "P", Place: env.AsMain, Group: groupPower, Why: settling, Run: func() { e.Ops.ResumeContainer(name) }})
	default:
		add(env.Act{ID: "start", Label: "Start", Icon: icons.PlayArrow, Key: "S", Place: env.AsMain, Group: groupPower, Why: settling, Run: func() { e.Ops.StartContainer(name) }})
	}
	add(env.Act{ID: "logs", Label: "Logs", Icon: icons.Description, Key: "L", Group: groupUse, Run: func() {
		e.Nav.Select(r.ID)
		e.Nav.SetTab(model.KindContainer, "Logs")
	}})
	if up {
		for i, port := range WebPorts(c) {
			key, place := "", env.InMenu
			if i == 0 {
				key, place = "O", env.AsButton
			}
			add(env.Act{ID: "browser-" + strconv.Itoa(port.HostPort), Label: "Open :" + strconv.Itoa(port.HostPort), Icon: icons.OpenInNew, Key: key, Place: place, Group: groupUse, Run: func() { e.Ops.OpenContainerPort(name, port) }})
		}
	}
	if up || paused {
		add(env.Act{ID: "restart", Label: "Restart", Icon: icons.RestartAlt, Key: "R", Place: env.AsButton, Group: groupPower, Why: settling, Ask: "Restart " + name + "?", Run: func() { e.Ops.RestartContainer(name) }})
		add(env.Act{ID: "stop", Label: "Stop", Icon: icons.Stop, Key: "S", Place: env.AsButton, Group: groupPower, Why: settling, Ask: "Stop " + name + "?", Run: func() { e.Ops.StopContainer(name, 0) }})
	}
	if up {
		add(env.Act{ID: "pause", Label: "Pause", Icon: icons.Pause, Key: "P", Group: groupPower, Why: settling, Run: func() { e.Ops.PauseContainer(name) }})
		add(env.Act{ID: "terminal-logs", Label: "Follow the logs in a terminal", Icon: icons.Terminal, Group: groupUse, Run: func() { e.Ops.OpenContainerLogs(name) }})
	}
	if up || paused {
		add(env.Act{ID: "force", Label: "Kill…", Icon: icons.StopCircle, Danger: true, Group: groupPower, Run: func() {
			e.Nav.Ask(env.Confirm{Title: "Kill " + name + "?", Body: "It ends at once, without a chance to save what it is doing.", Action: "Kill " + name, Run: func() { e.Ops.KillContainer(name) }})
		}})
	}
	if project := c.Compose.Project; project != "" {
		add(env.Act{ID: "project", Label: "Show the project " + project, Icon: icons.Hub, Group: groupPlace, Run: func() { e.Nav.Select(model.NewID(model.KindProject, project)) }})
	}
	add(env.Act{ID: "copy-id", Label: "Copy its ID", Icon: icons.ContentCopy, Group: groupPlace, Run: func() { e.Nav.Copy("the ID", c.ID) }})
	add(pin(e, r))
	verb := "It is removed. "
	if up || paused {
		verb = "It is stopped and removed. "
	}
	add(env.Act{ID: "remove", Label: "Remove…", Icon: icons.Delete, Key: "Del", Danger: true, Group: groupRemove, Run: func() {
		e.Nav.Ask(env.Confirm{Title: "Remove " + name + "?", Body: verb + "Its volumes stay.", Action: "Remove " + name, Run: func() { e.Ops.RemoveContainer(name, up || paused, false) }})
	}})
	add(env.Act{ID: "remove-volumes", Label: "Remove with its unnamed volumes…", Icon: icons.Delete, Danger: true, Group: groupRemove, Run: func() {
		e.Nav.Ask(env.Confirm{Title: "Remove " + name + "?", Body: verb + "The unnamed volumes it made are deleted too. Named volumes stay.", Action: "Remove with volumes", Run: func() { e.Ops.RemoveContainer(name, up || paused, true) }})
	}})
	return acts
}

// notWeb are ports of services a browser cannot talk to.
var notWeb = []int{21, 22, 23, 25, 53, 110, 143, 389, 465, 587, 636, 993, 995, 1433, 1521, 1883, 2181, 3306, 3389, 4222, 5432, 5672, 5900, 6379, 6380, 6432, 8883, 9042, 9092, 11211, 26379, 27017, 33060}

// WebPorts are the published ports a browser may open, once each.
func WebPorts(c *store.Container) []docker.Port {
	var out []docker.Port
	for _, port := range c.Ports {
		if !port.Published() || port.Protocol == "udp" || slices.Contains(notWeb, port.ContainerPort) {
			continue
		}
		if !slices.ContainsFunc(out, func(have docker.Port) bool { return have.HostPort == port.HostPort }) {
			out = append(out, port)
		}
	}
	return out
}

// Services are the containers of a compose project, by service name.
func Services(s *store.Snapshot, project string) []model.Resource {
	var out []model.Resource
	for _, r := range s.Resources {
		if r.Kind == model.KindContainer && r.Group == project {
			out = append(out, r)
		}
	}
	return out
}

func project(e *env.Env, name string) []env.Act {
	services := Services(e.Snap, name)
	if len(services) == 0 {
		return nil
	}
	up, settling := 0, ""
	folder, file := "", ""
	for _, r := range services {
		c := e.Snap.Containers[r.ID.Key()]
		if c == nil {
			continue
		}
		if c.State == "running" || c.State == "restarting" || c.State == "paused" {
			up++
		}
		if r.State == model.StateStopping {
			settling = "wait until it has settled"
		}
		if c.Compose.WorkingDir != "" {
			folder = c.Compose.WorkingDir
		}
		if len(c.Compose.Files) > 0 {
			file = c.Compose.Files[0]
		}
	}
	unknown := func(path string) string {
		if path == "" {
			return "Docker doesn't say where it is"
		}
		return ""
	}
	do := func(action store.ProjectAction) func() { return func() { e.Ops.Project(name, action) } }
	var acts []env.Act
	if up < len(services) {
		label := "Start all"
		if up > 0 {
			label = "Start the rest"
		}
		acts = append(acts, env.Act{ID: "start", Label: label, Icon: icons.PlayArrow, Key: "S", Place: env.AsMain, Group: groupPower, Why: settling, Run: do(store.ProjectStart)})
	}
	if up > 0 {
		key := "S"
		if up < len(services) {
			key = ""
		}
		acts = append(acts,
			env.Act{ID: "restart", Label: "Restart all", Icon: icons.RestartAlt, Key: "R", Place: env.AsButton, Group: groupPower, Why: settling, Ask: "Restart all of " + name + "?", Run: do(store.ProjectRestart)},
			env.Act{ID: "stop", Label: "Stop all", Icon: icons.Stop, Key: key, Place: env.AsButton, Group: groupPower, Why: settling, Ask: "Stop all of " + name + "?", Run: do(store.ProjectStop)},
		)
	}
	id := model.NewID(model.KindProject, name)
	return append(acts,
		env.Act{ID: "logs", Label: "Logs", Icon: icons.Description, Key: "L", Group: groupUse, Run: func() {
			e.Nav.Select(id)
			e.Nav.SetTab(model.KindProject, "Logs")
		}},
		env.Act{ID: "update", Label: "Pull newer images and update", Icon: icons.Update, Group: groupChange, Why: unknown(folder), Run: do(store.ProjectUpdate)},
		env.Act{ID: "file", Label: "Open the compose file", Icon: icons.Edit, Key: "E", Group: groupChange, Why: unknown(file), Run: func() { e.Ops.OpenComposeFile(name) }},
		env.Act{ID: "folder", Label: "Open its folder", Icon: icons.FolderOpen, Key: "F", Group: groupPlace, Why: unknown(folder), Run: func() { e.Ops.OpenProjectFolder(name) }},
		env.Act{ID: "remove", Label: "Remove all…", Icon: icons.Delete, Key: "Del", Danger: true, Group: groupRemove, Run: func() {
			e.Nav.Ask(env.Confirm{
				Title: "Remove the containers of " + name + "?", Body: fmt.Sprintf("Its %d containers are stopped and removed. Volumes, images and the compose file stay, so docker compose up brings it back.", len(services)),
				Action: "Remove " + strconv.Itoa(len(services)) + " containers", TypeToConfirm: name, Run: do(store.ProjectRemove),
			})
		}},
	)
}

// Uptime is how long a resource has been up, or zero when it is not known.
func Uptime(e *env.Env, r model.Resource) time.Duration {
	key := r.ID.Key()
	switch r.Kind {
	case model.KindMachine:
		if m := e.Snap.Machines[key]; m != nil && m.Running && m.Stats != nil && m.Stats.UptimeS != nil {
			return time.Duration(*m.Stats.UptimeS) * time.Second
		}
	case model.KindServer:
		if s := e.Snap.Servers[key]; s != nil && s.Probe != nil && s.Probe.OK && r.State != model.StateOffline {
			return time.Duration(s.Probe.UptimeS) * time.Second
		}
	case model.KindHostedContainer, model.KindHostedMachine:
		h, ok := e.Snap.Hosted(r.ID)
		if ok && h.Guest != nil {
			return time.Duration(h.Guest.Uptime) * time.Second
		}
		if ok {
			return engineUptime(h.Since())
		}
	case model.KindContainer:
		if c := e.Snap.Containers[key]; c != nil && c.State == "running" && !c.StartedAt.IsZero() {
			return max(0, e.Now.Sub(c.StartedAt))
		}
	}
	return 0
}

// engineUptime reads how Docker and Podman say it: "Up 3 days", "Up About an
// hour".
func engineUptime(status string) time.Duration {
	words := strings.Fields(strings.ToLower(status))
	if len(words) < 3 || words[0] != "up" {
		return 0
	}
	words = words[1:]
	if words[0] == "about" {
		words = words[1:]
	}
	if len(words) < 2 {
		return 0
	}
	n, err := strconv.Atoi(words[0])
	if err != nil {
		n = 1 // "a minute", "an hour"
	}
	const day = 24 * time.Hour
	for unit, long := range map[string]time.Duration{"second": time.Second, "minute": time.Minute, "hour": time.Hour, "day": day, "week": 7 * day, "month": 30 * day, "year": 365 * day} {
		if strings.HasPrefix(words[1], unit) {
			return time.Duration(n) * long
		}
	}
	return 0
}

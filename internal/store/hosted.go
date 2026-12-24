package store

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
)

// Proxmox is the engine of a guest Proxmox answers for. The others are read
// over SSH.
const Proxmox = "proxmox"

// Hosted is a container or a machine that a server runs, whoever runs it there.
type Hosted struct {
	ID    model.ID
	Alias string
	remote.Hosted
	// Guest is what Proxmox says of it, nil for one of another engine.
	Guest *remote.Guest
}

// HostedOn is what server runs or could, containers first.
func HostedOn(server *Server) []Hosted {
	if server == nil || server.Probe == nil || !server.Probe.OK {
		return nil
	}
	var out []Hosted
	for _, guest := range server.Probe.Guests {
		kind := model.KindHostedContainer
		if guest.Engine == remote.Libvirt {
			kind = model.KindHostedMachine
		}
		out = append(out, Hosted{ID: model.NewID(kind, server.Alias+"/"+guest.Engine+"/"+guest.Name), Alias: server.Alias, Hosted: guest})
	}
	for _, guest := range server.Guests {
		kind, what := model.KindHostedMachine, i18n.T("Machine")
		if guest.Type == "lxc" {
			kind, what = model.KindHostedContainer, "LXC"
		}
		state := strings.ToLower(guest.Status)
		if state == "stopped" {
			state = "off"
		}
		out = append(out, Hosted{
			ID: model.NewID(kind, server.Alias+"/"+Proxmox+"/"+strconv.Itoa(guest.VMID)), Alias: server.Alias, Guest: &guest,
			Hosted: remote.Hosted{Engine: Proxmox, Name: cmp.Or(guest.Name, strconv.Itoa(guest.VMID)), State: state, Detail: fmt.Sprintf("%s %d", what, guest.VMID)},
		})
	}
	slices.SortStableFunc(out, func(a, b Hosted) int { return strings.Compare(string(a.ID.Kind()), string(b.ID.Kind())) })
	return out
}

// Hosted is what id names on its server.
//
// ponytail: it goes through all of one server's, at most 200 and a few guests;
// keep them by id in the snapshot if a list of thousands is ever wanted.
func (s *Snapshot) Hosted(id model.ID) (Hosted, bool) {
	for _, h := range HostedOn(s.Servers[id.Host()]) {
		if h.ID == id {
			return h, true
		}
	}
	return Hosted{}, false
}

// NameOf is what the reader calls id, with its server for what runs on one.
func (s *Snapshot) NameOf(id model.ID) string {
	name := id.Key()
	if r, ok := s.Resource(id); ok {
		name = r.Name
	}
	if host := id.Host(); host != "" {
		name += i18n.Tf(" on %s", host)
	}
	return name
}

// About is a container's image, or what Proxmox calls the guest.
func (h Hosted) About() string { about, _, _ := strings.Cut(h.Detail, ", "); return about }

// Since is how long it has been so, in the engine's words: "Up 3 days".
func (h Hosted) Since() string {
	if h.Guest != nil && h.Guest.Uptime > 0 {
		return "Up " + upFor(time.Duration(h.Guest.Uptime)*time.Second)
	}
	_, since, _ := strings.Cut(h.Detail, ", ")
	return sentenceStart(strings.TrimSuffix(since, " (healthy)"))
}

func upFor(d time.Duration) string {
	switch {
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + " min"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d.Hours())) + " hours"
	}
	return strconv.Itoa(int(d.Hours()/24)) + " days"
}

// Command is what its server is told to do one act on it.
func (h Hosted) Command(action string) (string, error) {
	if h.Guest == nil {
		return remote.HostedCommand(h.Engine, h.Name, action)
	}
	tool := map[string]string{"qemu": "qm", "lxc": "pct"}[h.Guest.Type]
	verb := map[string]string{"info": "config", "shell": map[string]string{"qm": "terminal", "pct": "enter"}[tool]}[action]
	if tool == "" || verb == "" {
		return "", errors.New(i18n.T("unknown act"))
	}
	return tool + " " + verb + " " + strconv.Itoa(h.Guest.VMID), nil
}

func hostedState(state string) model.State {
	switch state {
	case "running":
		return model.StateRunning
	case "paused":
		return model.StatePaused
	case "unhealthy":
		return model.StateDegraded
	case "failed", "dead":
		return model.StateError
	case "starting", "restarting":
		return model.StateStarting
	case "stopping", "removing":
		return model.StateStopping
	}
	return model.StateStopped
}

// HostedResources are the rows of everything the servers run.
func HostedResources(snap *Snapshot) []model.Resource {
	var out []model.Resource
	for _, server := range snap.Servers {
		if state := serverState(server); state == model.StateOffline || state == model.StateNeedsAuth {
			continue
		}
		for _, h := range HostedOn(server) {
			state := hostedState(h.State)
			primary := model.VerbStart
			if h.Up() {
				primary = model.VerbOpen
			}
			out = append(out, model.Resource{
				ID: h.ID, Kind: h.ID.Kind(), Name: h.Name, State: state, Detail: h.About(), Icon: "container",
				Host: h.Alias, Primary: primary, Updated: snap.At,
			})
		}
	}
	return out
}

// HostedAction starts, stops or restarts something a server runs.
func (s *Store) HostedAction(id model.ID, action string) {
	h, ok := s.Snapshot().Hosted(id)
	if !ok {
		return
	}
	if h.Guest != nil {
		verb := map[string]string{"stop": "shutdown", "restart": "reboot"}[action]
		s.PVEAction(h.Alias, h.Guest.Node, h.Guest.Type, h.Guest.VMID, cmp.Or(verb, action))
		return
	}
	s.setHosted(h.Alias, h.Hosted, hostedDoes[action])
	did, failed := hostedWords(action, h.Name, h.Alias)
	s.runAction(id, did, failed, func(ctx context.Context) error {
		return s.o.Remote.HostedAction(ctx, h.Alias, h.Engine, h.Name, action)
	}, func(bool) { go s.refreshProbe(h.Alias) })
}

// OpenHosted opens a window onto something a server runs: its "screen", a
// "shell" in it, or its log to "follow".
func (s *Store) OpenHosted(id model.ID, what string) {
	h, ok := s.Snapshot().Hosted(id)
	if !ok {
		return
	}
	did, failed := i18n.Tf("Opened %s on %s", h.Name, h.Alias), i18n.Tf("Couldn't open %s on %s", h.Name, h.Alias)
	switch what {
	case "shell":
		did, failed = i18n.Tf("Opened a terminal in %s on %s", h.Name, h.Alias), i18n.Tf("Couldn't open a terminal in %s on %s", h.Name, h.Alias)
	case "follow":
		did, failed = i18n.Tf("Opened the log of %s on %s", h.Name, h.Alias), i18n.Tf("Couldn't open the log of %s on %s", h.Name, h.Alias)
	}
	s.runAction(id, did, failed, func(context.Context) error {
		if what == "screen" {
			return s.o.Remote.OpenScreen(h.Alias, h.Name)
		}
		command, err := h.Command(what)
		if err != nil {
			return err
		}
		return s.o.Remote.RunInTerminal(h.Alias, command)
	}, nil)
}

// hostedLoadWanted reports whether a page shows how busy the containers of
// alias are.
func hostedLoadWanted(focus Focus, alias string) bool {
	return focus.Visible && (focus.Page == PageContainers || focus.Selected.Host() == alias)
}

// looksWanted reports whether a page shows the screens of alias's machines.
func looksWanted(focus Focus, alias string) bool {
	return focus.Visible && (focus.Page == PageHome || focus.Page == PageMachines || focus.Selected.Host() == alias)
}

// refreshHosted looks at what server runs for as long as somebody else does.
func (s *Store) refreshHosted(ctx context.Context, server *Server) {
	s.refreshLooks(ctx, server)
	s.refreshHostedLoads(ctx, server)
}

// refreshLooks reads how busy the machines of server are, and their screens.
func (s *Store) refreshLooks(ctx context.Context, server *Server) {
	s.mu.Lock()
	focus := s.focus
	s.mu.Unlock()
	var running []string
	for _, h := range HostedOn(server) {
		if h.Engine != remote.Libvirt || !h.Up() {
			continue
		}
		if h.ID == focus.Selected {
			running = append([]string{h.Name}, running...)
		} else {
			running = append(running, h.Name)
		}
	}
	if len(running) == 0 || !looksWanted(focus, server.Alias) {
		return
	}
	looks, err := s.o.Remote.Looks(ctx, server.Alias, running)
	if err != nil {
		return // they are listed without
	}
	s.mu.Lock()
	for name, look := range looks {
		id := model.NewID(model.KindHostedMachine, server.Alias+"/"+remote.Libvirt+"/"+name)
		s.pushHostedLocked(id, look.CPU, float64(look.Mem), float64(look.MaxMem))
		s.guestMem[id] = look.MaxMem
		if look.Screen == nil {
			delete(s.screens, id.Key())
		} else if old := s.screens[id.Key()]; old == nil || !bytes.Equal(old.Image.Pix, look.Screen.Pix) {
			s.screens[id.Key()] = &Screen{Image: look.Screen, Small: smaller(look.Screen), At: s.o.Now()}
		}
	}
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
}

// refreshHostedLoads measures what server runs while somebody looks at it.
func (s *Store) refreshHostedLoads(ctx context.Context, server *Server) {
	s.mu.Lock()
	wanted := hostedLoadWanted(s.focus, server.Alias)
	s.mu.Unlock()
	if !wanted || server.Probe == nil {
		return
	}
	engine := ""
	for _, guest := range server.Probe.Guests {
		if guest.Engine != remote.Libvirt && guest.Up() {
			engine = guest.Engine // a server lists those of one engine
		}
	}
	if engine == "" {
		return
	}
	loads, err := s.o.Remote.HostedLoads(ctx, server.Alias, engine)
	if err != nil {
		return // its containers are listed without
	}
	total, cores := float64(server.Probe.MemTotalKb)*1024, float64(max(1, server.Probe.CPUs))
	s.mu.Lock()
	for _, load := range loads {
		id := model.NewID(model.KindHostedContainer, server.Alias+"/"+engine+"/"+load.Name)
		s.pushHostedLocked(id, load.CPU/100/cores, float64(load.Mem), total)
	}
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
}

func (s *Store) pushHostedLocked(id model.ID, cpu, used, total float64) {
	samples := []metricSample{{metric: model.MetricCPU, value: clamp01(cpu)}}
	if total > 0 {
		samples = append(samples, metricSample{metric: model.MetricMem, value: clamp01(used / total)})
	}
	s.pushMetricsLocked(id, samples, s.o.Now())
}

// MemoryOf is what something on a server holds, and out of how much.
func (s *Snapshot) MemoryOf(h Hosted) (used, total int64) {
	if h.Guest != nil {
		return h.Guest.Mem, h.Guest.MaxMem
	}
	server, series := s.Servers[h.Alias], s.Series(h.ID, model.MetricMem)
	if server == nil || server.Probe == nil || series == nil || !h.Up() {
		return 0, 0
	}
	share, _, _ := series.Last()
	total = server.Probe.MemTotalKb * 1024
	if own := s.guestMem[h.ID]; own > 0 {
		total = own
	}
	return int64(share * float64(total)), total
}

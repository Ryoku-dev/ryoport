package app

import (
	"fmt"
	"image"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/io/input"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/internal/config"
	"github.com/ryoku-dev/ryoport/internal/console"
	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/passthrough"
	"github.com/ryoku-dev/ryoport/internal/qmp"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/internal/vm"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
)

var styleNow = time.Date(2026, time.December, 10, 15, 4, 0, 0, time.UTC)

// testWindow drives the whole window without a compositor: every page through
// the same Frame the real one calls.
type testWindow struct {
	shell    *shell
	router   input.Router
	ops      op.Ops
	size     image.Point
	snapshot *store.Snapshot
	now      time.Time
}

func newTestWindow(t testing.TB, style design.Style, mode palette.Mode, width, height int) *testWindow {
	t.Helper()
	// not t.TempDir: the store still writes there for a moment after a test,
	// which fails that one's cleaning up
	home, err := os.MkdirTemp("", "ryoport-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(key, filepath.Join(home, key))
	}
	desktop := palette.ReadDesktop(palette.WithEnv(false), palette.WithDirs(t.TempDir(), t.TempDir(), ""))
	desktop.Design, desktop.Mode, desktop.ReduceMotion = style, mode, true
	desktop.Palette = palette.Load(mode)
	desktop.Roles = desktop.RolesFor(style)
	s := newShell(new(gioapp.Window), store.New(store.Options{}), func(func()) {}, desktop)
	s.config = gioapp.Config{Focused: true, Decorated: true}
	return &testWindow{shell: s, size: image.Pt(width, height), snapshot: styleSnapshot(), now: styleNow}
}

func (w *testWindow) frame() {
	w.ops.Reset()
	w.shell.Frame(gioapp.FrameEvent{
		Now: w.now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Size: w.size, Source: w.router.Source(),
	}, &w.ops, w.snapshot)
	w.router.Frame(&w.ops)
	w.now = w.now.Add(50 * time.Millisecond)
}

// TestPagesLayOutInEveryStyle opens every page in each style, wide and narrow.
// A control pushed past the edge or squashed by a neighbour is the fault it
// looks for; the fonts and the shapes still need an eye.
func TestPagesLayOutInEveryStyle(t *testing.T) {
	for _, style := range []design.Style{design.Lithic, design.Material, design.Adwaita, design.Fluent} {
		for _, size := range []image.Point{{X: 1280, Y: 800}, {X: 480, Y: 800}} {
			for _, page := range stylePages {
				t.Run(fmt.Sprintf("%s/%d/%s", style, size.X, page.name), func(t *testing.T) {
					w := newTestWindow(t, style, palette.Dark, size.X, size.Y)
					w.frame()
					page.open(w)
					for range 3 {
						w.frame()
					}
					for _, node := range w.router.AppendSemantics(nil) {
						desc, box := node.Desc, node.Desc.Bounds
						if desc.Gestures&input.ClickGesture == 0 || desc.Label == "" || box.Min.Y >= size.Y {
							continue
						}
						if box.Min.X < 0 || box.Max.X > size.X {
							t.Errorf("%q leaves the window: %v", desc.Label, box)
						}
						if box.Dx() < 30 {
							t.Errorf("%q is squashed: %v", desc.Label, box)
						}
					}
				})
			}
		}
	}
}

// TestPagesRest opens every page with motion on and waits: once what moves has
// arrived, no page may ask for another frame. A job that runs and a caret that
// blinks are the reader's to wait for.
func TestPagesRest(t *testing.T) {
	for _, style := range []design.Style{design.Lithic, design.Material, design.Adwaita, design.Fluent} {
		for _, page := range stylePages {
			switch page.name {
			case "machine-creating", "loading", "server-run", "toast", "toasts":
				continue
			case "home", "machines", "machine", "server", "containers", "container":
			default:
				if style != design.Lithic {
					continue
				}
			}
			t.Run(fmt.Sprintf("%s/%s", style, page.name), func(t *testing.T) {
				w := newTestWindow(t, style, palette.Dark, 1536, 864)
				w.shell.desktop.ReduceMotion = false
				w.shell.setDesktop(w.shell.desktop)
				w.snapshot.Jobs = nil
				w.frame()
				page.open(w)
				for range 20 {
					w.now = w.now.Add(150 * time.Millisecond)
					w.frame()
				}
				w.router.WakeupTime()
				w.frame()
				if at, asked := w.router.WakeupTime(); asked && at.Before(w.now) {
					t.Errorf("it still asks for frames after 4 s")
				}
			})
		}
	}
}

// TestReducedMotionHoldsStill opens every page with motion off: the page
// stands at once, so nothing asks for a frame after the few that lay it out.
func TestReducedMotionHoldsStill(t *testing.T) {
	for _, page := range stylePages {
		switch page.name {
		case "machine-creating", "loading", "server-run", "toast", "toasts":
			continue
		}
		t.Run(page.name, func(t *testing.T) {
			w := newTestWindow(t, design.Lithic, palette.Dark, 1536, 864)
			w.snapshot.Jobs = nil
			w.frame()
			page.open(w)
			for range 3 {
				w.frame()
			}
			w.router.WakeupTime()
			w.frame()
			if at, asked := w.router.WakeupTime(); asked && at.Before(w.now) {
				t.Errorf("it still moves with motion off")
			}
		})
	}
}

// stylePages are the places a reader can be, each as the steps that get there.
var stylePages = []struct {
	name string
	open func(w *testWindow)
}{
	{"home", func(w *testWindow) { w.shell.nav.Go(store.PageHome) }},
	{"machines", func(w *testWindow) { w.shell.nav.Go(store.PageMachines) }},
	{"machine", func(w *testWindow) { w.shell.nav.Select("machine:ubuntu-24.04") }},
	{"machine-agent", func(w *testWindow) { driven(w, control.Agent, ""); w.shell.nav.Select("machine:ubuntu-24.04") }},
	{"machine-asks", func(w *testWindow) {
		driven(w, control.Agent, "Enter the disk password")
		w.shell.nav.Select("machine:ubuntu-24.04")
	}},
	{"machine-mine", func(w *testWindow) { driven(w, control.Person, ""); w.shell.nav.Select("machine:ubuntu-24.04") }},
	{"machines-agent", func(w *testWindow) { driven(w, control.Agent, ""); w.shell.nav.Go(store.PageMachines) }},
	{"machine-hardware", func(w *testWindow) {
		w.shell.nav.Select("machine:ubuntu-24.04")
		w.shell.nav.SetTab(model.KindMachine, "Hardware")
	}},
	{"machine-sharing", func(w *testWindow) {
		w.shell.nav.Select("machine:ubuntu-24.04")
		w.shell.nav.SetTab(model.KindMachine, "Sharing")
	}},
	{"machine-snapshots", func(w *testWindow) {
		w.shell.nav.Select("machine:ubuntu-24.04")
		w.shell.nav.SetTab(model.KindMachine, "Snapshots")
	}},
	{"machine-stopped", func(w *testWindow) { w.shell.nav.Select("machine:windows-11") }},
	{"machine-creating", func(w *testWindow) { w.shell.nav.Select("machine:fedora-43") }},
	{"passthrough", func(w *testWindow) { w.shell.nav.Select("passthrough:gaming") }},
	{"servers", func(w *testWindow) { w.shell.nav.Go(store.PageServers) }},
	{"server", func(w *testWindow) { w.shell.nav.Select("server:atlas") }},
	{"server-access", func(w *testWindow) {
		w.shell.nav.Select("server:atlas")
		w.shell.nav.SetTab(model.KindServer, "Access")
	}},
	{"server-apps", func(w *testWindow) {
		w.shell.nav.Select("server:atlas")
		w.shell.nav.SetTab(model.KindServer, "Apps")
	}},
	{"server-tunnels", func(w *testWindow) {
		w.shell.nav.Select("server:atlas")
		w.shell.nav.SetTab(model.KindServer, "Tunnels")
	}},
	{"server-password", func(w *testWindow) { w.shell.nav.Select("server:borealis") }},
	{"server-units", func(w *testWindow) { w.shell.nav.Select("server:cirrus") }},
	{"server-silent", func(w *testWindow) { w.shell.nav.Select("server:dune") }},
	{"server-run", func(w *testWindow) {
		w.shell.nav.Open(env.Draft{Kind: env.DraftRun, Targets: "atlas\ncirrus\ndune"})
	}},
	{"console", func(w *testWindow) { w.shell.nav.Select("console:router") }},
	{"containers", func(w *testWindow) { w.shell.nav.Go(store.PageContainers) }},
	{"hosted-container", func(w *testWindow) {
		w.shell.nav.Select("container-on:atlas/docker/paperless")
		log := "docker logs --timestamps --tail 1000 'paperless'"
		w.snapshot.Runs = append(w.snapshot.Runs, store.Run{ID: 9, Command: log, Started: styleNow, Results: []store.RunResult{{Alias: "atlas", Done: true, Output: "2026-12-10T11:58:02Z starting\n2026-12-10T11:58:04Z ERROR no space left on device\n"}}})
	}},
	{"hosted-machine", func(w *testWindow) {
		w.shell.nav.Select("machine-on:atlas/proxmox/104")
		w.snapshot.Runs = append(w.snapshot.Runs, store.Run{ID: 8, Command: "qm config 104", Started: styleNow, Results: []store.RunResult{{Alias: "atlas", Done: true, Output: "cores: 4\nmemory: 16384\nname: win-build\nscsi0: local-zfs:vm-104-disk-0,size=64G\n"}}})
	}},
	{"container", func(w *testWindow) { w.shell.nav.Select("container:shop-web-1") }},
	{"container-draft", func(w *testWindow) { w.shell.nav.Open(env.Draft{Kind: env.DraftContainer}) }},
	{"container-failed", func(w *testWindow) { w.shell.nav.Select("container:shop-worker-1") }},
	{"container-logs", func(w *testWindow) {
		w.shell.nav.Select("container:shop-web-1")
		w.shell.nav.SetTab(model.KindContainer, "Logs")
	}},
	{"container-environment", func(w *testWindow) {
		w.shell.nav.Select("container:shop-web-1")
		w.shell.nav.SetTab(model.KindContainer, "Environment")
	}},
	{"project", func(w *testWindow) { w.shell.nav.Select("project:shop") }},
	{"project-logs", func(w *testWindow) {
		w.shell.nav.Select("project:shop")
		w.shell.nav.SetTab(model.KindProject, "Logs")
	}},
	{"container-storage", func(w *testWindow) {
		w.shell.nav.Select("container:shop-web-1")
		w.shell.nav.SetTab(model.KindContainer, "Storage")
	}},
	{"images", func(w *testWindow) {
		w.shell.nav.Go(store.PageContainers)
		w.shell.nav.SetTab("engine", "Images")
	}},
	{"volumes", func(w *testWindow) {
		w.shell.nav.Go(store.PageContainers)
		w.shell.nav.SetTab("engine", "Volumes")
	}},
	{"networks", func(w *testWindow) {
		w.shell.nav.Go(store.PageContainers)
		w.shell.nav.SetTab("engine", "Networks")
	}},
	{"chosen", func(w *testWindow) {
		w.shell.nav.Go(store.PageMachines)
		w.frame()
		w.shell.nav.Move(2)
		w.shell.nav.Mark("machine:ubuntu-24.04")
		w.shell.nav.Mark("machine:scratch-debian")
	}},
	{"menu", func(w *testWindow) {
		w.shell.nav.Go(store.PageMachines)
		w.frame()
		w.shell.nav.Menu = &env.Menu{Acts: acts.For(&env.Env{Snap: w.snapshot, Nav: &w.shell.nav}, "machine:ubuntu-24.04"), FromKey: true}
	}},
	{"help", func(w *testWindow) { w.shell.nav.Help = true }},
	{"start", func(w *testWindow) { w.snapshot.Resources = nil }},
	{"activity", func(w *testWindow) { w.shell.nav.Go(store.PageActivity) }},
	{"settings", func(w *testWindow) { w.shell.nav.Go(store.PageSettings) }},
	{"catalogue", func(w *testWindow) { w.shell.nav.Go(store.PageCreate) }},
	{"draft-server", func(w *testWindow) { w.shell.nav.Open(env.Draft{Kind: env.DraftServer}) }},
	{"draft-console", func(w *testWindow) { w.shell.nav.Open(env.Draft{Kind: env.DraftConsole}) }},
	{"draft-import", func(w *testWindow) { w.shell.nav.Open(env.Draft{Kind: env.DraftImport}) }},
	{"draft-instant", func(w *testWindow) { w.shell.nav.Open(env.Draft{Kind: env.DraftInstant}) }},
	{"draft-passthrough", func(w *testWindow) { w.shell.nav.Open(env.Draft{Kind: env.DraftPassthrough}) }},
	{"draft-spawn", func(w *testWindow) { w.shell.nav.Open(env.Draft{Kind: env.DraftSpawn}) }},
	{"new-menu", func(w *testWindow) {
		w.shell.nav.Menu = &env.Menu{Acts: acts.New(&env.Env{Snap: w.snapshot, Nav: &w.shell.nav}, ""), FromKey: true}
	}},
	{"palette", func(w *testWindow) { w.shell.nav.Find() }},
	{"find", func(w *testWindow) {
		w.shell.nav.Narrow(store.PageContainers, "shop")
		w.shell.nav.Find()
	}},
	{"narrowed", func(w *testWindow) { w.shell.nav.Narrow(store.PageServers, "atlas") }},
	{"confirm", func(w *testWindow) {
		w.shell.nav.Go(store.PageMachines)
		w.shell.nav.Ask(env.Confirm{
			Title: "Delete ubuntu-24.04?", Body: "Its disk and its snapshots are removed from this computer. This can't be undone.",
			Action: "Delete machine", TypeToConfirm: "ubuntu-24.04",
		})
	}},
	{"toast", func(w *testWindow) {
		w.snapshot.Notices = []store.Notice{{ID: 1, Text: "Removed the server cirrus", Undo: "token"}}
	}},
	{"toasts", func(w *testWindow) {
		w.shell.nav.Go(store.PageMachines)
		w.snapshot.Notices = []store.Notice{{ID: 1, Text: "Shut down arch-kernel"}, {ID: 2, Text: "Shut down fedora-43"}, {ID: 3, Text: "Shut down debian-k3s-1"}}
	}},
	{"home-one", func(w *testWindow) {
		w.snapshot.Resources = slices.DeleteFunc(slices.Clone(w.snapshot.Resources), func(r model.Resource) bool { return r.ID != "machine:windows-11" })
	}},
	{"home-hosts", func(w *testWindow) {
		w.snapshot.Resources = slices.DeleteFunc(slices.Clone(w.snapshot.Resources), func(r model.Resource) bool { return store.PageMachines.Lists(r.Kind) })
	}},
	{"home-containers", func(w *testWindow) {
		w.snapshot.Alerts = nil
		w.snapshot.Resources = slices.DeleteFunc(slices.Clone(w.snapshot.Resources), func(r model.Resource) bool { return r.Kind != model.KindContainer || r.Name == "shop-worker-1" })
	}},
	{"home-server", func(w *testWindow) {
		w.snapshot.Alerts = nil
		w.snapshot.Resources = slices.DeleteFunc(slices.Clone(w.snapshot.Resources), func(r model.Resource) bool { return r.ID != "server:atlas" })
	}},
	{"loading", func(w *testWindow) {
		w.snapshot.Loaded = nil
		w.shell.nav.Go(store.PageMachines)
	}},
	{"empty", func(w *testWindow) {
		w.snapshot = &store.Snapshot{Rev: 2, Host: w.snapshot.Host, Loaded: w.snapshot.Loaded, Settings: w.snapshot.Settings}
		w.shell.nav.Go(store.PageMachines)
	}},
	{"empty-home", func(w *testWindow) {
		w.snapshot = &store.Snapshot{Rev: 2, Host: w.snapshot.Host, Loaded: w.snapshot.Loaded, Settings: w.snapshot.Settings}
	}},
}

func wave(id int, base, swing float64) *model.Series {
	series := model.NewSeries(90)
	for i := range 90 {
		at := styleNow.Add(time.Duration(i-90) * 3 * time.Second)
		series.Push(base+swing*math.Sin(float64(i*(id+2))/9)*math.Cos(float64(i)/(5+float64(id))), at)
	}
	return series
}

func ptr[T any](value T) *T { return &value }

// styleSnapshot is a made-up fleet with every kind and most states in it.
func styleSnapshot() *store.Snapshot {
	ago := func(d time.Duration) time.Time { return styleNow.Add(-d) }
	machine := func(name, os, cores, ram string, state model.State, pinned bool) model.Resource {
		return model.Resource{ID: model.NewID(model.KindMachine, name), Kind: model.KindMachine, Name: name, State: state,
			Detail: cores + " cores, " + ram, Icon: os, Pinned: pinned, Primary: model.VerbStart, Updated: ago(time.Hour)}
	}
	ubuntu := machine("ubuntu-24.04", "ubuntu", "4", "8 GB", model.StateRunning, true)
	ubuntu.Primary = model.VerbOpen
	scratch := machine("scratch-debian", "debian", "2", "4 GB", model.StateRunning, false)
	scratch.Primary, scratch.Disposable, scratch.Instant = model.VerbConnect, true, true
	server := func(alias, detail string, state model.State, verb model.Verb) model.Resource {
		return model.Resource{ID: model.NewID(model.KindServer, alias), Kind: model.KindServer, Name: alias, State: state,
			Detail: detail, Icon: "server", Primary: verb, Updated: ago(2 * time.Minute)}
	}
	box := func(name, image, project string, state model.State) model.Resource {
		return model.Resource{ID: model.NewID(model.KindContainer, name), Kind: model.KindContainer, Name: name, State: state,
			Detail: image, Icon: "container", Group: project, Primary: model.VerbConnect, Updated: ago(time.Hour)}
	}
	resources := []model.Resource{
		ubuntu, scratch,
		machine("fedora-43", "fedora", "4", "8 GB", model.StateCreating, false),
		machine("windows-11", "windows", "8", "16 GB", model.StateStopped, false),
		machine("a-machine-with-a-very-long-name-for-testing", "arch", "4", "8 GB", model.StateStopped, false),
		{ID: "passthrough:gaming", Kind: model.KindPassthrough, Name: "gaming", State: model.StateRunning, Detail: "12 cores, 32 GB", Icon: "windows", Primary: model.VerbOpen},
		server("atlas", "sam@192.0.2.10", model.StateDegraded, model.VerbConnect),
		server("borealis", "root@192.0.2.20", model.StateNeedsAuth, model.VerbSetPass),
		server("cirrus", "deploy@198.51.100.7", model.StateDegraded, model.VerbConnect),
		server("dune", "sam@203.0.113.9", model.StateOffline, model.VerbConnect),
		{ID: "console:router", Kind: model.KindConsole, Name: "Rack router", State: model.StateOnline, Detail: "/dev/ttyUSB0, 115200", Icon: "serial", Primary: model.VerbOpen},
		box("shop-web-1", "nginx:1.27", "shop", model.StateRunning),
		box("shop-db-1", "postgres:17", "shop", model.StateRunning),
		box("shop-worker-1", "shop/worker:2.4", "shop", model.StateError),
		box("notes", "ghcr.io/example/notes:latest", "", model.StateStopped),
	}
	snapshot := &store.Snapshot{
		Rev: 1, At: styleNow, Resources: resources, Settings: config.Defaults(),
		Host: store.Host{
			Engine:      vm.Caps{Quickemu: true, Quickget: true, QEMU: true, KVM: true, Spice: true, Ready: true, Version: "4.9.7"},
			Passthrough: true, Keyring: true, Ryoku: true,
			Consoles:   console.Caps{Serial: true, Telnet: true, RDP: true, VNC: true},
			Containers: docker.Caps{Installed: true, Reachable: true, Engine: docker.EngineDocker, Version: "29.1.2", APIVersion: "1.52", Socket: "/var/run/docker.sock", CLI: "/usr/bin/docker"},
		},
		HostStats: store.HostStats{
			CPUFraction: .34, CPUValid: true, Cores: 16, MemoryUsed: 21 << 30, MemoryTotal: 64 << 30,
			VMDiskFree: 410 << 30, VMDiskTotal: 1000 << 30, SampledAt: styleNow,
		},
		GPU: passthrough.Readiness{Ready: true},
		Machines: map[string]*store.Machine{
			"ubuntu-24.04": {
				Detail: vm.Detail{
					Machine:  vm.Machine{Name: "ubuntu-24.04", Guest: "linux", OS: "ubuntu", Display: "spice", Cores: "4", RAM: "8G", Disk: "64G", DiskUsed: 18 << 30, Running: true, Installed: true, SSH: "22220", Spice: "5930", TPM: true, SecureBoot: true, UEFI: true, RestartToApply: true},
					SSHReady: true, SSHUser: "sam", Snapshots: []vm.Snapshot{{Name: "before-upgrade", Date: ago(30 * time.Hour).Format(time.RFC3339)}, {Name: "clean-install", Date: ago(900 * time.Hour).Format(time.RFC3339)}},
					Conf: "/home/sam/VMs/ubuntu-24.04.conf", Dir: "/home/sam/VMs/ubuntu-24.04",
				},
				Stats:    &qmp.Stats{Running: true, Status: "running", BalloonMB: ptr(6144), VCPUs: ptr(4), HostCPUPct: ptr(37.), HostRSSMB: ptr(5200), Pinned: ptr(true), UptimeS: ptr(int64(11520)), GuestIP: "10.0.2.15"},
				USB:      []vm.USBDevice{{ID: "046d:c52b", Name: "Logitech Unifying Receiver", Assigned: true}, {ID: "0781:5581", Name: "SanDisk Ultra"}},
				Forwards: []vm.PortForward{{Host: "8080", Guest: "80"}},
			},
			"scratch-debian": {Detail: vm.Detail{Machine: vm.Machine{Name: "scratch-debian", OS: "debian", Cores: "2", RAM: "4G", Running: true, Installed: true, Disposable: true, Instant: true}}},
			"fedora-43":      {Detail: vm.Detail{Machine: vm.Machine{Name: "fedora-43", OS: "fedora", Cores: "4", RAM: "8G"}}},
			"windows-11":     {Detail: vm.Detail{Machine: vm.Machine{Name: "windows-11", Guest: "windows", OS: "windows", Cores: "8", RAM: "16G", Disk: "128G", Installed: true}}},
			"a-machine-with-a-very-long-name-for-testing": {Detail: vm.Detail{Machine: vm.Machine{Name: "a-machine-with-a-very-long-name-for-testing", OS: "arch", Cores: "4", RAM: "8G", Installed: true}}},
		},
		Passthrough: map[string]*store.Passthrough{"gaming": {
			Machine: passthrough.Machine{Name: "gaming", State: "running", OS: "windows", VCPUs: 12, RAMMB: 32768, DiskGB: 256},
			Stats:   &passthrough.Stats{Running: true, MemoryKB: 32 << 20},
		}},
		Servers: map[string]*store.Server{
			"atlas": {
				Host:  remote.Host{Alias: "atlas", HostName: "192.0.2.10", User: "sam", Port: 22, IdentityFile: "~/.ssh/id_ed25519", Group: "Home", Tags: []string{"nas", "backup"}, Watch: []string{"nginx", "smbd"}, Apps: []remote.App{{Name: "Photos", URL: "https://photos.example.org"}}},
				Reach: &remote.Reach{Alias: "atlas", Up: true, SSHUp: true, RTTMs: 4},
				Probe: &remote.Probe{Alias: "atlas", OK: true, Host: "atlas", Kernel: "6.12.8", Distro: "Debian 13", UptimeS: 2 * 365 * 3600, CPUPercent: 12, Load1: .42, Load5: .5, Load15: .38, CPUs: 8, MemTotalKb: 32 << 20, MemAvailKb: 20 << 20, DiskTotalKb: 900 << 20, DiskUsedKb: 540 << 20, DiskPct: 60, Logins: 2, TopProcs: []string{"postgres:8.1", "nginx:2.0"}, Services: map[string]string{"nginx": "active", "smbd": "failed"}, Guests: []remote.Hosted{
					{Engine: "docker", Name: "immich", State: "running", Detail: "immich-server:v2.3, up 3 days (healthy)"}, {Engine: "docker", Name: "paperless", State: "failed", Detail: "paperless-ngx:2.20, exited (1) 4 hours ago"},
					{Engine: "libvirt", Name: "debian-build", State: "running"}, {Engine: "libvirt", Name: "win-licence", State: "off"},
				}, Volumes: []remote.Volume{{Name: "/", TotalKb: 900 << 20, UsedKb: 540 << 20, Pct: 60}, {Name: "tank", TotalKb: 22 << 30, UsedKb: 21 << 30, Pct: 95, Health: "ONLINE"}}},
				Apps: []remote.AppCheck{{Alias: "atlas", Name: "Photos", URL: "https://photos.example.org", State: "up", Ms: 84, Code: 200}}, Guests: []remote.Guest{{VMID: 104, Name: "win-build", Status: "running", Node: "pve", Type: "qemu", CPU: .21, Mem: 6 << 30, MaxMem: 16 << 30, Uptime: 5 * 86400}},
				Tunnels: []remote.Tunnel{{ID: "t1", Alias: "atlas", Kind: "local", Spec: "8443:localhost:443", Opened: ago(time.Hour).Unix()}},
			},
			"borealis": {Host: remote.Host{Alias: "borealis", HostName: "192.0.2.20", User: "root", Port: 22}, Reach: &remote.Reach{Up: true, RTTMs: 68}, Probe: &remote.Probe{Alias: "borealis", NeedAuth: true}},
			"cirrus":   {Host: remote.Host{Alias: "cirrus", HostName: "198.51.100.7", User: "deploy", Port: 2222}, Reach: &remote.Reach{Up: true, SSHUp: true, RTTMs: 23}, Probe: &remote.Probe{Alias: "cirrus", OK: true, Distro: "Ubuntu 24.04", FailedUnits: 2, FailedNames: []string{"certbot.service", "backup@home.service"}, UptimeS: 90000, CPUPercent: 4, CPUs: 2, MemTotalKb: 4 << 20, MemAvailKb: 1 << 20, DiskTotalKb: 80 << 20, DiskUsedKb: 74 << 20, DiskPct: 93}},
			"dune":     {Host: remote.Host{Alias: "dune", HostName: "203.0.113.9", User: "sam", Port: 22}, Reach: &remote.Reach{Alias: "dune", Error: "Connection refused: SSH is not running there, or a firewall turns it away."}, DownSince: ago(20 * time.Minute)},
		},
		Runs:     []store.Run{{ID: 3, Command: "uptime", Started: ago(time.Minute), Results: []store.RunResult{{Alias: "atlas", Done: true, Output: " 12:00:01 up 30 days,  2 users,  load average: 0.42, 0.50, 0.38\n"}, {Alias: "cirrus", Done: true, Exit: 127, Output: "sh: uptime: not found\n"}, {Alias: "dune"}}}},
		Consoles: map[string]*store.Console{"router": {Profile: console.Profile{ID: "router", Kind: "serial", Name: "Rack router", Device: "/dev/ttyUSB0", Baud: 115200}, Reach: &console.Reach{ID: "router", Kind: "serial", Up: true}}},
		Containers: map[string]*store.Container{
			"shop-web-1": {
				Container: docker.Container{ID: "4be1", Name: "shop-web-1", Image: "nginx:1.27", State: "running", Health: "healthy", Created: ago(72 * time.Hour), StartedAt: ago(3 * time.Hour), Command: []string{"nginx", "-g", "daemon off;"},
					Ports: []docker.Port{{ContainerPort: 80, Protocol: "tcp", HostPort: 8080}, {ContainerPort: 443, Protocol: "tcp", HostPort: 8443}}, Mounts: []docker.Mount{{Type: "bind", Source: "/home/sam/shop/site", Destination: "/usr/share/nginx/html", ReadOnly: true}, {Type: "volume", Name: "shop_cache", Source: "/var/lib/docker/volumes/shop_cache/_data", Destination: "/var/cache/nginx"}},
					Networks: []docker.Network{{Name: "shop_default", IP: "172.20.0.3", Gateway: "172.20.0.1"}}, EnvCount: 3, RestartPolicy: "unless-stopped", Compose: docker.Compose{Project: "shop", Service: "web", WorkingDir: "/home/sam/shop", Files: []string{"/home/sam/shop/compose.yaml"}}},
				Stats: &docker.Stats{Read: styleNow, OnlineCPUs: 16, MemoryUsed: 96 << 20, MemoryLimit: 64 << 30, NetRx: 4 << 20, NetTx: 18 << 20, PIDs: 9}, CPUPercent: 22, CPUValid: true, Env: []string{"NGINX_PORT=80", "SESSION_SECRET=example", "TZ=Europe/Oslo"},
				Logs: []docker.LogLine{{Time: styleNow, Text: "GET / 200 14ms"}, {Time: styleNow, Text: "GET /assets/app.css 200 2ms"}, {Time: styleNow, Stderr: true, Text: "[error] 31#31: upstream timed out (110: Connection timed out)"}, {Time: styleNow, Text: "a very long line that keeps going so the log view has something to wrap or scroll, with a path /srv/www/example/releases/2026-12-10/index.html in it"}}, LogsAt: styleNow,
			},
			"shop-db-1": {Container: docker.Container{ID: "77aa", Name: "shop-db-1", Image: "postgres:17", State: "running", StartedAt: ago(3 * time.Hour), Compose: docker.Compose{Project: "shop", Service: "db", WorkingDir: "/home/sam/shop"}, Ports: []docker.Port{{ContainerPort: 5432, Protocol: "tcp", HostIP: "127.0.0.1", HostPort: 5432}}}, Logs: []docker.LogLine{{Time: styleNow, Text: "database system is ready to accept connections"}}, LogsAt: styleNow, Stats: &docker.Stats{Read: styleNow, MemoryUsed: 310 << 20, MemoryLimit: 64 << 30}},
			"shop-worker-1": {Container: docker.Container{ID: "90cd", Name: "shop-worker-1", Image: "shop/worker:2.4", State: "exited", ExitCode: 1, FinishedAt: ago(4 * time.Minute), Compose: docker.Compose{Project: "shop", Service: "worker", WorkingDir: "/home/sam/shop"}}, LogsAt: styleNow, Logs: []docker.LogLine{
				{Time: styleNow, Text: "worker 2.4 starting, 4 threads"}, {Time: styleNow, Text: "connecting to amqp://queue:5672"}, {Time: styleNow, Stderr: true, Text: "Error: connect ECONNREFUSED 172.18.0.4:5672"}, {Time: styleNow, Stderr: true, Text: "Error: no broker after 5 tries, giving up"}}},
			"notes": {Container: docker.Container{ID: "11ef", Name: "notes", Image: "ghcr.io/example/notes:latest", State: "exited", FinishedAt: ago(26 * time.Hour)}},
		},
		Storage: store.ContainerStorage{At: styleNow, Storage: docker.Storage{
			Images: []docker.Image{
				{ID: "sha256:aa", Tags: []string{"nginx:1.27"}, Size: 192 << 20, Created: ago(300 * time.Hour), Users: 1},
				{ID: "sha256:bb", Tags: []string{"postgres:17", "postgres:latest"}, Size: 430 << 20, Created: ago(500 * time.Hour), Users: 1},
				{ID: "sha256:0123456789abcdef", Size: 2 << 30, Created: ago(900 * time.Hour)},
			},
			Volumes:    []docker.Volume{{Name: "shop_cache", Driver: "local", Project: "shop", Size: 40 << 20, Users: 1}, {Name: "old_data", Driver: "local", Size: 3 << 30}},
			Networks:   []docker.EngineNetwork{{ID: "n1", Name: "bridge", Driver: "bridge", Subnet: "172.17.0.0/16"}, {ID: "n2", Name: "shop_default", Driver: "bridge", Subnet: "172.20.0.0/16", Project: "shop"}},
			BuildCache: 900 << 20,
		}},
		Keys: remote.Keys{Files: []remote.FileKey{{Path: "/home/sam/.ssh/id_ed25519", Fingerprint: "SHA256:exampleexampleexample", Type: "ED25519", Comment: "sam@desk"}}},
		Jobs: []model.Job{{ID: "j1", Target: "machine:fedora-43", Title: "Fedora 43", Phase: "Downloading", Detail: "From download.example.org", Log: []string{"Resolving download.example.org", "Saving Fedora-Workstation-43.iso"}, Progress: .42, Done: 966 << 20, Total: 2300 << 20, Rate: 38 << 20, Started: ago(3 * time.Minute), State: model.JobRunning, Cancelable: true}},
		Alerts: []model.Alert{
			{ID: "auth-borealis", Target: "server:borealis", Severity: model.SeverityWarn, Title: "borealis needs a password", Body: "Signing in as root failed 2 min ago.", Fix: model.FixSavePassword},
			{ID: "container-worker", Target: "container:shop-worker-1", Severity: model.SeverityBad, Title: "shop-worker-1 stopped", Body: "It exited with code 1, 4 min ago."},
		},
		Events: []model.Event{
			{At: ago(2 * time.Minute), Target: "server:borealis", Level: model.EventWarn, Text: "Sign-in to borealis failed", Detail: "Permission denied"},
			{At: ago(4 * time.Minute), Target: "container:shop-worker-1", Level: model.EventError, Text: "shop-worker-1 exited with code 1"},
			{At: ago(3 * time.Hour), Target: "machine:ubuntu-24.04", Level: model.EventOK, Text: "Started ubuntu-24.04"},
			{At: ago(26 * time.Hour), Target: "container:notes", Level: model.EventInfo, Text: "Stopped notes"},
			{At: ago(50 * time.Hour), Target: "server:atlas", Level: model.EventOK, Text: "Connected to atlas"},
			{At: ago(51 * time.Hour), Level: model.EventInfo, Text: "Checked for updates"},
		},
		Catalog: store.Catalog{
			Cloud: build.Cloud(), ToolSets: build.ToolSets(), Logos: map[string]string{},
			Templates: []build.Template{{Name: "dev-base", OS: "ubuntu", Tools: "git build"}},
			OS: []build.OS{
				{OS: "archlinux", Name: "Arch Linux", Releases: []string{"latest"}},
				{OS: "debian", Name: "Debian", Releases: []string{"13.2.0", "12.9.0"}, Editions: map[string][]string{"13.2.0": {"netinst", "gnome", "kde"}}},
				{OS: "fedora", Name: "Fedora", Releases: []string{"43", "42"}, Editions: map[string][]string{"43": {"Workstation", "KDE", "Server"}}},
				{OS: "ubuntu", Name: "Ubuntu", Releases: []string{"24.04", "25.10"}},
				{OS: "windows", Name: "Windows", Releases: []string{"11", "10"}},
			},
		},
		Loaded:  map[store.Source]bool{},
		Metrics: map[model.ID]map[model.Metric]*model.Series{},
	}
	snapshot.Resources = append(snapshot.Resources, store.HostedResources(snapshot)...)
	snapshot.Update.Current, snapshot.Update.Latest, snapshot.Update.Available, snapshot.Update.CanInstall = "2.0.3", "2.0.4", true, true
	snapshot.Update.Notes = "- Faster start\n- Fixes a missing icon"
	for _, source := range []store.Source{store.SourceMachines, store.SourcePassthrough, store.SourceServers, store.SourceConsoles, store.SourceKeys, store.SourceCatalog, store.SourceUpdate, store.SourceContainers} {
		snapshot.Loaded[source] = true
	}
	for i, resource := range snapshot.Resources {
		if resource.State == model.StateRunning || resource.State == model.StateOnline || resource.State == model.StateDegraded {
			snapshot.Metrics[resource.ID] = map[model.Metric]*model.Series{
				model.MetricCPU: wave(i, .3, .2), model.MetricMem: wave(i+1, .5, .1),
				model.MetricDisk: wave(i, 4e6, 2e6), model.MetricNet: wave(i+2, 9e5, 5e5),
			}
		}
	}
	return snapshot
}

// driven has an agent or the person drive the machine that runs.
func driven(w *testWindow, holder control.Holder, ask string) {
	ago := func(seconds int) time.Time { return styleNow.Add(-time.Duration(seconds) * time.Second) }
	machine := *w.snapshot.Machines["ubuntu-24.04"]
	machine.Control = control.State{
		PID: 7, Holder: holder, Agent: "Claude Code", Since: ago(400), Last: ago(4), Ask: ask,
		Steps: []control.Step{{At: ago(390), What: "Started it"}, {At: ago(95), What: "Looked for updates"}, {At: ago(61), What: "Ran pacman"}, {At: ago(24), What: "Pressed Super+Return"}, {At: ago(12), What: "Typed", Count: 14}, {At: ago(4), What: "Clicked"}},
	}
	if holder == control.Person {
		machine.Control.Refused = ago(20)
	}
	w.snapshot.Machines = maps.Clone(w.snapshot.Machines)
	w.snapshot.Machines["ubuntu-24.04"] = &machine
}

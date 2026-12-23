// Package store holds the state the window draws: one immutable snapshot,
// the pollers that refresh it, and the actions that change things.
package store

import (
	"image"
	"time"

	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/internal/config"
	"github.com/ryoku-dev/ryoport/internal/console"
	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/passthrough"
	"github.com/ryoku-dev/ryoport/internal/qmp"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/update"
	"github.com/ryoku-dev/ryoport/internal/vm"
)

// Page is where the window is: Home, one of the sections that list a kind
// beside its work pane, or a page that takes the whole window.
type Page string

const (
	PageHome       Page = "home"
	PageMachines   Page = "machines"
	PageServers    Page = "servers"
	PageContainers Page = "containers"
	PageActivity   Page = "activity"
	PageSettings   Page = "settings"
	PageCreate     Page = "create"
)

// PageFor is the section that lists resources of kind k.
func PageFor(k model.Kind) Page {
	switch k {
	case model.KindServer, model.KindConsole:
		return PageServers
	case model.KindContainer, model.KindProject, model.KindHostedContainer:
		return PageContainers
	}
	return PageMachines
}

// Section reports whether p lists its kinds beside a work pane.
func (p Page) Section() bool {
	return p == PageMachines || p == PageServers || p == PageContainers
}

// Lists reports whether the section p lists resources of kind k.
func (p Page) Lists(k model.Kind) bool {
	return p.Section() && PageFor(k) == p
}

// ParsePage reads a page name as the command line spells it.
func ParsePage(name string) (Page, bool) {
	switch page := Page(name); page {
	case PageHome, PageMachines, PageServers, PageContainers, PageActivity, PageSettings, PageCreate:
		return page, true
	}
	return "", false
}

// Focus is what the window shows. Pollers pick their cadence from it, so an
// unwatched window costs nothing.
type Focus struct {
	Visible  bool
	Focused  bool
	Page     Page
	Selected model.ID
	Tab      string
}

// Source names one thing the store loads, for Loaded and Errors.
type Source string

const (
	SourceMachines    Source = "machines"
	SourcePassthrough Source = "passthrough"
	SourceServers     Source = "servers"
	SourceConsoles    Source = "consoles"
	SourceKeys        Source = "keys"
	SourceCatalog     Source = "catalog"
	SourceUpdate      Source = "update"
	SourceContainers  Source = "containers"
)

// Host is what this computer can do. It decides which kinds and actions the
// window offers at all.
type Host struct {
	Engine      vm.Caps
	Setup       vm.SetupAdvice
	Passthrough bool
	Keyring     bool
	Consoles    console.Caps
	Containers  docker.Caps
	Ryoku       bool
	OnBattery   bool
	Install     update.Install
}

// HostStats is this computer's latest sample, shown on Home.
type HostStats struct {
	CPUFraction float64
	CPUValid    bool
	Cores       int
	MemoryUsed  uint64
	MemoryTotal uint64
	VMDiskFree  uint64
	VMDiskTotal uint64
	SampledAt   time.Time
}

type Machine struct {
	vm.Detail
	Stats    *qmp.Stats
	USB      []vm.USBDevice
	Forwards []vm.PortForward
	Logo     string
	// Control is who drives it while it runs.
	Control control.State
}

// Screen is what a machine showed at a moment. It is kept in memory only.
type Screen struct {
	Image *image.RGBA
	// Small is the same picture for a tile.
	Small *image.RGBA
	At    time.Time
}

type Passthrough struct {
	passthrough.Machine
	Stats *passthrough.Stats
}

type Server struct {
	remote.Host
	Reach   *remote.Reach
	Probe   *remote.Probe
	Apps    []remote.AppCheck
	Guests  []remote.Guest
	Tunnels []remote.Tunnel
	// DownSince is when a server that answered stopped answering; zero when
	// it answers or never did while Ryoport was open.
	DownSince time.Time
}

// ContainerStorage is what the engine keeps besides containers, read when the
// Images, Volumes or Networks list is shown.
type ContainerStorage struct {
	docker.Storage
	Loading bool
	At      time.Time
	Error   string
}

// Run is one command sent to several servers, with an answer from each.
type Run struct {
	ID      uint64
	Command string
	Started time.Time
	Results []RunResult
}

type RunResult struct {
	Alias  string
	Done   bool
	Output string
	Exit   int
	Error  string
}

type Console struct {
	console.Profile
	Reach *console.Reach
}

type Catalog struct {
	OS        []build.OS
	Cloud     []build.CloudImage
	Templates []build.Template
	ToolSets  []build.ToolSet
	Logos     map[string]string
}

// Notice is one line of feedback for the toast stack. Undo, when set, is the
// token Ops.Undo takes back.
type Notice struct {
	ID     uint64
	Level  model.EventLevel
	Text   string
	Target model.ID
	Undo   string
}

// Snapshot is never mutated after it is published; a frame reads it without
// locks. Every map, slice and pointed-to value is immutable and may be shared
// with later snapshots. UI code must never modify any of them. Maps are keyed
// by the resource key (machine name, alias, console id, container name).
type Snapshot struct {
	Rev         uint64
	At          time.Time
	Host        Host
	HostStats   HostStats
	Settings    config.Settings
	Resources   []model.Resource
	Machines    map[string]*Machine
	Passthrough map[string]*Passthrough
	GPU         passthrough.Readiness
	Servers     map[string]*Server
	Consoles    map[string]*Console
	Containers  map[string]*Container
	// Screens are the last pictures of what machines show.
	Screens map[string]*Screen
	// guestMem is how much memory each machine on a server has.
	guestMem map[model.ID]int64
	Storage  ContainerStorage
	Runs     []Run
	Keys     remote.Keys
	Metrics  map[model.ID]map[model.Metric]*model.Series
	Jobs     []model.Job
	Alerts   []model.Alert
	Events   []model.Event
	Notices  []Notice
	Catalog  Catalog
	Update   update.Info
	Loaded   map[Source]bool
	Errors   map[Source]string
}

func (s *Snapshot) Resource(id model.ID) (model.Resource, bool) {
	for _, r := range s.Resources {
		if r.ID == id {
			return r, true
		}
	}
	return model.Resource{}, false
}

func (s *Snapshot) Series(id model.ID, m model.Metric) *model.Series {
	if s.Metrics == nil {
		return nil
	}
	return s.Metrics[id][m]
}

// JobFor returns the running job that targets id, if any.
func (s *Snapshot) JobFor(id model.ID) (model.Job, bool) {
	for _, j := range s.Jobs {
		if j.Target == id && j.State == model.JobRunning {
			return j, true
		}
	}
	return model.Job{}, false
}

func (s *Snapshot) AlertsFor(id model.ID) []model.Alert {
	var out []model.Alert
	for _, a := range s.Alerts {
		if a.Target == id {
			out = append(out, a)
		}
	}
	return out
}

// Ops is every action the window can take. Every method returns at once; the
// work runs on a worker, and its result shows up in the next snapshot as
// state, a job, an event and a notice. Methods that start a job return its id.
type Ops interface {
	SetFocus(Focus)
	Refresh()
	Primary(id model.ID)
	SetPinned(id model.ID, pinned bool)
	Undo(token string)
	Cancel(jobID string)

	Start(name string, display vm.Display, disposable bool)
	Stop(name string, force bool)
	Restart(name string)
	OpenViewer(name string)
	// TakeControl keeps agents out of a machine and opens its screen, and
	// GiveControlBack lets them go on.
	TakeControl(name string)
	GiveControlBack(name string)
	OpenSSH(name string)
	OpenSerial(name string)
	Power(name string, action qmp.PowerAction)
	Balloon(name string, mb int)
	PinCPU(name string, on bool)
	SetConfig(name, key, value string)
	CreateSnapshot(name, tag string)
	RestoreSnapshot(name, tag string)
	DeleteSnapshot(name, tag string)
	Rename(old, new string)
	Resize(name, size string)
	Clone(name, as string) string
	Seal(name string)
	RestoreSeal(name string)
	MakeTemplate(name, template string)
	Delete(name string, diskOnly bool)
	OpenFolder(name string)
	SetUSB(name, id string, on bool)
	AddForward(name, spec string)
	RemoveForward(name, spec string)
	VirtIO(name string) string

	LoadCatalog(refresh bool)
	Create(options build.CreateOptions) string
	Import(name, iso, guest, osName string, size build.Size)
	Instant(options build.InstantOptions) string
	Spawn(options build.SpawnOptions) string
	InstallEngine()

	StartPassthrough(name string)
	StopPassthrough(name string)
	RemovePassthrough(name string, deleteDisk bool)
	CreatePassthrough(options passthrough.CreateOptions) string
	OpenHubGPU()
	OpenHubStyle()

	Connect(alias string)
	OpenFiles(alias string)
	RunCommand(alias, command string)
	RunOn(aliases []string, command string)
	// ReadOn is RunOn on one server for a command that only reads, which the
	// history says nothing of.
	ReadOn(alias, command string)
	// HostedAction starts, stops or restarts what a server runs.
	HostedAction(id model.ID, action string)
	// OpenHosted opens the "screen" of what a server runs, a "shell" in it or
	// its log to "follow".
	OpenHosted(id model.ID, what string)
	SaveServer(input remote.HostInput, previous string)
	RemoveServer(alias string)
	SetPassword(alias, password string)
	ClearPassword(alias string)
	DeployKey(alias, publicKey string)
	Keygen(name, kind string)
	ForgetHostKey(alias string)
	OpenTunnel(alias, spec string)
	CloseTunnel(id string)
	PVEAction(alias, node, kind string, vmid int, action string)
	OpenURL(url string)

	OpenConsole(id string)
	SaveConsole(profile console.Profile)
	RemoveConsole(id string)
	SetConsolePassword(id, password string)
	ClearConsolePassword(id string)

	StartContainer(name string)
	StopContainer(name string, timeout time.Duration)
	RestartContainer(name string)
	PauseContainer(name string)
	ResumeContainer(name string)
	KillContainer(name string)
	RemoveContainer(name string, force, volumes bool)
	RefreshContainerLogs(name string, tail int)
	OpenContainerShell(name string)
	OpenContainerLogs(name string)
	OpenContainerPort(name string, port docker.Port)
	RevealContainerEnv(name string)
	Project(project string, action ProjectAction)
	OpenProjectFolder(project string)
	OpenComposeFile(project string)
	// RunNew makes a container, and ComposeUp starts what a compose file
	// describes; both in a terminal, where the download shows.
	RunNew(spec docker.RunSpec)
	ComposeUp(file string)
	RefreshStorage()
	RemoveImage(image docker.Image)
	RemoveVolume(name string)
	RemoveNetwork(network docker.EngineNetwork)
	PruneImages()
	StartContainerEngine()
	GrantContainerAccess()

	UpdateSettings(change func(*config.Settings))
	CheckUpdate()
	ApplyUpdate()
	Relaunch()
}

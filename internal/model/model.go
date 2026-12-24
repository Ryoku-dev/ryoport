// Package model holds the types every other package shares: what a resource
// is, the state it is in, and the jobs, events and alerts around it.
package model

import (
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"
)

type Kind string

const (
	KindMachine     Kind = "machine"
	KindPassthrough Kind = "passthrough"
	KindServer      Kind = "server"
	KindConsole     Kind = "console"
	KindContainer   Kind = "container"
	// KindProject is a compose project: a group of containers with its own
	// page and actions. It is never a row of Snapshot.Resources.
	KindProject Kind = "project"
	// These run on a server and not here. Their key is
	// "<server>/<engine>/<name>".
	KindHostedContainer Kind = "container-on"
	KindHostedMachine   Kind = "machine-on"
)

// Hosted reports a kind that runs on a server.
func (k Kind) Hosted() bool { return k == KindHostedContainer || k == KindHostedMachine }

// HasScreen reports a kind whose screen can be seen.
func (k Kind) HasScreen() bool { return k == KindMachine || k == KindHostedMachine }

// ID is "<kind>:<key>", for example "machine:ubuntu-24.04" or "server:ally".
// The key is the machine name, the SSH alias, the console profile id or the
// container name; a name survives a compose recreate where an id would not.
type ID string

func NewID(k Kind, key string) ID { return ID(string(k) + ":" + key) }

func (id ID) Kind() Kind {
	k, _, _ := strings.Cut(string(id), ":")
	return Kind(k)
}

func (id ID) Key() string {
	_, key, _ := strings.Cut(string(id), ":")
	return key
}

// Host is the server that runs it, empty for what is here.
func (id ID) Host() string {
	if !id.Kind().Hosted() {
		return ""
	}
	host, _, _ := strings.Cut(id.Key(), "/")
	return host
}

type State string

const (
	StateUnknown    State = "unknown"
	StateStopped    State = "stopped"
	StateStarting   State = "starting"
	StateRunning    State = "running"
	StatePaused     State = "paused"
	StateStopping   State = "stopping"
	StateCreating   State = "creating"
	StateAbsent     State = "absent"
	StateOnline     State = "online"
	StateOffline    State = "offline"
	StateConnecting State = "connecting"
	StateNeedsAuth  State = "needs-auth"
	StateDegraded   State = "degraded"
	StateError      State = "error"
)

// Tone is the family a state belongs to. The seal's shape and ink come from
// the tone, never from the state directly, so a new state only has to pick one.
type Tone int

const (
	ToneIdle Tone = iota
	ToneAlive
	ToneBusy
	ToneAttention
	ToneBad
	TonePaused
)

func (s State) Tone() Tone {
	switch s {
	case StateRunning, StateOnline:
		return ToneAlive
	case StateStarting, StateStopping, StateCreating, StateConnecting:
		return ToneBusy
	case StateNeedsAuth, StateDegraded:
		return ToneAttention
	case StateError:
		return ToneBad
	case StatePaused:
		return TonePaused
	}
	return ToneIdle
}

func (s State) Label() string {
	switch s {
	case StateStopped:
		return i18n.T("Stopped")
	case StateStarting:
		return i18n.T("Starting")
	case StateRunning:
		return i18n.T("Running")
	case StatePaused:
		return i18n.T("Paused")
	case StateStopping:
		return i18n.T("Stopping")
	case StateCreating:
		return i18n.T("Creating")
	case StateAbsent:
		return i18n.T("Not installed")
	case StateOnline:
		return i18n.T("Online")
	case StateOffline:
		return i18n.T("No answer")
	case StateConnecting:
		return i18n.T("Connecting")
	case StateNeedsAuth:
		return i18n.T("Needs password")
	case StateDegraded:
		return i18n.T("Needs attention")
	case StateError:
		return i18n.T("Failed")
	}
	return i18n.T("Unknown")
}

// Verb is the one action a row offers.
type Verb string

const (
	VerbNone    Verb = ""
	VerbStart   Verb = "start"
	VerbStop    Verb = "stop"
	VerbOpen    Verb = "open"
	VerbConnect Verb = "connect"
	VerbSetPass Verb = "setpass"
)

// Resource is one row of the fleet list, built by the store from whatever
// backend owns the thing.
type Resource struct {
	ID     ID
	Kind   Kind
	Name   string
	State  State
	Detail string // the row's one line of facts
	Icon   string // an OS slug for machines ("ubuntu"), otherwise "server", "serial", "telnet", "rdp", "vnc", "container"
	Group  string
	// Host is the server it runs on, empty for what is here.
	Host    string
	Tags    []string
	Pinned  bool
	Primary Verb
	Updated time.Time
	// Machines only: made from a cloud image with Instant, running without
	// keeping what it writes (Disposable), or keeping a clean snapshot to go back to
	// (Sealed). Rows and headers show them as marks.
	Instant    bool
	Disposable bool
	Sealed     bool
}

type Metric string

const (
	MetricCPU  Metric = "cpu"  // 0..1
	MetricMem  Metric = "mem"  // 0..1
	MetricDisk Metric = "disk" // bytes per second, read and write together
	MetricNet  Metric = "net"  // bytes per second, in and out together
)

// Series is a fixed-size ring of samples, oldest first.
type Series struct {
	vals []float64
	at   []time.Time
	head int
	n    int
}

func NewSeries(size int) *Series {
	if size < 1 {
		size = 1
	}
	return &Series{vals: make([]float64, size), at: make([]time.Time, size)}
}

func (s *Series) Push(v float64, t time.Time) {
	s.vals[s.head] = v
	s.at[s.head] = t
	s.head = (s.head + 1) % len(s.vals)
	if s.n < len(s.vals) {
		s.n++
	}
}

func (s *Series) Len() int { return s.n }

// Values returns the samples oldest first in a new slice.
func (s *Series) Values() []float64 {
	out := make([]float64, s.n)
	start := (s.head - s.n + len(s.vals)) % len(s.vals)
	for i := range s.n {
		out[i] = s.vals[(start+i)%len(s.vals)]
	}
	return out
}

// Back is the sample taken back samples before the newest.
func (s *Series) Back(back int) (float64, time.Time, bool) {
	if back < 0 || back >= s.n {
		return 0, time.Time{}, false
	}
	i := (s.head - 1 - back + 2*len(s.vals)) % len(s.vals)
	return s.vals[i], s.at[i], true
}

func (s *Series) Last() (float64, time.Time, bool) {
	if s.n == 0 {
		return 0, time.Time{}, false
	}
	i := (s.head - 1 + len(s.vals)) % len(s.vals)
	return s.vals[i], s.at[i], true
}

// Clone copies the ring so a snapshot can hand it to a frame safely.
func (s *Series) Clone() *Series {
	return &Series{vals: append([]float64(nil), s.vals...), at: append([]time.Time(nil), s.at...), head: s.head, n: s.n}
}

type JobState string

const (
	JobRunning   JobState = "running"
	JobDone      JobState = "done"
	JobFailed    JobState = "failed"
	JobCancelled JobState = "cancelled"
)

// Job is a long action: a download, a build, a start that takes a while.
type Job struct {
	ID         string
	Target     ID
	Title      string   // "Ubuntu 24.04"
	Phase      string   // "Downloading", "Writing config"
	Detail     string   // the tool's latest line, cleaned: "From builds.kolibrios.org"
	Log        []string // the last tool lines, cleaned, oldest first, at most 8
	Progress   float64  // 0..1, or -1 when unknown
	Done       int64    // bytes, when the job moves bytes
	Total      int64
	Rate       float64 // bytes per second
	Started    time.Time
	Finished   time.Time
	State      JobState
	Err        string
	Cancelable bool
}

type EventLevel string

const (
	EventInfo  EventLevel = "info"
	EventOK    EventLevel = "ok"
	EventWarn  EventLevel = "warn"
	EventError EventLevel = "error"
)

type Event struct {
	At     time.Time  `json:"at"`
	Target ID         `json:"target,omitempty"`
	Level  EventLevel `json:"level"`
	Text   string     `json:"text"`
	Detail string     `json:"detail,omitempty"`
}

// Fix names the remedy an alert offers next to itself.
type Fix string

const (
	FixNone          Fix = ""
	FixSavePassword  Fix = "save-password"
	FixDeployKey     Fix = "deploy-key"
	FixInstallEngine Fix = "install-engine"
	FixEnableKVM     Fix = "enable-kvm"
	FixOpenHubGPU    Fix = "open-hub-gpu"
	FixOpenSettings  Fix = "open-settings"
	// FixTakeControl and FixGiveBack are for a machine an agent drives.
	FixTakeControl Fix = "take-control"
	FixGiveBack    Fix = "give-back"
	// FixStartContainers starts the stopped container engine through
	// ryoku-host; FixJoinDockerGroup adds the user to the docker group.
	FixStartContainers Fix = "start-containers"
	FixJoinDockerGroup Fix = "join-docker-group"
)

type Severity string

const (
	SeverityWarn Severity = "warn"
	SeverityBad  Severity = "bad"
)

// Alert is something that needs the user. The store derives alerts from the
// latest state on every change, so they clear themselves once fixed.
type Alert struct {
	ID       string
	Target   ID
	Severity Severity
	Title    string
	Body     string
	// Since is when it went wrong, where that is known.
	Since time.Time
	Fix   Fix
}

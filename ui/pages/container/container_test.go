package container

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
)

var now = time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)

// recorder is the store as far as the container pages reach it. Any other
// call panics on the nil interface, which keeps the pages honest.
type recorder struct {
	store.Ops
	started  []string
	logReads []string
}

func (r *recorder) StartContainer(name string) { r.started = append(r.started, name) }
func (r *recorder) RefreshContainerLogs(name string, tail int) {
	r.logReads = append(r.logReads, name)
}

func entry(state string) *store.Container {
	return &store.Container{Container: docker.Container{
		ID: "abc123", Name: "web-1", Image: "nginx:1.27", State: state,
		Created: now.Add(-4 * time.Hour), StartedAt: now.Add(-3 * time.Hour),
	}}
}

func TestProofSentencePerState(t *testing.T) {
	healthy := entry("running")
	healthy.Health = "healthy"
	unhealthy := entry("running")
	unhealthy.Health = "unhealthy"
	plain := entry("running")
	plain.RestartCount = 2
	failed := entry("exited")
	failed.ExitCode, failed.FinishedAt = 1, now.Add(-2*time.Minute)
	stopped := entry("exited")
	stopped.FinishedAt = now.Add(-2 * time.Minute)
	oom := entry("exited")
	oom.ExitCode, oom.OOMKilled = 137, true
	created := entry("created")
	created.StartedAt = time.Time{}
	for _, test := range []struct {
		name  string
		c     *store.Container
		state model.State
		want  string
	}{
		{"healthy", healthy, model.StateRunning, "Running for 3 h, healthy."},
		{"unhealthy", unhealthy, model.StateDegraded, "Running for 3 h. Health check failing."},
		{"restarted", plain, model.StateRunning, "Running for 3 h. Restarted 2 times."},
		{"failed", failed, model.StateError, "Exited with code 1, 2 min ago."},
		{"stopped", stopped, model.StateStopped, "Stopped 2 min ago."},
		{"out of memory", oom, model.StateError, "Ran out of memory, exit code 137."},
		{"created", created, model.StateStopped, "Created 4 h ago, never started."},
		{"starting", stopped, model.StateStarting, "Starting."},
		{"restarting", plain, model.StateStarting, "Restarting."},
		{"stopping", plain, model.StateStopping, "Stopping."},
	} {
		if got := proofSentence(test.c, test.state, now); got != test.want {
			t.Errorf("%s: proofSentence() = %q, want %q", test.name, got, test.want)
		}
	}
}

func frameContext(ops *op.Ops, source input.Source, at time.Time) layout.Context {
	return layout.Context{
		Ops:         ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1280, 900)),
		Now:         at,
		Source:      source,
	}
}

func TestLogsPollOnlyWhileRunningAndVisible(t *testing.T) {
	ops := new(op.Ops)
	for _, test := range []struct {
		name    string
		state   string
		visible bool
		want    int
	}{
		{"running and visible", "running", true, 3},
		{"stopped and visible", "exited", true, 1},
		{"running and hidden", "running", false, 0},
	} {
		ops.Reset()
		fake := &recorder{}
		e := &env.Env{Ops: fake, Visible: test.visible}
		c := entry(test.state)
		var logs logsTab
		for _, at := range []time.Duration{0, time.Second, 2 * time.Second, 3 * time.Second, 4 * time.Second} {
			e.Now = now.Add(at)
			logs.poll(frameContext(ops, input.Source{}, e.Now), e, "web-1", []source{{name: "web-1", c: c}})
		}
		if len(fake.logReads) != test.want {
			t.Errorf("%s: read the log %d times, want %d", test.name, len(fake.logReads), test.want)
		}
	}
}

func TestLogsReadAgainWhenTheTabReturns(t *testing.T) {
	fake := &recorder{}
	e := &env.Env{Ops: fake, Visible: true, Now: now}
	c := entry("exited")
	var logs logsTab
	gtx := frameContext(new(op.Ops), input.Source{}, now)
	logs.poll(gtx, e, "web-1", []source{{name: "web-1", c: c}})
	logs.poll(gtx, e, "web-1", []source{{name: "web-1", c: c}})
	logs.leave()
	logs.poll(gtx, e, "web-1", []source{{name: "web-1", c: c}})
	if len(fake.logReads) != 2 {
		t.Fatalf("read the log %d times, want once on open and once on return", len(fake.logReads))
	}
}

func TestTheLogIsSearchedMergedAndFiltered(t *testing.T) {
	line := func(seconds int, text string) docker.LogLine {
		return docker.LogLine{Time: now.Add(time.Duration(seconds) * time.Second), Text: text}
	}
	web, db := entry("running"), entry("running")
	web.Logs = []docker.LogLine{line(1, "GET /"), line(3, "ERROR upstream gone")}
	db.Logs = []docker.LogLine{line(2, "ready"), line(4, "checkpoint")}
	sources := []source{{name: "web-1", label: "web", c: web}, {name: "db-1", label: "db", c: db}}
	read := func(l *logsTab) (out string) {
		l.gather(sources)
		for _, line := range l.lines {
			out += line.label + ":" + line.Text + ";"
		}
		return out
	}
	var l logsTab
	if got, want := read(&l), "web:GET /;db:ready;web:ERROR upstream gone;db:checkpoint;"; got != want {
		t.Errorf("merged = %q, want %q", got, want)
	}
	l.chip = 1
	if got, want := read(&l), "web:ERROR upstream gone;"; got != want || l.all != 4 || l.bad != 1 {
		t.Errorf("errors = %q (%d of %d), want %q (1 of 4)", got, l.bad, l.all, want)
	}
	l.chip = 0
	l.search.SetText("CHECK")
	if got, want := read(&l), "db:checkpoint;"; got != want {
		t.Errorf("search = %q, want %q", got, want)
	}
}

func TestSecretsStayCovered(t *testing.T) {
	for line, want := range map[string]bool{
		"POSTGRES_PASSWORD=hunter2":                 true,
		"API_KEY=abc":                               true,
		"DATABASE_URL=postgres://app:pw@db/app":     true,
		"POSTGRES_PASSWORD_FILE=/run/secrets/db":    false,
		"UPSTREAM=http://api:8080/v1":               false,
		"LANG=C.UTF-8":                              false,
		"TOKEN=":                                    false,
		"HOMEPAGE=https://example.org/@somebody:in": false,
	} {
		name, value, _ := strings.Cut(line, "=")
		if got := secretVariable(name, value); got != want {
			t.Errorf("secretVariable(%q) = %v, want %v", line, got, want)
		}
	}
}

func TestClickingStartStartsTheContainer(t *testing.T) {
	th := theme.New(palette.FromPalette(palette.Load(palette.Dark), palette.Look{}))
	id := model.NewID(model.KindContainer, "web-1")
	c := entry("exited")
	c.ExitCode = 1
	snap := &store.Snapshot{
		Resources:  []model.Resource{{ID: id, Kind: model.KindContainer, Name: "web-1", State: model.StateError, Icon: "container", Primary: model.VerbStart}},
		Containers: map[string]*store.Container{"web-1": c},
	}
	fake := &recorder{}
	e := &env.Env{Th: th, Snap: snap, Ops: fake, Nav: &env.Nav{Selected: id}, Now: now, Visible: true}
	view := New()
	var router input.Router
	ops := new(op.Ops)
	frame := func() {
		ops.Reset()
		e.Frame++
		view.Layout(frameContext(ops, router.Source(), now), e)
		router.Frame(ops)
	}
	frame()
	var start image.Rectangle
	for _, node := range router.AppendSemantics(nil) {
		if node.Desc.Label == "Start" {
			start = node.Desc.Bounds
			break
		}
	}
	if start.Empty() {
		t.Fatal("no Start control in the act row")
	}
	at := f32.Pt(float32(start.Min.X+start.Max.X)/2, float32(start.Min.Y+start.Max.Y)/2)
	router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	frame()
	frame()
	if len(fake.started) != 1 || fake.started[0] != "web-1" {
		t.Fatalf("started %v, want [web-1]", fake.started)
	}
}

func TestLevelOfReadsTheWordsOfALine(t *testing.T) {
	for text, want := range map[string]level{
		`172.18.0.1 "GET /api/cart HTTP/1.1" 502 157`: levelError,
		`172.18.0.1 "GET /cart HTTP/1.1" 200 5020`:    levelPlain,
		"WARN pool exhausted, 20/20 in use":           levelWarning,
		"Error: connect ECONNREFUSED":                 levelError,
		"listening on :3000":                          levelPlain,
	} {
		if got := levelOf(text); got != want {
			t.Errorf("levelOf(%q) = %d, want %d", text, got, want)
		}
	}
}

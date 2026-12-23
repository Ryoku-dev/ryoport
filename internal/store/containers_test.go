package store

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/docker/dockertest"
	"github.com/ryoku-dev/ryoport/internal/model"
)

func containerStore(t *testing.T, engine *dockertest.Engine) *Store {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s := New(Options{
		EventsPath: t.TempDir() + "/events.jsonl",
		Containers: func(ctx context.Context) (docker.Caps, *docker.Client) {
			client, version, err := docker.Dial(ctx, engine.Socket)
			if err != nil {
				return docker.Caps{Installed: true, Engine: docker.EngineDocker, Problem: docker.ProblemOf(err)}, nil
			}
			return docker.Caps{Installed: true, Reachable: true, Engine: version.Engine, Version: version.Version, Socket: engine.Socket, CLI: "/usr/bin/docker"}, client
		},
	})
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	return s
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestContainerStatesFromEngine(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetContainers(
		dockertest.Container{ID: "1", Name: "web", Image: "nginx:1.27", State: "running", Project: "site",
			Ports: []dockertest.Port{{ContainerPort: 80, Protocol: "tcp", HostIP: "0.0.0.0", HostPort: 8080}, {ContainerPort: 80, Protocol: "tcp", HostIP: "::", HostPort: 8080}, {ContainerPort: 9000, Protocol: "tcp"}}},
		dockertest.Container{ID: "2", Name: "sick", Image: "app", State: "running", Health: "unhealthy"},
		dockertest.Container{ID: "3", Name: "warming", Image: "app", State: "running", Health: "starting"},
		dockertest.Container{ID: "4", Name: "frozen", Image: "app", State: "paused"},
		dockertest.Container{ID: "5", Name: "looping", Image: "app", State: "restarting"},
		dockertest.Container{ID: "6", Name: "fresh", Image: "app", State: "created"},
		dockertest.Container{ID: "7", Name: "done", Image: "app", State: "exited"},
		dockertest.Container{ID: "8", Name: "crashed", Image: "app", State: "exited", ExitCode: 2},
		dockertest.Container{ID: "9", Name: "leaving", Image: "app", State: "removing"},
		dockertest.Container{ID: "10", Name: "corpse", Image: "app", State: "dead"},
		dockertest.Container{ID: "11", Name: "starved", Image: "app", State: "exited", ExitCode: 137, OOM: true},
	)
	s := containerStore(t, engine)
	s.mu.Lock()
	s.settings.Pinned = []string{"container:done"}
	s.mu.Unlock()
	if !s.refreshContainers() {
		t.Fatal("the fake engine did not answer")
	}
	snap := s.Snapshot()
	want := map[string]struct {
		state   model.State
		primary model.Verb
	}{
		"web":     {model.StateRunning, model.VerbConnect},
		"sick":    {model.StateDegraded, model.VerbConnect},
		"warming": {model.StateStarting, model.VerbConnect},
		"frozen":  {model.StatePaused, model.VerbNone},
		"looping": {model.StateStarting, model.VerbNone},
		"fresh":   {model.StateStopped, model.VerbStart},
		"done":    {model.StateStopped, model.VerbStart},
		"crashed": {model.StateError, model.VerbStart},
		"leaving": {model.StateStopping, model.VerbNone},
		"corpse":  {model.StateError, model.VerbNone},
		"starved": {model.StateError, model.VerbStart},
	}
	for name, expected := range want {
		resource, ok := snap.Resource(model.NewID(model.KindContainer, name))
		if !ok {
			t.Fatalf("no row for %s", name)
		}
		if resource.State != expected.state || resource.Primary != expected.primary || resource.Icon != "container" || resource.Kind != model.KindContainer {
			t.Fatalf("%s = %s/%q, want %s/%q", name, resource.State, resource.Primary, expected.state, expected.primary)
		}
	}
	web, _ := snap.Resource("container:web")
	if web.Detail != "nginx:1.27 · 8080→80" || web.Group != "site" {
		t.Fatalf("web row = %q in group %q", web.Detail, web.Group)
	}
	if done, _ := snap.Resource("container:done"); !done.Pinned {
		t.Fatal("pinned container is not pinned")
	}
	alerts := make(map[string]model.Alert)
	for _, alert := range snap.Alerts {
		alerts[alert.ID] = alert
	}
	if alert := alerts["container-failed:crashed"]; alert.Body != "Exited with code 2" || alert.Target != "container:crashed" || alert.Severity != model.SeverityBad {
		t.Fatalf("crashed alert = %+v", alert)
	}
	if alerts["container-failed:starved"].Body != "Ran out of memory, exit code 137" || alerts["container-failed:corpse"].Body == "" {
		t.Fatalf("alerts = %+v", alerts)
	}
	if _, ok := alerts["container-failed:done"]; ok {
		t.Fatal("a clean exit needs nobody")
	}

	// A second read with nothing changed inspects nothing and publishes nothing.
	inspects := engine.Count(http.MethodGet, "/containers/web/json")
	rev := snap.Rev
	s.refreshContainers()
	if engine.Count(http.MethodGet, "/containers/web/json") != inspects || s.Snapshot().Rev != rev {
		t.Fatal("an unchanged list was inspected or published again")
	}
}

func TestContainerEventRefreshesTheList(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetContainers(dockertest.Container{ID: "1", Name: "web", Image: "nginx", State: "running"})
	s := containerStore(t, engine)
	s.SetFocus(Focus{Visible: true, Focused: true, Page: PageContainers})
	go s.containerEventsLoop()
	if !s.refreshContainers() {
		t.Fatal("the fake engine did not answer")
	}
	select {
	case <-engine.Opened():
	case <-time.After(5 * time.Second):
		t.Fatal("the event stream never opened")
	}
	// The stream's own read of the list comes first, so only the event can
	// show what changes after it.
	waitFor(t, "the read after opening the stream", func() bool { return engine.Count(http.MethodGet, "/containers/json") >= 2 })

	engine.SetContainers(
		dockertest.Container{ID: "1", Name: "web", Image: "nginx", State: "exited", ExitCode: 1},
		dockertest.Container{ID: "2", Name: "db", Image: "postgres", State: "running"},
	)
	engine.Emit("die", "web")
	engine.Emit("start", "db")
	waitFor(t, "the event to refresh the list", func() bool {
		snap := s.Snapshot()
		web, _ := snap.Resource("container:web")
		_, db := snap.Resource("container:db")
		return db && web.State == model.StateError
	})

	// Hiding the window closes the stream; showing it opens a new one.
	s.SetFocus(Focus{})
	time.Sleep(50 * time.Millisecond)
	s.SetFocus(Focus{Visible: true, Page: PageContainers})
	select {
	case <-engine.Opened():
	case <-time.After(5 * time.Second):
		t.Fatal("the event stream did not reopen")
	}
}

func TestContainerActionShowsPendingStateAndRecordsIt(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetContainers(dockertest.Container{ID: "1", Name: "web", Image: "nginx", State: "running"})
	s := containerStore(t, engine)
	s.refreshContainers()
	s.StopContainer("web", 12*time.Second)
	waitFor(t, "the stop to be recorded", func() bool {
		snap := s.Snapshot()
		return len(snap.Events) > 0 && snap.Events[0].Text == "Stopped web"
	})
	if engine.Count(http.MethodPost, "/containers/web/stop") != 1 {
		t.Fatalf("requests = %+v", engine.Requests())
	}
	if web, _ := s.Snapshot().Resource("container:web"); web.State != model.StateRunning {
		t.Fatalf("pending state outlived the action: %s", web.State)
	}

	s.StartContainer("--rm")
	waitFor(t, "a bad name to be refused", func() bool {
		snap := s.Snapshot()
		return len(snap.Events) > 0 && snap.Events[0].Level == model.EventError
	})
}

func TestContainerEngineAlerts(t *testing.T) {
	snap := &Snapshot{Host: Host{Ryoku: true, Containers: docker.Caps{Installed: true, Engine: docker.EngineDocker, Problem: docker.ProblemNotRunning}}}
	if alerts := deriveAlerts(snap); !hasFix(alerts, model.FixStartContainers) {
		t.Fatalf("not running on Ryoku: %+v", alerts)
	}
	snap.Host.Ryoku = false
	if alerts := deriveAlerts(snap); len(alerts) != 1 || alerts[0].Fix != model.FixNone {
		t.Fatalf("not running elsewhere: %+v", alerts)
	}
	snap.Host.Ryoku = true
	snap.Host.Containers.Problem = docker.ProblemPermission
	if alerts := deriveAlerts(snap); !hasFix(alerts, model.FixJoinDockerGroup) {
		t.Fatalf("permission on Ryoku: %+v", alerts)
	}
	snap.Host.Containers = docker.Caps{Problem: docker.ProblemNotInstalled}
	if alerts := deriveAlerts(snap); len(alerts) != 0 {
		t.Fatalf("not installed raised %+v", alerts)
	}
}

func TestUnreachableEngineLeavesNoRows(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetContainers(dockertest.Container{ID: "1", Name: "web", Image: "nginx", State: "running"})
	down := false
	s := containerStore(t, engine)
	detect := s.o.Containers
	s.o.Containers = func(ctx context.Context) (docker.Caps, *docker.Client) {
		if down {
			return docker.Caps{Installed: true, Engine: docker.EngineDocker, Problem: docker.ProblemNotRunning}, nil
		}
		return detect(ctx)
	}
	s.refreshContainers()
	if _, ok := s.Snapshot().Resource("container:web"); !ok {
		t.Fatal("no row while the engine answers")
	}
	down = true
	s.mu.Lock()
	s.containerClient = nil
	s.mu.Unlock()
	if s.refreshContainers() {
		t.Fatal("a stopped engine counted as answering")
	}
	snap := s.Snapshot()
	if _, ok := snap.Resource("container:web"); ok || snap.Host.Containers.Problem != docker.ProblemNotRunning {
		t.Fatalf("after the engine stopped: rows %+v, caps %+v", snap.Resources, snap.Host.Containers)
	}
}

func TestContainerIntervals(t *testing.T) {
	focused := Focus{Visible: true, Focused: true}
	visible := Focus{Visible: true}
	tests := []struct {
		source   pollSource
		focus    Focus
		selected bool
		want     time.Duration
	}{
		{pollContainerList, focused, false, 15 * time.Second},
		{pollContainerList, visible, false, 30 * time.Second},
		{pollContainerList, Focus{}, false, 60 * time.Second},
		{pollContainerStats, focused, true, 2 * time.Second},
		{pollContainerStats, visible, true, 2 * time.Second},
		{pollContainerStats, Focus{}, true, 0},
		{pollContainerRows, focused, false, 5 * time.Second},
		{pollContainerRows, visible, false, 10 * time.Second},
		{pollContainerRows, Focus{}, false, 0},
	}
	for _, test := range tests {
		if got := interval(test.source, test.focus, test.selected, false); got != test.want {
			t.Fatalf("interval(%d, %+v) = %v, want %v", test.source, test.focus, got, test.want)
		}
		if got := interval(test.source, test.focus, test.selected, true); got != 2*test.want {
			t.Fatalf("battery interval(%d, %+v) = %v, want %v", test.source, test.focus, got, 2*test.want)
		}
	}
}

func TestContainerStatsFeedTheCharts(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetContainers(dockertest.Container{ID: "1", Name: "web", Image: "nginx", State: "running"})
	s := containerStore(t, engine)
	s.refreshContainers()
	s.mu.Lock()
	client := s.containerClient
	s.mu.Unlock()
	sample := func(cpu, system uint64) {
		engine.SetStats("web", `{"cpu_stats":{"cpu_usage":{"total_usage":`+strconv.FormatUint(cpu, 10)+`},"system_cpu_usage":`+strconv.FormatUint(system, 10)+`,"online_cpus":2},"memory_stats":{"usage":512,"limit":1024}}`)
		s.refreshContainerStats(client, "web")
	}
	sample(1e9, 1e11)
	if web := s.Snapshot().Containers["web"]; web.CPUValid || web.Stats == nil {
		t.Fatalf("first sample = %+v", web)
	}
	sample(2e9, 1.1e11)
	web := s.Snapshot().Containers["web"]
	if !web.CPUValid || web.CPUPercent < 19.99 || web.CPUPercent > 20.01 {
		t.Fatalf("cpu = %v %v, want 20", web.CPUPercent, web.CPUValid)
	}
	cpu := s.Snapshot().Series("container:web", model.MetricCPU)
	mem := s.Snapshot().Series("container:web", model.MetricMem)
	if cpu == nil || cpu.Len() != 1 || mem == nil || mem.Len() != 2 {
		t.Fatalf("series cpu %v mem %v", cpu, mem)
	}
	if value, _, _ := cpu.Last(); value < 0.0999 || value > 0.1001 {
		t.Fatalf("cpu share of the host = %v, want 0.1", value)
	}
}

func TestProjectRunsInDependencyOrder(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetContainers(
		dockertest.Container{ID: "1", Name: "web", State: "running", Project: "shop", DependsOn: "api:service_started:true"},
		dockertest.Container{ID: "2", Name: "api", State: "running", Project: "shop", DependsOn: "db:service_healthy:true"},
		dockertest.Container{ID: "3", Name: "db", State: "running", Project: "shop"},
		dockertest.Container{ID: "4", Name: "other", State: "running"},
	)
	s := containerStore(t, engine)
	s.refreshContainers()
	order := func(verb string) (names []string) {
		for _, request := range engine.Requests() {
			if name, ok := strings.CutSuffix(request.Path, "/"+verb); ok && request.Method == http.MethodPost {
				names = append(names, strings.TrimPrefix(name, "/containers/"))
			}
		}
		return names
	}
	s.Project("shop", ProjectStop)
	if api, _ := s.Snapshot().Resource("container:api"); api.State != model.StateStopping {
		t.Fatalf("api is %s while the project stops", api.State)
	}
	waitFor(t, "the project to stop", func() bool { return len(s.Snapshot().Events) > 0 })
	if got := order("stop"); !slices.Equal(got, []string{"web", "api", "db"}) {
		t.Fatalf("stop order = %v", got)
	}
	if text := s.Snapshot().Events[0].Text; text != "Stopped shop" {
		t.Fatalf("event = %q", text)
	}
	s.Project("shop", ProjectRestart)
	waitFor(t, "the project to restart", func() bool { return len(s.Snapshot().Events) > 1 })
	if got := order("restart"); !slices.Equal(got, []string{"db", "api", "web"}) {
		t.Fatalf("restart order = %v", got)
	}
}

func TestWatchedLogGrows(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetContainers(dockertest.Container{ID: "1", Name: "web", State: "running", TTY: true})
	s := containerStore(t, engine)
	s.refreshContainers()
	engine.SetLogs("web", []byte("2026-11-30T10:00:00Z one\n"))
	s.RefreshContainerLogs("web", 1)
	waitFor(t, "the first line", func() bool { return len(s.Snapshot().Containers["web"].Logs) == 1 })
	engine.SetLogs("web", []byte("2026-11-30T10:00:00Z one\n2026-11-30T10:00:01Z two\n"))
	s.RefreshContainerLogs("web", 1)
	waitFor(t, "the second line", func() bool { return len(s.Snapshot().Containers["web"].Logs) == 2 })
	if text := s.Snapshot().Containers["web"].Logs[0].Text; text != "one" {
		t.Fatalf("first line = %q", text)
	}
}

func TestStoppedContainerIsNotAFailure(t *testing.T) {
	for _, test := range []struct {
		code int
		oom  bool
		want model.State
	}{{0, false, model.StateStopped}, {137, false, model.StateStopped}, {143, false, model.StateStopped}, {137, true, model.StateError}, {1, false, model.StateError}} {
		if got := containerState(docker.Container{State: "exited", ExitCode: test.code, OOMKilled: test.oom}); got != test.want {
			t.Errorf("exit %d, out of memory %v: %q, want %q", test.code, test.oom, got, test.want)
		}
	}
}

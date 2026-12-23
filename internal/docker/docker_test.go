package docker

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ryoku-dev/ryoport/internal/docker/dockertest"
)

// isolate points discovery at a test's own directories and commands.
func isolate(t *testing.T, commands ...string) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "dkr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("DOCKER_HOST", "")
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(dir, "run"))
	previousSocket, previousLook := systemSocket, lookPath
	systemSocket = filepath.Join(dir, "docker.sock")
	lookPath = func(name string) (string, error) {
		for _, command := range commands {
			if command == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
	t.Cleanup(func() { systemSocket, lookPath = previousSocket, previousLook })
	return dir
}

func TestCandidatesOrder(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix:///srv/custom.sock")
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	want := []string{"/srv/custom.sock", "/var/run/docker.sock", "/run/user/1000/docker.sock", "/run/user/1000/podman/podman.sock"}
	if got := Candidates(); !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %q, want %q", got, want)
	}
	t.Setenv("DOCKER_HOST", "tcp://10.0.0.2:2375")
	if got := Candidates(); !reflect.DeepEqual(got, want[1:]) {
		t.Fatalf("tcp DOCKER_HOST was not skipped: %q", got)
	}
}

func TestDetectTakesTheFirstSocketThatAnswers(t *testing.T) {
	isolate(t, "docker", "podman")
	podman := dockertest.Start(t, true)
	docker := dockertest.Start(t, false)
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if err := os.MkdirAll(filepath.Join(runtime, "podman"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(podman.Socket, filepath.Join(runtime, "podman", "podman.sock")); err != nil {
		t.Fatal(err)
	}

	caps, client := Detect(context.Background())
	if client == nil || !caps.Reachable || caps.Engine != EnginePodman || caps.Version != "5.2.0" || caps.CLI != "/usr/bin/podman" {
		t.Fatalf("podman only: caps = %+v", caps)
	}
	if got := caps.Command("ps"); !reflect.DeepEqual(got, []string{"/usr/bin/podman", "ps"}) {
		t.Fatalf("podman user socket command = %q", got)
	}

	t.Setenv("DOCKER_HOST", "unix://"+docker.Socket)
	caps, client = Detect(context.Background())
	if client == nil || caps.Engine != EngineDocker || caps.Socket != docker.Socket || caps.Version != "28.1.1" || caps.CLI != "/usr/bin/docker" {
		t.Fatalf("DOCKER_HOST first: caps = %+v", caps)
	}
	if got := caps.Command("ps"); !reflect.DeepEqual(got, []string{"/usr/bin/docker", "--host", "unix://" + docker.Socket, "ps"}) {
		t.Fatalf("docker command = %q", got)
	}
}

func TestDialNegotiatesDockerAndPodman(t *testing.T) {
	tests := []struct {
		podman  bool
		engine  Engine
		version string
		api     string
		prefix  string
	}{
		{false, EngineDocker, "28.1.1", "1.49", "/v1.47"},
		{true, EnginePodman, "5.2.0", "1.41", "/v1.41"},
	}
	for _, test := range tests {
		engine := dockertest.Start(t, test.podman)
		client, version, err := Dial(context.Background(), engine.Socket)
		if err != nil {
			t.Fatal(err)
		}
		if version.Engine != test.engine || version.Version != test.version || version.APIVersion != test.api {
			t.Fatalf("version = %+v", version)
		}
		if client.prefix != test.prefix {
			t.Fatalf("%s prefix = %q, want %q", test.engine, client.prefix, test.prefix)
		}
	}
}

func TestProblems(t *testing.T) {
	isolate(t)
	if caps, client := Detect(context.Background()); client != nil || caps.Installed || caps.Problem != ProblemNotInstalled {
		t.Fatalf("nothing installed: %+v", caps)
	}

	isolate(t, "docker")
	if caps, _ := Detect(context.Background()); !caps.Installed || caps.Problem != ProblemNotRunning || caps.Engine != EngineDocker || caps.CLI != "/usr/bin/docker" {
		t.Fatalf("command without a socket: %+v", caps)
	}

	// A socket nobody listens on any more refuses the connection.
	dir := isolate(t)
	listener, err := net.Listen("unix", systemSocket)
	if err != nil {
		t.Fatal(err)
	}
	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	listener.Close()
	caps, _ := Detect(context.Background())
	if !caps.Installed || caps.Problem != ProblemNotRunning || caps.Socket != systemSocket {
		t.Fatalf("refused: %+v", caps)
	}

	// A socket the user may not write to is the docker group case.
	engine := dockertest.Start(t, false)
	locked := filepath.Join(dir, "locked.sock")
	if err := os.Link(engine.Socket, locked); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores socket permissions")
	}
	systemSocket = locked
	caps, _ = Detect(context.Background())
	if caps.Problem != ProblemPermission {
		t.Fatalf("EACCES: %+v", caps)
	}
	_, _, err = Dial(context.Background(), locked)
	if ProblemOf(err) != ProblemPermission {
		t.Fatalf("ProblemOf(%v) = %q", err, ProblemOf(err))
	}
}

func TestListAndInspect(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetContainers(
		dockertest.Container{
			ID: "abc", Name: "web", Image: "nginx:1.27", State: "running", Health: "healthy", Project: "site", DependsOn: "db:service_healthy:false,redis:service_started:true",
			Env:   []string{"PASSWORD=hunter2", "PATH=/usr/bin"},
			Ports: []dockertest.Port{{ContainerPort: 80, Protocol: "tcp", HostIP: "0.0.0.0", HostPort: 8080}, {ContainerPort: 443, Protocol: "tcp"}},
		},
		dockertest.Container{ID: "def", Name: "job", Image: "busybox", State: "exited", ExitCode: 3},
	)
	client, _, err := Dial(context.Background(), engine.Socket)
	if err != nil {
		t.Fatal(err)
	}
	list, err := client.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "job" || list[1].Name != "web" || list[1].Status != "Up 5 minutes (healthy)" {
		t.Fatalf("list = %+v", list)
	}
	if query := engine.Requests()[len(engine.Requests())-1].Query; query.Get("all") != "1" {
		t.Fatalf("list query = %v", query)
	}
	web, err := client.Inspect(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	if web.State != "running" || web.Health != "healthy" || web.Image != "nginx:1.27" || web.EnvCount != 2 || web.TTY {
		t.Fatalf("inspect = %+v", web)
	}
	if strings.Contains(strings.Join(web.Command, " "), "hunter2") {
		t.Fatal("an environment value leaked into the container")
	}
	wantPorts := []Port{{ContainerPort: 80, Protocol: "tcp", HostIP: "0.0.0.0", HostPort: 8080}, {ContainerPort: 443, Protocol: "tcp"}}
	if !reflect.DeepEqual(web.Ports, wantPorts) {
		t.Fatalf("ports = %+v", web.Ports)
	}
	if web.Ports[0].URL() != "http://localhost:8080" || web.Ports[1].URL() != "" {
		t.Fatalf("port URLs = %q %q", web.Ports[0].URL(), web.Ports[1].URL())
	}
	if (Port{HostIP: "127.0.0.2", HostPort: 81}).URL() != "http://127.0.0.2:81" || (Port{HostIP: "::1", HostPort: 81}).URL() != "http://[::1]:81" {
		t.Fatal("bound ports do not open their own address")
	}
	if !reflect.DeepEqual(web.Compose, Compose{Project: "site", Service: "web", WorkingDir: "/srv/site", Files: []string{"/srv/site/compose.yaml"}, DependsOn: []string{"db", "redis"}}) || web.RestartPolicy != "unless-stopped" {
		t.Fatalf("compose = %+v, restart %q", web.Compose, web.RestartPolicy)
	}
	if len(web.Networks) != 1 || web.Networks[0].IP != "172.17.0.2" || len(web.Mounts) != 1 || web.Mounts[0].Destination != "/data" {
		t.Fatalf("networks %+v mounts %+v", web.Networks, web.Mounts)
	}
	if !web.FinishedAt.IsZero() || web.StartedAt.IsZero() {
		t.Fatalf("times: started %v finished %v", web.StartedAt, web.FinishedAt)
	}
	job, err := client.Inspect(context.Background(), "job")
	if err != nil || job.State != "exited" || job.ExitCode != 3 {
		t.Fatalf("job = %+v, %v", job, err)
	}
	if _, err := client.Inspect(context.Background(), "gone"); !NotFound(err) || err.Error() != "No such container: gone" {
		t.Fatalf("missing container error = %v", err)
	}
}

func frame(stream byte, text string) []byte {
	header := make([]byte, 8)
	header[0] = stream
	binary.BigEndian.PutUint32(header[4:], uint32(len(text)))
	return append(header, text...)
}

func TestLogsDemux(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetContainers(
		dockertest.Container{ID: "a", Name: "plain", State: "running"},
		dockertest.Container{ID: "b", Name: "tty", State: "running", TTY: true},
	)
	var plain bytes.Buffer
	plain.Write(frame(1, "2026-11-30T10:00:00.000000001Z first line\n2026-11-30T10:00:01Z sec"))
	plain.Write(frame(2, "2026-11-30T10:00:02Z oops\n"))
	plain.Write(frame(1, "ond line\n"))
	plain.Write(frame(1, "2026-11-30T10:00:03Z no newline at the end"))
	engine.SetLogs("plain", plain.Bytes())
	engine.SetLogs("tty", []byte("2026-11-30T10:00:00Z hello\r\n2026-11-30T10:00:01Z world\r\n"))

	client, _, err := Dial(context.Background(), engine.Socket)
	if err != nil {
		t.Fatal(err)
	}
	lines, err := client.Logs(context.Background(), "plain", 10, false, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, len(lines))
	for i, line := range lines {
		got[i] = line.Text
		if line.Stderr {
			got[i] = "err: " + line.Text
		}
	}
	want := []string{"first line", "err: oops", "second line", "no newline at the end"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("demuxed = %q, want %q", got, want)
	}
	if lines[0].Time != time.Date(2026, 11, 30, 10, 0, 0, 1, time.UTC) {
		t.Fatalf("timestamp = %v", lines[0].Time)
	}
	request := engine.Requests()[len(engine.Requests())-1]
	if request.Path != "/containers/plain/logs" || request.Query.Get("timestamps") != "1" || request.Query.Get("tail") != "10" || request.Query.Get("stderr") != "1" {
		t.Fatalf("logs request = %+v", request)
	}

	lines, err = client.Logs(context.Background(), "tty", 1, true, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].Text != "world" || lines[0].Stderr {
		t.Fatalf("tty lines = %+v", lines)
	}
}

func TestStatsAndCPUPercent(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetContainers(dockertest.Container{ID: "a", Name: "web", State: "running"})
	engine.SetStats("web", `{"read":"2026-11-30T10:00:00Z","cpu_stats":{"cpu_usage":{"total_usage":2000000000},"system_cpu_usage":100000000000,"online_cpus":4},"precpu_stats":{},
		"memory_stats":{"usage":300,"limit":1000,"stats":{"inactive_file":100}},
		"networks":{"eth0":{"rx_bytes":10,"tx_bytes":20},"eth1":{"rx_bytes":1,"tx_bytes":2}},
		"blkio_stats":{"io_service_bytes_recursive":[{"major":8,"op":"read","value":5},{"op":"write","value":7},{"op":"Read","value":1}]},
		"pids_stats":{"current":3}}`)
	client, _, err := Dial(context.Background(), engine.Socket)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := client.Stats(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	request := engine.Requests()[len(engine.Requests())-1]
	if request.Path != "/containers/web/stats" || request.Query.Get("stream") != "false" || request.Query.Get("one-shot") != "true" {
		t.Fatalf("stats request = %+v", request)
	}
	want := Stats{Read: time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC), CPUTotal: 2e9, SystemCPU: 1e11, OnlineCPUs: 4, MemoryUsed: 200, MemoryLimit: 1000, NetRx: 11, NetTx: 22, BlockRead: 6, BlockWrite: 7, PIDs: 3}
	if stats != want {
		t.Fatalf("stats = %+v\nwant %+v", stats, want)
	}

	if _, ok := CPUPercent(Stats{}, stats); ok {
		t.Fatal("a single sample produced a CPU figure")
	}
	// Half a CPU second over ten host seconds on four CPUs is 20 percent of
	// one core: the container used 1/20 of all four.
	next := stats
	next.CPUTotal += 5e8
	next.SystemCPU += 1e10
	percent, ok := CPUPercent(stats, next)
	if !ok || percent < 19.999 || percent > 20.001 {
		t.Fatalf("cpu = %v, %v; want 20", percent, ok)
	}
	if _, ok := CPUPercent(next, stats); ok {
		t.Fatal("counters that went backwards produced a figure")
	}
}

func TestActions(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetContainers(dockertest.Container{ID: "a", Name: "web", State: "running"})
	client, _, err := Dial(context.Background(), engine.Socket)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tests := []struct {
		run    func() error
		method string
		path   string
		query  string
	}{
		{func() error { return client.Start(ctx, "web") }, http.MethodPost, "/containers/web/start", ""},
		{func() error { return client.Stop(ctx, "web", 12*time.Second) }, http.MethodPost, "/containers/web/stop", "t=12"},
		{func() error { return client.Stop(ctx, "web", 0) }, http.MethodPost, "/containers/web/stop", ""},
		{func() error { return client.Restart(ctx, "web", 1500*time.Millisecond) }, http.MethodPost, "/containers/web/restart", "t=2"},
		{func() error { return client.Pause(ctx, "web") }, http.MethodPost, "/containers/web/pause", ""},
		{func() error { return client.Unpause(ctx, "web") }, http.MethodPost, "/containers/web/unpause", ""},
		{func() error { return client.Kill(ctx, "web", "") }, http.MethodPost, "/containers/web/kill", ""},
		{func() error { return client.Kill(ctx, "web", "SIGTERM") }, http.MethodPost, "/containers/web/kill", "signal=SIGTERM"},
		{func() error { return client.Remove(ctx, "web", false, false) }, http.MethodDelete, "/containers/web", ""},
		{func() error { return client.Remove(ctx, "web", true, true) }, http.MethodDelete, "/containers/web", "force=1&v=1"},
	}
	for _, test := range tests {
		if err := test.run(); err != nil {
			t.Fatalf("%s %s: %v", test.method, test.path, err)
		}
		request := engine.Requests()[len(engine.Requests())-1]
		if request.Method != test.method || request.Path != test.path || request.Query.Encode() != test.query {
			t.Fatalf("request = %s %s?%s, want %s %s?%s", request.Method, request.Path, request.Query.Encode(), test.method, test.path, test.query)
		}
	}
	if err := client.Start(ctx, "nope"); !NotFound(err) {
		t.Fatalf("missing container start = %v", err)
	}
}

func TestEventsStream(t *testing.T) {
	engine := dockertest.Start(t, false)
	client, _, err := Dial(context.Background(), engine.Socket)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := client.Events(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	request := engine.Requests()[len(engine.Requests())-1]
	if request.Path != "/events" || request.Query.Get("filters") != `{"type":["container"]}` {
		t.Fatalf("events request = %+v", request)
	}
	engine.Emit("exec_start: sh -c healthcheck", "web")
	engine.Emit("health_status: unhealthy", "web")
	first, err := stream.Next()
	if err != nil || first.Changes() || first.Name != "web" {
		t.Fatalf("first = %+v, %v", first, err)
	}
	second, err := stream.Next()
	if err != nil || !second.Changes() || second.ID != "id-web" || second.Time.IsZero() {
		t.Fatalf("second = %+v, %v", second, err)
	}
	stream.Close()
	if _, err := stream.Next(); err == nil {
		t.Fatal("a closed stream kept reading")
	}
}

func TestLogsReadOnlyWhatIsNew(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetContainers(dockertest.Container{ID: "b", Name: "tty", State: "running", TTY: true})
	engine.SetLogs("tty", []byte("2026-11-30T10:00:00Z old\r\n2026-11-30T10:00:01Z new\r\n"))
	client, _, err := Dial(context.Background(), engine.Socket)
	if err != nil {
		t.Fatal(err)
	}
	// The fake ignores since and answers both lines, as engines that round
	// it down do.
	lines, err := client.Logs(context.Background(), "tty", 100, true, time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC))
	if err != nil || len(lines) != 1 || lines[0].Text != "new" {
		t.Fatalf("lines = %+v, %v", lines, err)
	}
	if since := engine.Requests()[len(engine.Requests())-1].Query.Get("since"); since != "1796032800.000000000" {
		t.Fatalf("since = %q", since)
	}
}

func TestStorage(t *testing.T) {
	engine := dockertest.Start(t, false)
	engine.SetStorage(
		`{"Images":[{"Id":"sha256:aaaaaaaaaaaaaaaa","RepoTags":["nginx:1.27"],"Size":100,"SharedSize":40,"Containers":2},
			{"Id":"sha256:bbbbbbbbbbbbbbbb","RepoTags":["<none>:<none>"],"Size":100,"SharedSize":40,"Containers":0}],
		"Volumes":[{"Name":"data","UsageData":{"Size":7,"RefCount":1},"Labels":{"com.docker.compose.project":"site"}},{"Name":"unmeasured"}],
		"BuildCache":[{"Size":5},{"Size":50,"InUse":true},{"Size":500,"Shared":true}]}`,
		`[{"Id":"n1","Name":"bridge","IPAM":{"Config":[{"Subnet":"172.17.0.0/16"}]}},{"Id":"n2","Name":"site_default"}]`)
	client, _, err := Dial(context.Background(), engine.Socket)
	if err != nil {
		t.Fatal(err)
	}
	storage, err := client.Storage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if images, bytes := storage.Unused(); images != 1 || bytes != 65 {
		t.Fatalf("unused = %d images, %d bytes", images, bytes)
	}
	if label := storage.Images[1].Label(); label != "untagged bbbbbbbbbbbb" {
		t.Fatalf("label = %q", label)
	}
	if v := storage.Volumes; v[0].Size != 7 || v[0].Project != "site" || v[1].Size != -1 {
		t.Fatalf("volumes = %+v", v)
	}
	if n := storage.Networks; !n[0].BuiltIn() || n[0].Subnet != "172.17.0.0/16" || n[1].BuiltIn() {
		t.Fatalf("networks = %+v", n)
	}
	if err := client.RemoveImage(context.Background(), storage.Images[1].ID, false); err != nil {
		t.Fatal(err)
	}
	if last := engine.Requests()[len(engine.Requests())-1]; last.Method != http.MethodDelete || last.Path != "/images/sha256:bbbbbbbbbbbbbbbb" || last.Query.Has("force") {
		t.Fatalf("remove = %+v", last)
	}
}

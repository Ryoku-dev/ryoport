// Package dockertest serves a fake Docker Engine API, or Podman's compatible
// one, on a temporary unix socket for tests.
package dockertest

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Request is one request the fake engine answered.
type Request struct {
	Method string
	Path   string // without the /vX.Y prefix
	Query  url.Values
}

// Port is one container port; HostPort zero leaves it unpublished.
type Port struct {
	ContainerPort int
	Protocol      string
	HostIP        string
	HostPort      int
}

// Container is what the fake engine reports for one container.
type Container struct {
	ID       string
	Name     string
	Image    string
	State    string
	ExitCode int
	Health   string
	OOM      bool
	TTY      bool
	Ports    []Port
	Project  string
	// DependsOn is compose's label as it writes it, "db:service_started:true".
	DependsOn string
	Env       []string
}

type Engine struct {
	Socket string
	podman bool

	mu         sync.Mutex
	containers []Container
	logs       map[string][]byte
	stats      map[string]string
	usage      string
	networks   string
	requests   []Request
	events     chan []byte
	opened     chan struct{}
}

var versionPrefix = regexp.MustCompile(`^/v[0-9]+\.[0-9]+`)

// Start serves a fake engine until the test ends: Docker 28 shaped, or
// Podman 5 shaped when podman is true.
func Start(t testing.TB, podman bool) *Engine {
	t.Helper()
	dir, err := os.MkdirTemp("", "dkt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	engine := &Engine{
		Socket: filepath.Join(dir, "engine.sock"),
		podman: podman,
		logs:   make(map[string][]byte),
		stats:  make(map[string]string),
		events: make(chan []byte, 16),
		opened: make(chan struct{}, 16),
	}
	listener, err := net.Listen("unix", engine.Socket)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(engine)
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)
	return engine
}

func (e *Engine) SetContainers(containers ...Container) {
	e.mu.Lock()
	e.containers = append([]Container(nil), containers...)
	e.mu.Unlock()
}

// SetLogs sets the raw body /logs answers for a container.
func (e *Engine) SetLogs(name string, body []byte) {
	e.mu.Lock()
	e.logs[name] = body
	e.mu.Unlock()
}

// SetStats sets the JSON /stats answers for a container.
func (e *Engine) SetStats(name, body string) {
	e.mu.Lock()
	e.stats[name] = body
	e.mu.Unlock()
}

// SetStorage sets the JSON /system/df and /networks answer.
func (e *Engine) SetStorage(usage, networks string) {
	e.mu.Lock()
	e.usage, e.networks = usage, networks
	e.mu.Unlock()
}

func (e *Engine) Requests() []Request {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]Request(nil), e.requests...)
}

// Count is how many requests matched method and path.
func (e *Engine) Count(method, path string) int {
	count := 0
	for _, request := range e.Requests() {
		if request.Method == method && request.Path == path {
			count++
		}
	}
	return count
}

// Emit sends one container event to the open event stream.
func (e *Engine) Emit(action, name string) {
	body, _ := json.Marshal(map[string]any{
		"Type": "container", "Action": action, "status": action, "id": "id-" + name,
		"Actor": map[string]any{"ID": "id-" + name, "Attributes": map[string]string{"name": name, "secret": "label value"}},
		"time":  1700000000, "timeNano": int64(1700000000) * 1e9,
	})
	e.events <- body
}

// Opened receives once each time a client opens the event stream.
func (e *Engine) Opened() <-chan struct{} { return e.opened }

func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := versionPrefix.ReplaceAllString(r.URL.Path, "")
	e.mu.Lock()
	e.requests = append(e.requests, Request{Method: r.Method, Path: path, Query: r.URL.Query()})
	e.mu.Unlock()
	if e.podman {
		w.Header().Set("Api-Version", "1.41")
		w.Header().Set("Libpod-Api-Version", "5.2.0")
		w.Header().Set("Server", "Libpod/5.2.0 (linux)")
	} else {
		w.Header().Set("Api-Version", "1.49")
		w.Header().Set("Server", "Docker/28.1.1 (linux)")
	}
	switch {
	case path == "/_ping":
		_, _ = w.Write([]byte("OK"))
	case path == "/version":
		e.version(w)
	case path == "/events":
		e.stream(w, r)
	case path == "/containers/json":
		e.list(w)
	case strings.HasPrefix(path, "/containers/"):
		e.container(w, r, strings.TrimPrefix(path, "/containers/"))
	case path == "/system/df":
		e.mu.Lock()
		defer e.mu.Unlock()
		_, _ = w.Write([]byte(e.usage))
	case path == "/networks":
		e.mu.Lock()
		defer e.mu.Unlock()
		_, _ = w.Write([]byte(e.networks))
	case r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

func (e *Engine) version(w http.ResponseWriter) {
	if e.podman {
		_, _ = w.Write([]byte(`{"Platform":{"Name":"linux/amd64"},"Components":[{"Name":"Podman Engine","Version":"5.2.0","Details":{"APIVersion":"5.2.0"}}],"Version":"5.2.0","ApiVersion":"1.41","MinAPIVersion":"1.24","Os":"linux","Arch":"amd64"}`))
		return
	}
	_, _ = w.Write([]byte(`{"Platform":{"Name":"Docker Engine - Community"},"Components":[{"Name":"Engine","Version":"28.1.1"},{"Name":"containerd","Version":"1.7.27"}],"Version":"28.1.1","ApiVersion":"1.49","MinAPIVersion":"1.24","Os":"linux","Arch":"amd64"}`))
}

func (e *Engine) stream(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.(http.Flusher).Flush()
	e.opened <- struct{}{}
	for {
		select {
		case <-r.Context().Done():
			return
		case body := <-e.events:
			_, _ = w.Write(append(body, '\n'))
			w.(http.Flusher).Flush()
		}
	}
}

func (e *Engine) find(name string) (Container, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, container := range e.containers {
		if container.Name == name || container.ID == name {
			return container, true
		}
	}
	return Container{}, false
}

func (e *Engine) list(w http.ResponseWriter) {
	e.mu.Lock()
	containers := append([]Container(nil), e.containers...)
	e.mu.Unlock()
	out := make([]map[string]any, 0, len(containers))
	for _, c := range containers {
		out = append(out, map[string]any{"Id": c.ID, "Names": []string{"/" + c.Name}, "Image": c.Image, "State": c.State, "Status": status(c)})
	}
	_ = json.NewEncoder(w).Encode(out)
}

func status(c Container) string {
	switch c.State {
	case "running":
		if c.Health == "" {
			return "Up 5 minutes"
		}
		if c.Health == "starting" {
			return "Up 5 seconds (health: starting)"
		}
		return "Up 5 minutes (" + c.Health + ")"
	case "exited":
		return "Exited (" + strconv.Itoa(c.ExitCode) + ") 3 minutes ago"
	}
	return strings.ToUpper(c.State[:1]) + c.State[1:]
}

func (e *Engine) container(w http.ResponseWriter, r *http.Request, rest string) {
	name, verb, _ := strings.Cut(rest, "/")
	c, ok := e.find(name)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprintf(w, `{"message":"No such container: %s"}`, name)
		return
	}
	switch {
	case r.Method == http.MethodDelete && verb == "":
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost:
		w.WriteHeader(http.StatusNoContent)
	case verb == "json":
		_ = json.NewEncoder(w).Encode(inspect(c))
	case verb == "logs":
		e.mu.Lock()
		body := e.logs[c.Name]
		e.mu.Unlock()
		_, _ = w.Write(body)
	case verb == "stats":
		e.mu.Lock()
		body := e.stats[c.Name]
		e.mu.Unlock()
		_, _ = w.Write([]byte(body))
	default:
		http.NotFound(w, r)
	}
}

func inspect(c Container) map[string]any {
	state := map[string]any{
		"Status": c.State, "Running": c.State == "running", "Paused": c.State == "paused",
		"ExitCode": c.ExitCode, "OOMKilled": c.OOM, "Error": "",
		"StartedAt": "2026-11-30T10:00:00.123456789Z", "FinishedAt": "0001-01-01T00:00:00Z",
	}
	if c.Health != "" {
		state["Health"] = map[string]any{"Status": c.Health, "FailingStreak": 0, "Log": []any{}}
	}
	ports := map[string]any{}
	for _, port := range c.Ports {
		key := strconv.Itoa(port.ContainerPort) + "/" + port.Protocol
		if port.HostPort == 0 {
			ports[key] = nil
			continue
		}
		binding := map[string]string{"HostIp": port.HostIP, "HostPort": strconv.Itoa(port.HostPort)}
		existing, _ := ports[key].([]map[string]string)
		ports[key] = append(existing, binding)
	}
	labels := map[string]string{}
	if c.Project != "" {
		labels["com.docker.compose.project"] = c.Project
		labels["com.docker.compose.service"] = c.Name
		labels["com.docker.compose.project.working_dir"] = "/srv/" + c.Project
		labels["com.docker.compose.project.config_files"] = "/srv/" + c.Project + "/compose.yaml"
		labels["com.docker.compose.depends_on"] = c.DependsOn
	}
	return map[string]any{
		"Id": c.ID, "Name": "/" + c.Name, "Created": "2026-11-30T09:59:00Z",
		"Path": "/docker-entrypoint.sh", "Args": []string{"nginx", "-g", "daemon off;"},
		"Image": "sha256:" + c.ID, "State": state, "RestartCount": 0,
		"Config":     map[string]any{"Image": c.Image, "Tty": c.TTY, "Env": c.Env, "Labels": labels},
		"HostConfig": map[string]any{"RestartPolicy": map[string]any{"Name": "unless-stopped", "MaximumRetryCount": 0}},
		"Mounts":     []map[string]any{{"Type": "volume", "Name": "data", "Source": "/var/lib/docker/volumes/data/_data", "Destination": "/data", "RW": true}},
		"NetworkSettings": map[string]any{
			"Ports":    ports,
			"Networks": map[string]any{"bridge": map[string]any{"IPAddress": "172.17.0.2", "Gateway": "172.17.0.1", "MacAddress": "02:42:ac:11:00:02"}},
		},
	}
}

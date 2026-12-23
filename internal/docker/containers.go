package docker

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Summary is one entry of the container list.
type Summary struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Image  string `json:"image"`
	State  string `json:"state"`
	Status string `json:"status"`
}

// Container is the part of an inspect answer Ryoport shows. The environment
// is only counted: its values often hold secrets and never leave the engine.
type Container struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Image         string    `json:"image"`
	ImageID       string    `json:"imageId"`
	State         string    `json:"state"`
	Health        string    `json:"health,omitempty"`
	ExitCode      int       `json:"exitCode"`
	Error         string    `json:"error,omitempty"`
	OOMKilled     bool      `json:"oomKilled,omitempty"`
	Created       time.Time `json:"created"`
	StartedAt     time.Time `json:"startedAt"`
	FinishedAt    time.Time `json:"finishedAt"`
	RestartCount  int       `json:"restartCount"`
	Command       []string  `json:"command"`
	TTY           bool      `json:"tty"`
	Ports         []Port    `json:"ports"`
	Mounts        []Mount   `json:"mounts"`
	Networks      []Network `json:"networks"`
	EnvCount      int       `json:"envCount"`
	RestartPolicy string    `json:"restartPolicy"`
	MaxRetries    int       `json:"maxRetries,omitempty"`
	Compose       Compose   `json:"compose"`
}

// Port is one container port, published to the host when HostPort is set.
type Port struct {
	ContainerPort int    `json:"containerPort"`
	Protocol      string `json:"protocol"`
	HostIP        string `json:"hostIp,omitempty"`
	HostPort      int    `json:"hostPort,omitempty"`
}

// Published reports whether the port is reachable from the host.
func (p Port) Published() bool { return p.HostPort > 0 }

// URL is the address a browser opens for a published port: localhost when the
// port listens on every address, the bound address otherwise.
func (p Port) URL() string {
	if !p.Published() {
		return ""
	}
	host := p.HostIP
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(p.HostPort))
}

type Mount struct {
	Type        string `json:"type"`
	Name        string `json:"name,omitempty"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	ReadOnly    bool   `json:"readOnly"`
}

type Network struct {
	Name    string `json:"name"`
	IP      string `json:"ip,omitempty"`
	IPv6    string `json:"ipv6,omitempty"`
	Gateway string `json:"gateway,omitempty"`
	MAC     string `json:"mac,omitempty"`
}

// Compose names the compose project a container belongs to, from the labels
// docker compose and podman-compose both write.
type Compose struct {
	Project    string `json:"project,omitempty"`
	Service    string `json:"service,omitempty"`
	WorkingDir string `json:"workingDir,omitempty"`
	// Files are the compose files the project came from, and DependsOn the
	// services this one waits for.
	Files     []string `json:"files,omitempty"`
	DependsOn []string `json:"dependsOn,omitempty"`
}

// List returns every container, running or not.
func (c *Client) List(ctx context.Context) ([]Summary, error) {
	var raw []struct {
		ID     string `json:"Id"`
		Names  []string
		Image  string
		State  string
		Status string
	}
	if err := c.getJSON(ctx, "/containers/json", url.Values{"all": {"1"}}, &raw); err != nil {
		return nil, err
	}
	out := make([]Summary, 0, len(raw))
	for _, item := range raw {
		name := item.ID
		if len(item.Names) > 0 {
			name = strings.TrimPrefix(item.Names[0], "/")
		}
		out = append(out, Summary{ID: item.ID, Name: name, Image: item.Image, State: strings.ToLower(item.State), Status: item.Status})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

type inspectAnswer struct {
	ID      string `json:"Id"`
	Name    string
	Created string
	Path    string
	Args    []string
	Image   string
	State   struct {
		Status     string
		ExitCode   int
		Error      string
		OOMKilled  bool
		StartedAt  string
		FinishedAt string
		Health     *struct{ Status string }
		// Older Podman releases name the health block Healthcheck.
		Healthcheck *struct{ Status string }
	}
	RestartCount int
	Config       struct {
		Image  string
		Tty    bool
		Env    []json.RawMessage
		Labels map[string]string
	}
	HostConfig struct {
		RestartPolicy struct {
			Name              string
			MaximumRetryCount int
		}
	}
	Mounts []struct {
		Type        string
		Name        string
		Source      string
		Destination string
		RW          bool
	}
	NetworkSettings struct {
		Ports    map[string][]struct{ HostIP, HostPort string }
		Networks map[string]struct {
			IPAddress         string
			GlobalIPv6Address string
			Gateway           string
			MacAddress        string
		}
	}
}

// Inspect reads one container by name or id.
func (c *Client) Inspect(ctx context.Context, name string) (Container, error) {
	var raw inspectAnswer
	if err := c.getJSON(ctx, containerPath(name, "/json"), nil, &raw); err != nil {
		return Container{}, err
	}
	return raw.container(), nil
}

func (raw inspectAnswer) container() Container {
	out := Container{
		ID: raw.ID, Name: strings.TrimPrefix(raw.Name, "/"), Image: raw.Config.Image, ImageID: raw.Image,
		State: strings.ToLower(raw.State.Status), ExitCode: raw.State.ExitCode, Error: raw.State.Error,
		OOMKilled: raw.State.OOMKilled, Created: engineTime(raw.Created), StartedAt: engineTime(raw.State.StartedAt),
		FinishedAt: engineTime(raw.State.FinishedAt), RestartCount: raw.RestartCount, TTY: raw.Config.Tty,
		EnvCount: len(raw.Config.Env), RestartPolicy: raw.HostConfig.RestartPolicy.Name,
		MaxRetries: raw.HostConfig.RestartPolicy.MaximumRetryCount,
		Compose: Compose{
			Project:    firstLabel(raw.Config.Labels, "com.docker.compose.project", "io.podman.compose.project"),
			Service:    firstLabel(raw.Config.Labels, "com.docker.compose.service", "io.podman.compose.service"),
			WorkingDir: firstLabel(raw.Config.Labels, "com.docker.compose.project.working_dir", "io.podman.compose.project.working_dir"),
			Files:      splitLabel(raw.Config.Labels["com.docker.compose.project.config_files"]),
		},
	}
	// "db:service_healthy:false,redis:service_started:true"
	for _, item := range splitLabel(raw.Config.Labels["com.docker.compose.depends_on"]) {
		service, _, _ := strings.Cut(item, ":")
		out.Compose.DependsOn = append(out.Compose.DependsOn, service)
	}
	if raw.State.Health != nil {
		out.Health = strings.ToLower(raw.State.Health.Status)
	} else if raw.State.Healthcheck != nil {
		out.Health = strings.ToLower(raw.State.Healthcheck.Status)
	}
	if raw.Path != "" {
		out.Command = append([]string{raw.Path}, raw.Args...)
	}
	for key, bindings := range raw.NetworkSettings.Ports {
		portText, protocol, _ := strings.Cut(key, "/")
		containerPort, _ := strconv.Atoi(portText)
		if protocol == "" {
			protocol = "tcp"
		}
		if len(bindings) == 0 {
			out.Ports = append(out.Ports, Port{ContainerPort: containerPort, Protocol: protocol})
			continue
		}
		for _, binding := range bindings {
			hostPort, _ := strconv.Atoi(binding.HostPort)
			out.Ports = append(out.Ports, Port{ContainerPort: containerPort, Protocol: protocol, HostIP: binding.HostIP, HostPort: hostPort})
		}
	}
	sort.Slice(out.Ports, func(i, j int) bool {
		a, b := out.Ports[i], out.Ports[j]
		if a.ContainerPort != b.ContainerPort {
			return a.ContainerPort < b.ContainerPort
		}
		if a.Protocol != b.Protocol {
			return a.Protocol < b.Protocol
		}
		if a.HostPort != b.HostPort {
			return a.HostPort < b.HostPort
		}
		return a.HostIP < b.HostIP
	})
	for _, mount := range raw.Mounts {
		out.Mounts = append(out.Mounts, Mount{Type: mount.Type, Name: mount.Name, Source: mount.Source, Destination: mount.Destination, ReadOnly: !mount.RW})
	}
	for name, network := range raw.NetworkSettings.Networks {
		out.Networks = append(out.Networks, Network{Name: name, IP: network.IPAddress, IPv6: network.GlobalIPv6Address, Gateway: network.Gateway, MAC: network.MacAddress})
	}
	sort.Slice(out.Networks, func(i, j int) bool { return out.Networks[i].Name < out.Networks[j].Name })
	return out
}

// Env reads a container's environment as NAME=value lines. Inspect leaves it
// out because the values are often secrets.
func (c *Client) Env(ctx context.Context, name string) ([]string, error) {
	var raw struct{ Config struct{ Env []string } }
	if err := c.getJSON(ctx, containerPath(name, "/json"), nil, &raw); err != nil {
		return nil, err
	}
	return raw.Config.Env, nil
}

func splitLabel(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, ",")
}

func firstLabel(labels map[string]string, keys ...string) string {
	for _, key := range keys {
		if value := labels[key]; value != "" {
			return value
		}
	}
	return ""
}

// engineTime parses the engine's RFC 3339 times. The zero time Docker writes
// for "never" stays the zero time.Time.
func engineTime(value string) time.Time {
	at, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || at.Year() <= 1 {
		return time.Time{}
	}
	return at
}

const actionTimeout = 30 * time.Second

func (c *Client) post(ctx context.Context, name, verb string, query url.Values, timeout time.Duration) error {
	return c.call(ctx, http.MethodPost, containerPath(name, "/"+verb), query, timeout, nil)
}

func (c *Client) Start(ctx context.Context, name string) error {
	return c.post(ctx, name, "start", nil, actionTimeout)
}

// Stop asks the container to stop and kills it after timeout. A zero
// timeout uses the container's own stop timeout.
func (c *Client) Stop(ctx context.Context, name string, timeout time.Duration) error {
	return c.post(ctx, name, "stop", stopQuery(timeout), stopWait(timeout))
}

func (c *Client) Restart(ctx context.Context, name string, timeout time.Duration) error {
	return c.post(ctx, name, "restart", stopQuery(timeout), stopWait(timeout))
}

func (c *Client) Pause(ctx context.Context, name string) error {
	return c.post(ctx, name, "pause", nil, actionTimeout)
}

func (c *Client) Unpause(ctx context.Context, name string) error {
	return c.post(ctx, name, "unpause", nil, actionTimeout)
}

// Kill sends signal, or the engine's default SIGKILL when signal is empty.
func (c *Client) Kill(ctx context.Context, name, signal string) error {
	var query url.Values
	if signal != "" {
		query = url.Values{"signal": {signal}}
	}
	return c.post(ctx, name, "kill", query, actionTimeout)
}

// Remove deletes the container; force stops it first and volumes also
// deletes its anonymous volumes.
func (c *Client) Remove(ctx context.Context, name string, force, volumes bool) error {
	query := url.Values{}
	if force {
		query.Set("force", "1")
	}
	if volumes {
		query.Set("v", "1")
	}
	return c.call(ctx, http.MethodDelete, containerPath(name, ""), query, actionTimeout, nil)
}

func stopQuery(timeout time.Duration) url.Values {
	if timeout <= 0 {
		return nil
	}
	return url.Values{"t": {strconv.Itoa(int((timeout + time.Second - 1) / time.Second))}}
}

// stopWait leaves the engine time to wait out the stop timeout and then kill.
func stopWait(timeout time.Duration) time.Duration {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return timeout + actionTimeout
}

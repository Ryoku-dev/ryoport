package docker

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Engine is the program answering on the socket.
type Engine string

const (
	EngineDocker Engine = "docker"
	EnginePodman Engine = "podman"
)

// Label is the engine's name as a person reads it.
func (e Engine) Label() string {
	if e == EnginePodman {
		return "Podman"
	}
	return "Docker"
}

// Problem is why containers cannot be managed here.
type Problem string

const (
	ProblemNone         Problem = ""
	ProblemNotInstalled Problem = "not-installed"
	ProblemNotRunning   Problem = "not-running"
	ProblemPermission   Problem = "permission"
)

// Caps is what this computer can do with containers. It stays comparable so
// the store can tell a changed answer from a repeated one.
type Caps struct {
	// Installed is true when a docker or podman command is on PATH or an
	// engine socket exists.
	Installed bool
	// Reachable is true when an engine answered its ping.
	Reachable bool
	// Engine is the engine that answered, or the one installed when none did.
	Engine     Engine
	Version    string
	APIVersion string
	// Socket is the socket that answered, or the first one that exists.
	Socket string
	// CLI is the path of the command that matches Engine, empty when that
	// command is not installed.
	CLI     string
	Problem Problem
}

// Command builds argv for the engine's own command pointed at the socket
// that answered, so a terminal opened from Ryoport sees the same containers.
// It returns nil when no matching command is installed.
func (c Caps) Command(args ...string) []string {
	if c.CLI == "" {
		return nil
	}
	argv := []string{c.CLI}
	switch {
	case c.Socket == "":
	case filepath.Base(c.CLI) != "podman":
		argv = append(argv, "--host", "unix://"+c.Socket)
	case c.Socket != podmanUserSocket():
		argv = append(argv, "--remote", "--url", "unix://"+c.Socket)
	}
	return append(argv, args...)
}

// systemSocket is a variable so tests can point it at a temporary socket.
var systemSocket = "/var/run/docker.sock"

// Candidates lists the engine sockets in the order they are tried:
// $DOCKER_HOST when it names a unix socket, the system Docker socket,
// rootless Docker, then the rootless Podman API socket.
func Candidates() []string {
	var out []string
	add := func(path string) {
		if path == "" {
			return
		}
		for _, seen := range out {
			if seen == path {
				return
			}
		}
		out = append(out, path)
	}
	if host := os.Getenv("DOCKER_HOST"); strings.HasPrefix(host, "unix://") {
		add(strings.TrimPrefix(host, "unix://"))
	}
	add(systemSocket)
	if runtime := os.Getenv("XDG_RUNTIME_DIR"); runtime != "" {
		add(filepath.Join(runtime, "docker.sock"))
	}
	add(podmanUserSocket())
	return out
}

func podmanUserSocket() string {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return ""
	}
	return filepath.Join(runtime, "podman", "podman.sock")
}

// lookPath is a variable so tests can decide which commands exist.
var lookPath = exec.LookPath

const detectTimeout = 3 * time.Second

// Detect finds the first socket whose engine answers and returns a client
// for it. When none answers, the client is nil and Caps.Problem says why.
func Detect(ctx context.Context) (Caps, *Client) {
	docker, _ := lookPath("docker")
	podman, _ := lookPath("podman")
	caps := Caps{Installed: docker != "" || podman != ""}
	var firstErr error
	for _, socket := range Candidates() {
		info, err := os.Stat(socket)
		if err != nil || info.Mode()&os.ModeSocket == 0 {
			continue
		}
		caps.Installed = true
		if caps.Socket == "" {
			caps.Socket = socket
		}
		dialCtx, cancel := context.WithTimeout(ctx, detectTimeout)
		client, version, err := Dial(dialCtx, socket)
		cancel()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		caps.Reachable = true
		caps.Socket = socket
		caps.Engine = version.Engine
		caps.Version = version.Version
		caps.APIVersion = version.APIVersion
		caps.CLI = matchingCLI(caps.Engine, docker, podman)
		return caps, client
	}
	switch {
	case !caps.Installed:
		caps.Problem = ProblemNotInstalled
	case ProblemOf(firstErr) == ProblemPermission:
		caps.Problem = ProblemPermission
	default:
		caps.Problem = ProblemNotRunning
	}
	caps.Engine = EngineDocker
	if docker == "" && podman != "" || strings.HasSuffix(caps.Socket, "/podman.sock") {
		caps.Engine = EnginePodman
	}
	caps.CLI = matchingCLI(caps.Engine, docker, podman)
	return caps, nil
}

// matchingCLI picks the engine's own command. The docker command also talks
// to Podman's compatible socket, but podman cannot drive a Docker daemon.
func matchingCLI(engine Engine, docker, podman string) string {
	if engine == EnginePodman && podman != "" {
		return podman
	}
	return docker
}

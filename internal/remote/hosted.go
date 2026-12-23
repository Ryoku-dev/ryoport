package remote

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// Engines that run things on a server.
const (
	Docker  = "docker"
	Podman  = "podman"
	Libvirt = "libvirt"
)

// Hosted is a container or a machine that runs, or could, on a server.
type Hosted struct {
	Engine string
	Name   string
	// State is running, paused, exited and so on, in the engine's own word.
	State string
	// Detail is a container's image and how long it has been so.
	Detail string
}

// Up reports whether it can be stopped.
func (h Hosted) Up() bool {
	switch h.State {
	case "running", "paused", "restarting", "stopping":
		return true
	}
	return false
}

// hostedMost is how many containers of one server are listed.
const hostedMost = 200

// hostedScript lists what the server runs. podman often answers to docker's
// name too, so the first of them that answers is the one that is listed. None
// may read the rest of the script as its input, or keep the probe waiting.
const hostedScript = `for engine in docker podman; do
command -v $engine >/dev/null 2>&1 || continue
found=$(timeout 4 $engine ps -a --format "{{.Names}}|{{.State}}|{{.Image}}|{{.Status}}" </dev/null 2>/dev/null) || continue
echo "$found" | awk -v e=$engine "NF&&NR<=200{print \"hosted.\" e \".\" NR \"=\" \$0}"
break
done
if command -v virsh >/dev/null 2>&1; then
for state in running paused shutoff; do
timeout 4 virsh -r -c qemu:///system list --state-$state --name </dev/null 2>/dev/null | awk -v s=$state "NF{print \"hosted.libvirt.\" s NR \"=\" \$0 \"|\" s}"
done
fi`

func hostedOf(values map[string]string) []Hosted {
	var out []Hosted
	for key, value := range values {
		rest, ok := strings.CutPrefix(key, "hosted.")
		if !ok {
			continue
		}
		engine, _, _ := strings.Cut(rest, ".")
		parts := append(strings.SplitN(value, "|", 4), "", "", "")
		guest := Hosted{Engine: engine, Name: parts[0], State: strings.ToLower(parts[1]), Detail: parts[2]}
		if parts[3] != "" {
			guest.Detail += ", " + strings.ToLower(parts[3][:1]) + parts[3][1:]
		}
		if guest.State == "shutoff" {
			guest.State = "off"
		}
		if guest.Name != "" {
			out = append(out, guest)
		}
	}
	slices.SortFunc(out, func(a, b Hosted) int {
		return strings.Compare(a.Engine+"\x00"+a.Name, b.Engine+"\x00"+b.Name)
	})
	return out
}

// HostedCommand is what the server is told to do one act on name.
func HostedCommand(engine, name, action string) (string, error) {
	if name == "" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, "\x00\n\r") {
		return "", errors.New("bad name")
	}
	quoted := "'" + strings.ReplaceAll(name, "'", `'\''`) + "'"
	switch engine {
	case Docker, Podman:
		switch action {
		case "start", "stop", "restart":
			return engine + " " + action + " " + quoted, nil
		case "logs":
			return engine + " logs --tail " + strconv.Itoa(hostedMost) + " " + quoted, nil
		case "follow":
			return engine + " logs --follow --tail " + strconv.Itoa(hostedMost) + " " + quoted, nil
		}
	case Libvirt:
		verb, ok := map[string]string{"start": "start", "stop": "shutdown", "restart": "reboot"}[action]
		if ok {
			return "virsh -c qemu:///system " + verb + " " + quoted, nil
		}
	default:
		return "", errors.New("unknown engine")
	}
	return "", errors.New("unknown act")
}

// HostedAction starts, stops or restarts something a server runs.
func (m *Manager) HostedAction(ctx context.Context, alias, engine, name, action string) error {
	command, err := HostedCommand(engine, name, action)
	if err != nil {
		return err
	}
	output, exit, err := m.Run(ctx, alias, command)
	if err != nil || exit == 0 {
		return err
	}
	lines := strings.Split(strings.TrimSpace(output), "\n")
	return errors.New(lines[len(lines)-1])
}

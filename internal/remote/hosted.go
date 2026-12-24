package remote

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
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
	// Exit is the code it ended with, and the rest what its engine knows of
	// one that broke off.
	Exit  int
	OOM   bool
	Ended time.Time
	Error string
}

// Up reports whether it can be stopped.
func (h Hosted) Up() bool {
	switch h.State {
	case "running", "unhealthy", "paused", "restarting", "stopping":
		return true
	}
	return false
}

// hostedMost is how many containers of one server are listed.
const hostedMost = 200

// logMost is how many lines of its log are read.
const logMost = 1000

// hostedScript lists what the server runs. podman often answers to docker's
// name too, so the first of them that answers is the one that is listed. None
// may read the rest of the script as its input, or keep the probe waiting.
const hostedScript = `for engine in docker podman; do
command -v $engine >/dev/null 2>&1 || continue
found=$(timeout 4 $engine ps -a --format "{{.Names}}|{{.State}}|{{.Image}}|{{.Status}}" </dev/null 2>/dev/null) || continue
echo "$found" | awk -v e=$engine "NF&&NR<=200{print \"hosted.\" e \".\" NR \"=\" \$0}"
timeout 4 $engine ps -aq --filter status=exited </dev/null 2>/dev/null | head -n 60 | timeout 4 xargs -r $engine inspect --format "{{.Name}}|{{.State.ExitCode}}|{{.State.OOMKilled}}|{{.State.FinishedAt}}|{{.State.Error}}" 2>/dev/null | awk -F"|" "\$2+0{sub(/^\//,\"\"); print \"ended.\" NR \"=\" \$0}"
break
done
if command -v virsh >/dev/null 2>&1; then
for state in running paused shutoff; do
timeout 4 virsh -r -c qemu:///system list --state-$state --name </dev/null 2>/dev/null | awk -v s=$state "NF{print \"hosted.libvirt.\" s NR \"=\" \$0 \"|\" s}"
done
fi`

func hostedOf(values map[string]string) []Hosted {
	var out []Hosted
	ended := make(map[string][]string)
	for key, value := range values {
		if parts := strings.SplitN(value, "|", 5); strings.HasPrefix(key, "ended.") && len(parts) == 5 {
			ended[parts[0]] = parts
		}
	}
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
		if how := ended[guest.Name]; how != nil && guest.State == "exited" {
			guest.OOM, guest.Error = how[2] == "true", strings.TrimSpace(how[4])
			guest.Ended = engineTime(how[3])
		}
		if guest.State == "exited" && (brokeOff(parts[3]) || guest.OOM) {
			guest.State, guest.Exit = "failed", exitCode(parts[3])
		}
		if guest.State == "running" && strings.Contains(parts[3], "(unhealthy)") {
			guest.State = "unhealthy"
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

// brokeOff reports a container that ended by itself with an error, read from
// "Exited (1) 3 days ago". One that was stopped ends by a signal.
func brokeOff(status string) bool {
	return !slices.Contains([]int{0, 130, 137, 143}, exitCode(status))
}

func exitCode(status string) int {
	_, rest, _ := strings.Cut(status, "(")
	code, _, _ := strings.Cut(rest, ")")
	n, _ := strconv.Atoi(code)
	return n
}

// Volume is a disk or a pool on a server.
type Volume struct {
	Name            string
	TotalKb, UsedKb int64
	Pct             int
	// Health is how a pool says it is, empty for a disk.
	Health string
}

// Failing reports a pool that has lost a disk or worse.
func (v Volume) Failing() bool { return v.Health != "" && v.Health != "ONLINE" }

// volumeScript lists the local disks, each once, and the ZFS pools, whose
// datasets would each show the whole of it. A disk that hangs is given up.
const volumeScript = `
timeout 4 df -P -k -l 2>/dev/null </dev/null | awk "NR>1 && \$1 ~ /^\// && \$1 !~ /^\/dev\/(loop|sr)/ && \$6 !~ /^\/(boot|snap|run|dev|sys|proc)(\/|\$)/ && !seen[\$1]++ && n<12 {n++; m=\$6; for(i=7;i<=NF;i++) m=m \" \" \$i; print \"volume.\" n+100 \"=\" \$2 \"|\" \$3 \"|\" \$5 \"||\" m}"
if command -v zpool >/dev/null 2>&1; then
timeout 4 zpool list -Hp -o size,allocated,capacity,health,name </dev/null 2>/dev/null | awk "NR<=12{print \"volume.\" NR+200 \"=\" int(\$1/1024) \"|\" int(\$2/1024) \"|\" \$3 \"|\" \$4 \"|\" \$5}"
fi
`

func volumesOf(values map[string]string) []Volume {
	var out []Volume
	for _, key := range slices.Sorted(maps.Keys(values)) {
		if !strings.HasPrefix(key, "volume.") {
			continue
		}
		parts := strings.SplitN(values[key], "|", 5)
		if len(parts) != 5 || parts[4] == "" || parseInt64(parts[0]) <= 0 {
			continue
		}
		out = append(out, Volume{Name: parts[4], TotalKb: parseInt64(parts[0]), UsedKb: parseInt64(parts[1]), Pct: parseInt(strings.TrimSuffix(parts[2], "%")), Health: parts[3]})
	}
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
			return engine + " logs --timestamps --tail " + strconv.Itoa(logMost) + " " + quoted, nil
		case "follow":
			return engine + " logs --follow --tail " + strconv.Itoa(hostedMost) + " " + quoted, nil
		case "shell":
			return engine + " exec -it " + quoted + " sh -c 'command -v bash >/dev/null && exec bash || exec sh'", nil
		}
	case Libvirt:
		verb, ok := map[string]string{"start": "start", "stop": "shutdown", "restart": "reboot"}[action]
		if ok {
			return "virsh -c qemu:///system " + verb + " " + quoted, nil
		}
		switch action {
		case "shell":
			return "virsh -c qemu:///system console " + quoted, nil
		case "info":
			return `sh -c 'for what in dominfo domblklist domifaddr snapshot-list; do virsh -r -c qemu:///system $what "$1" 2>/dev/null; done' sh ` + quoted, nil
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

// HostedLoad is how busy one container of a server is.
type HostedLoad struct {
	Name string
	// CPU is in percent of one core, as its engine counts it.
	CPU float64
	Mem int64
}

// HostedLoads measures the running containers of engine on a server. It takes
// the engine about two seconds, so it is no part of the probe.
func (m *Manager) HostedLoads(ctx context.Context, alias, engine string) ([]HostedLoad, error) {
	if engine != Docker && engine != Podman {
		return nil, errors.New("unknown engine")
	}
	output, exit, err := m.Run(ctx, alias, "timeout 8 "+engine+` stats --no-stream --format "{{.Name}}|{{.CPUPerc}}|{{.MemUsage}}"`)
	if err != nil {
		return nil, err
	}
	if exit != 0 {
		return nil, errors.New(engine + " does not say how busy they are")
	}
	return hostedLoads(output), nil
}

func hostedLoads(output string) []HostedLoad {
	var out []HostedLoad
	for line := range strings.Lines(output) {
		parts := strings.Split(strings.TrimSpace(line), "|")
		if len(parts) != 3 {
			continue
		}
		cpu, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(parts[1]), "%"), 64)
		used, _, _ := strings.Cut(parts[2], "/")
		if mem := engineBytes(used); err == nil && mem >= 0 {
			out = append(out, HostedLoad{Name: parts[0], CPU: cpu, Mem: mem})
		}
	}
	return out
}

// engineBytes reads "96.2MiB" and podman's "96.2MB", or is -1.
func engineBytes(text string) int64 {
	text = strings.TrimSpace(text)
	number := strings.TrimRight(text, "kKMGTiB")
	value, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return -1
	}
	unit, base := text[len(number):], 1000.0
	if strings.Contains(unit, "i") {
		base = 1024
	}
	for range strings.Index("BKMGT", strings.ToUpper(unit + "B")[:1]) {
		value *= base
	}
	return int64(value)
}

// engineTime reads when something ended: Docker writes RFC 3339, Podman
// "2026-12-22 21:14:03.1 +0100 CET" in the server's own zone.
func engineTime(text string) time.Time {
	if parts := strings.Fields(text); len(parts) >= 3 {
		at, _ := time.Parse("2006-01-02 15:04:05 -0700", strings.Join(parts[:3], " "))
		return at.UTC()
	}
	at, _ := time.Parse(time.RFC3339, text)
	return at
}

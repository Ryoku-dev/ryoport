package remote

import (
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"io"
	"os/exec"
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/launch"
	"github.com/ryoku-dev/ryoport/internal/qmp"
)

// Look is how a running machine of a server is now: how busy it is, and what
// is on its screen.
type Look struct {
	// CPU is the share of its processors it takes.
	CPU         float64
	Mem, MaxMem int64
	// Screen is nil when it shows nothing or its host doesn't say.
	Screen *image.RGBA
}

const (
	// looksMost is how many screens are read at once: each is a picture that
	// comes through SSH.
	looksMost     = 6
	looksOutput   = 24 << 20
	screenMost    = 64 << 20
	domstatsTwice = `for i in 1 2; do
date +at=%s%N
LC_ALL=C timeout 5 virsh -r -c qemu:///system domstats --cpu-total --balloon --vcpu --list-running 2>/dev/null
[ $i = 1 ] && sleep 1
done
`
)

// OpenScreen shows the screen of a libvirt machine of alias in its viewer,
// which goes through SSH on its own.
func (m *Manager) OpenScreen(alias, name string) error {
	if !ValidAlias(alias) || name == "" || strings.HasPrefix(name, "-") {
		return errors.New("bad name")
	}
	viewer, err := exec.LookPath("virt-viewer")
	if err != nil {
		return errors.New("install virt-viewer to open the screen of a machine on a server")
	}
	argv, err := m.withPasswordEnv(alias, []string{viewer, "--connect", "qemu+ssh://" + alias + "/system", name})
	if err != nil {
		return err
	}
	return launch.Detached(argv, nil, nil)
}

// Looks reads how the running machines of libvirt on a server are. screens
// are those whose screen is wanted, the first of them where there are many.
func (m *Manager) Looks(ctx context.Context, alias string, screens []string) (map[string]Look, error) {
	output, exit, err := m.run(ctx, alias, looksScript(screens), looksOutput)
	if err != nil {
		return nil, err
	}
	if exit != 0 {
		return nil, errors.New("libvirt does not say how its machines are")
	}
	return looksOf(output), nil
}

func looksScript(screens []string) string {
	script := domstatsTwice
	if screens = screens[:min(len(screens), looksMost)]; len(screens) == 0 {
		return script
	}
	script += "for name in"
	for _, name := range screens {
		script += " '" + strings.ReplaceAll(name, "'", `'\''`) + "'"
	}
	return script + `; do
file=$(mktemp) || break
if timeout 5 virsh -c qemu:///system screenshot "$name" "$file" >/dev/null 2>&1 && [ -s "$file" ]; then
printf "screen=%s|" "$name"; gzip -1 -c "$file" | base64 | tr -d "\n"; echo
fi
rm -f "$file"
done
true`
}

// looksOf reads two samples of domstats, taken a second apart, and the
// screens after them.
func looksOf(output string) map[string]Look {
	out := make(map[string]Look)
	var at [2]int64
	spent, stats := [2]map[string]int64{}, map[string]map[string]int64{}
	sample, name := -1, ""
	for line := range strings.Lines(output) {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "Domain: '"); ok {
			name = strings.TrimSuffix(rest, "'")
			stats[name] = make(map[string]int64)
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		switch number, _ := strconv.ParseInt(value, 10, 64); {
		case key == "at" && sample < 1:
			sample++
			at[sample], spent[sample] = number, make(map[string]int64)
		case key == "screen":
			who, picture, _ := strings.Cut(value, "|")
			look := out[who]
			look.Screen = screenOf(picture)
			out[who] = look
		case sample < 0 || name == "":
		case key == "cpu.time":
			spent[sample][name] = number
			out[name] = Look{}
		default:
			stats[name][key] = number
		}
	}
	for name, look := range out {
		s := stats[name]
		before, seen := spent[0][name]
		if took := (at[1] - at[0]) * max(1, s["vcpu.current"]); seen && took > 0 && spent[1] != nil {
			look.CPU = min(1, max(0, float64(spent[1][name]-before)/float64(took)))
		}
		look.MaxMem = s["balloon.current"] << 10
		look.Mem = min(look.MaxMem, s["balloon.rss"]<<10)
		// what the machine says itself is truer than what its host has set aside
		if all, free := s["balloon.available"], s["balloon.unused"]; all > 0 && free > 0 {
			look.Mem = max(0, all-free) << 10
		}
		out[name] = look
	}
	return out
}

func screenOf(text string) *image.RGBA {
	packed, err := gzip.NewReader(base64.NewDecoder(base64.StdEncoding, strings.NewReader(text)))
	if err != nil {
		return nil
	}
	picture, _ := qmp.DecodeScreen(io.LimitReader(packed, screenMost))
	return picture
}

// SettingsOf are the settings of a machine or an LXC worth a line each, out of
// what its host prints: label and value by turns.
func SettingsOf(engine, text string) [][2]string {
	var out [][2]string
	add := func(label, value string) {
		if value = strings.TrimSpace(value); value != "" && value != "-" {
			out = append(out, [2]string{label, value})
		}
	}
	values, disks := make(map[string]string), []string(nil)
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if key, value, ok := strings.Cut(line, ":"); ok {
			values[key] = strings.TrimSpace(value)
		}
		fields := strings.Fields(line)
		switch {
		case len(fields) == 4 && strings.HasPrefix(fields[2], "ipv"):
			address, _, _ := strings.Cut(fields[3], "/")
			values["address"] = address
		case len(fields) == 2 && strings.HasPrefix(fields[1], "/"):
			disks = append(disks, fields[1])
		}
	}
	if engine == Libvirt {
		add("Address", values["address"])
		add("Cores", values["CPU(s)"])
		if kib := parseInt64(strings.TrimSuffix(values["Max memory"], " KiB")); kib > 0 {
			add("Memory", binarySize(kib<<10))
		}
		add("Starts itself", map[string]string{"enable": "Yes", "disable": "No"}[values["Autostart"]])
		for _, disk := range disks {
			add("Disk", disk)
		}
		return out
	}
	add("Cores", values["cores"])
	if mib := parseInt64(values["memory"]); mib > 0 {
		add("Memory", binarySize(mib<<20))
	}
	add("Starts itself", map[string]string{"1": "Yes", "0": "No"}[values["onboot"]])
	for _, slot := range []string{"scsi0", "virtio0", "sata0", "ide0", "rootfs"} {
		add("Disk", values[slot])
	}
	add("Network", values["net0"])
	return out
}

func binarySize(n int64) string {
	if n >= 1<<30 {
		return strconv.FormatFloat(float64(n)/(1<<30), 'f', -1, 64) + " GB"
	}
	return strconv.FormatInt(n>>20, 10) + " MB"
}

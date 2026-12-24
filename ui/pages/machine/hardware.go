package machine

import (
	"cmp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// choice is a value of the machine's configuration, its name and what it
// means.
type choice struct{ value, name, says string }

var screens = []choice{
	{"gtk", i18n.T("Window"), i18n.T("Opens in a window when it starts.")},
	{"spice", "SPICE", i18n.T("Opens in a SPICE viewer, which shares the clipboard.")},
	{"none", i18n.T("No screen"), i18n.T("Runs in the background. Reach it by SSH.")},
}

var networks = []choice{
	{"", i18n.T("Shared"), i18n.T("Uses this computer's connection. Others can't reach it.")},
	{"restrict", i18n.T("Isolated"), i18n.T("It reaches neither the internet, your network nor this computer. Only ports you forward lead in.")},
	{"none", i18n.T("No network card"), i18n.T("Nothing gets in or out, forwarded ports included.")},
}

func hostCores(e *env.Env) int { return max(e.Snap.HostStats.Cores, runtime.NumCPU()) }

func names(choices []choice) []string {
	out := make([]string, len(choices))
	for i, c := range choices {
		out[i] = c.name
	}
	return out
}

func screenOf(display string) int {
	switch strings.ToLower(strings.TrimSpace(display)) {
	case "spice":
		return 1
	case "none", "headless":
		return 2
	}
	return 0
}

// networkChoices are the networks to pick from: a bridge set by hand in the
// file is one more.
func networkChoices(now string) ([]choice, int) {
	if i := slices.IndexFunc(networks, func(c choice) bool { return c.value == now || c.value == "" && (now == "nat" || now == "user") }); i >= 0 {
		return networks, i
	}
	return append(slices.Clone(networks), choice{now, now, i18n.Tf("Joins your network through the bridge %s.", now)}), len(networks)
}

// settle is how long a stepper rests before its value is written, so a few
// clicks in a row are one change.
const settle = 700 * time.Millisecond

type hardwareState struct {
	cores, ram           kit.Stepper
	screen, network      kit.Picker
	tpm, secureBoot      kit.Toggle
	grow                 kit.Plaque
	coresLater, ramLater *time.Timer
	seen                 [4]string
	compute, screenRows  common.Group
	security             common.Group
}

func (h *hardwareState) reset() { h.seen = [4]string{} }

// sync takes over what the machine's file says, where that changed.
func (h *hardwareState) sync(e *env.Env, machine *store.Machine) {
	h.cores.Min, h.cores.Max, h.cores.Unit, h.cores.Editable = 1, max(hostCores(e), leadingInt(machine.Cores)), i18n.T("cores"), true
	h.ram.Min, h.ram.Max, h.ram.Unit, h.ram.Editable = 1, max(int(e.Snap.HostStats.MemoryTotal>>30), sizeGB(machine.RAM), 1), "GB", true
	if e.Snap.HostStats.MemoryTotal == 0 {
		h.ram.Max = 1024
	}
	now := [4]string{"c" + machine.Cores, "r" + machine.RAM, "t" + strconv.FormatBool(machine.TPM), "s" + strconv.FormatBool(machine.SecureBoot)}
	defaults := e.Snap.Settings.Defaults
	if now[0] != h.seen[0] {
		h.cores.Value = max(1, cmp.Or(leadingInt(machine.Cores), defaults.Cores))
	}
	if now[1] != h.seen[1] {
		h.ram.Value = max(1, cmp.Or(sizeGB(machine.RAM), defaults.RAMGB))
	}
	if now[2] != h.seen[2] {
		h.tpm.Value = machine.TPM
	}
	if now[3] != h.seen[3] {
		h.secureBoot.Value = machine.SecureBoot
	}
	h.seen = now
}

// later writes a setting once its control has rested. It is a timer, so a
// change made just before leaving the page is still written.
func later(timer **time.Timer, e *env.Env, name, key, value string) {
	if *timer != nil {
		(*timer).Stop()
	}
	ops := e.Ops
	*timer = time.AfterFunc(settle, func() { ops.SetConfig(name, key, value) })
}

func (v *View) layoutHardware(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	th, h, name := e.Th, &v.hardware, resource.Name
	if machine == nil {
		return kit.Text(th, th.T.Body, th.R.Fg2, i18n.T("Hardware details are not available."))(gtx)
	}
	h.sync(e, machine)
	off := resource.State == model.StateStopped || resource.State == model.StateAbsent
	tpm, secureBoot := h.tpm.Value, h.secureBoot.Value
	if h.grow.Clicked(gtx) {
		askSize(e, name, machine)
	}
	choices, network := networkChoices(machine.Network)

	automatic := func(value, plain string) string {
		if value == "" || value == "auto" {
			return i18n.Tf("%s Chosen for you until you set it.", plain)
		}
		return plain
	}
	compute := []common.Row{
		{Title: i18n.T("Processor"), Detail: automatic(machine.Cores, i18n.Tf("This computer has %s cores.", strconv.Itoa(hostCores(e)))), Control: func(gtx layout.Context) layout.Dimensions {
			return h.cores.Layout(gtx, th)
		}},
		{Title: i18n.T("Memory"), Detail: automatic(machine.RAM, ramWords(e)), Control: func(gtx layout.Context) layout.Dimensions {
			return h.ram.Layout(gtx, th)
		}},
		{Title: i18n.T("Disk"), Detail: diskWords(machine, off), Control: func(gtx layout.Context) layout.Dimensions {
			if !off {
				gtx = gtx.Disabled()
			}
			h.grow.Small, h.grow.Kind, h.grow.Icon, h.grow.Label = true, kit.PlaqueTonal, icons.Add, i18n.T("Grow…")
			if !machine.Installed {
				h.grow.Label = i18n.T("Change…")
			}
			return h.grow.Layout(gtx, th)
		}},
	}
	pick := func(p *kit.Picker, choices []choice, now int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(160))
			return p.Layout(gtx, th, "", names(choices), now)
		}
	}
	screenRows := []common.Row{
		{Title: i18n.T("Screen"), Detail: screens[screenOf(machine.Display)].says, Control: pick(&h.screen, screens, screenOf(machine.Display))},
		{Title: i18n.T("Network"), Detail: choices[network].says, Control: pick(&h.network, choices, network)},
	}
	security := []common.Row{
		{Title: i18n.T("Secure Boot"), Detail: i18n.T("It starts only systems signed by a known maker."), Control: func(gtx layout.Context) layout.Dimensions { return h.secureBoot.Layout(gtx, th) }},
		{Title: "TPM", Detail: i18n.T("A security chip, which Windows 11 asks for."), Control: func(gtx layout.Context) layout.Dimensions { return h.tpm.Layout(gtx, th) }},
	}
	group := func(g *common.Group, rows []common.Row) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return g.Layout(gtx, th, rows...) }
	}
	dims := common.Stack(gtx, th.Sp.S5,
		common.Section(th, i18n.T("Resources"), group(&h.compute, compute)),
		common.Section(th, i18n.T("Screen and network"), group(&h.screenRows, screenRows)),
		common.Section(th, i18n.T("Security"), group(&h.security, security)),
	)

	if h.cores.Changed() {
		later(&h.coresLater, e, name, "cpu_cores", strconv.Itoa(h.cores.Value))
	}
	if h.ram.Changed() {
		later(&h.ramLater, e, name, "ram", strconv.Itoa(h.ram.Value)+"G")
	}
	if i, ok := h.screen.Changed(gtx); ok {
		e.Ops.SetConfig(name, "display", screens[i].value)
	}
	if i, ok := h.network.Changed(gtx); ok {
		e.Ops.SetConfig(name, "network", choices[i].value)
	}
	if h.tpm.Value != tpm {
		e.Ops.SetConfig(name, "tpm", onOff(h.tpm.Value))
	}
	if h.secureBoot.Value != secureBoot {
		e.Ops.SetConfig(name, "secureboot", onOff(h.secureBoot.Value))
	}
	return dims
}

func ramWords(e *env.Env) string {
	if total := e.Snap.HostStats.MemoryTotal; total > 0 {
		return i18n.Tf("This computer has %s.", format.Bytes(int64(total)))
	}
	return i18n.T("Taken from this computer while it runs.")
}

func diskWords(machine *store.Machine, off bool) string {
	words := stoppedDisk(machine)
	if machine.Installed {
		words += i18n.T(" used. A disk can grow, not shrink.")
		if !off {
			words = i18n.Tf("%s used. Shut it down to grow the disk.", stoppedDisk(machine))
		}
	}
	return words
}

// askSize asks for the disk's new size. The guest still has to grow its own
// partition into it, which is said before and not after.
func askSize(e *env.Env, name string, machine *store.Machine) {
	have := sizeGB(machine.Disk)
	step, room := max(have, 8), ""
	if free := int(e.Snap.HostStats.VMDiskFree >> 30); free > 0 {
		step = min(step, max(8, free/2))
		room = i18n.Tf(" This computer has %s GB free.", strconv.Itoa(free))
	}
	prompt := env.Prompt{
		Title: i18n.Tf("Grow the disk of %s", name), Body: i18n.Tf("The system inside sees the extra room as free space. Grow its partition into it from there.%s", room),
		Label: i18n.T("New size in GB"), Value: strconv.Itoa(have + step), Action: i18n.T("Grow"),
		Check: func(text string) string {
			size, err := strconv.Atoi(strings.TrimSpace(text))
			switch {
			case err != nil || size < 1 || size > 16384:
				return i18n.T("Use a whole number of GB, such as 64.")
			case machine.Installed && size <= have:
				return i18n.Tf("It is %s GB now. A disk can only grow.", strconv.Itoa(have))
			}
			return ""
		},
		Run: func(text string) { e.Ops.Resize(name, strings.TrimSpace(text)+"G") },
	}
	if !machine.Installed {
		prompt.Title, prompt.Body, prompt.Action = i18n.Tf("Disk size of %s", name), i18n.T("The disk is made on the first start."), i18n.T("Save")
		prompt.Value = strconv.Itoa(cmp.Or(have, e.Snap.Settings.Defaults.DiskGB, 64))
		prompt.Run = func(text string) { e.Ops.SetConfig(name, "disk_size", strings.TrimSpace(text)+"G") }
	}
	e.Nav.AskText(prompt)
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

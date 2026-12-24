package machine

import (
	"image"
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
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

func proofFor(machine *store.Machine, resource model.Resource, events []model.Event, now time.Time) []common.Span {
	if machine == nil {
		return []common.Span{{Text: i18n.T("Machine details are still arriving.")}}
	}
	facts := hardwarePhrase(machine)
	switch resource.State {
	case model.StateRunning:
		if machine.RestartToApply {
			facts = "" // what it has now is not what is saved
		}
		opening := i18n.T("Running")
		if uptime := machineUptime(machine, resource.ID, events, now); uptime > 0 {
			opening += i18n.Tf(" for %s", format.Duration(uptime))
		}
		opening += "."
		if facts != "" {
			opening += " " + facts + "."
		}
		return []common.Span{{Text: opening}}
	case model.StateStarting, model.StateStopping, model.StateCreating:
		opening := resource.State.Label() + "."
		if facts != "" {
			opening += " " + facts + "."
		}
		return []common.Span{{Text: opening}}
	case model.StatePaused:
		opening := i18n.T("Paused.")
		if facts != "" {
			opening += " " + facts + "."
		}
		return []common.Span{{Text: opening}}
	case model.StateAbsent:
		return []common.Span{{Text: i18n.T("Ready to install. Start the machine to open its installer.")}}
	case model.StateError:
		return []common.Span{{Text: i18n.T("The machine could not be read. Check Activity for what happened.")}}
	default:
		opening := i18n.T("Stopped")
		if at, ok := transitionAt(events, resource.ID, i18n.Tf("Stopped %s", resource.Name)); ok {
			opening += i18n.Tf(" since %s", format.Ago(at, now))
		}
		opening += "."
		if facts != "" {
			opening += " " + facts + "."
		}
		if count := len(acts.Snapshots(machine)); count > 0 {
			if count == 1 {
				opening += " " + i18n.T("1 snapshot.")
			} else {
				opening += " " + i18n.Tf("%d snapshots.", count)
			}
		}
		return []common.Span{{Text: opening}}
	}
}

func jobProof(job model.Job) []common.Span {
	return []common.Span{{Text: jobSummary(job)}}
}

func jobSummary(job model.Job) string {
	phase := strings.TrimSpace(store.PhaseWords(job.Phase))
	if phase == "" {
		phase = i18n.T("Preparing")
	}
	if progress := jobProgressSummary(job); progress != "" {
		return phase + ", " + progress
	}
	if detail := strings.TrimSpace(job.Detail); detail != "" {
		return phase + ". " + detail
	}
	return phase
}

func jobProgressSummary(job model.Job) string {
	summary := ""
	if job.Total > 0 {
		summary = format.Progress(job.Done, job.Total)
	}
	if job.Rate > 0 {
		if summary != "" {
			summary += i18n.T(" at ")
		}
		summary += format.Rate(job.Rate)
		if job.Total > job.Done {
			left := time.Duration(float64(job.Total-job.Done) / job.Rate * float64(time.Second))
			summary += ", " + format.Left(left)
		}
	}
	return summary
}

func machineUptime(machine *store.Machine, id model.ID, events []model.Event, now time.Time) time.Duration {
	if machine == nil {
		return 0
	}
	if machine.Stats != nil && machine.Stats.UptimeS != nil && *machine.Stats.UptimeS > 0 {
		return time.Duration(*machine.Stats.UptimeS) * time.Second
	}
	if at, ok := transitionAt(events, id, i18n.Tf("Started %s", machine.Name)); ok {
		return max(time.Duration(0), now.Sub(at))
	}
	return 0
}

func transitionAt(events []model.Event, id model.ID, text string) (time.Time, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Target == id && events[i].Text == text {
			return events[i].At, true
		}
	}
	return time.Time{}, false
}

func hardwarePhrase(machine *store.Machine) string {
	if machine == nil {
		return ""
	}
	cores := strings.TrimSpace(machine.Cores)
	ram := displaySize(machine.RAM)
	parts := make([]string, 0, 2)
	if cores != "" && cores != "auto" {
		parts = append(parts, coreCount(cores))
	}
	if ram != "" && ram != "auto" {
		parts = append(parts, ram)
	}
	return strings.Join(parts, ", ")
}

func displaySize(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "auto") {
		return value
	}
	upper := strings.ToUpper(value)
	for _, suffix := range []string{"GIB", "GB", "G", "MIB", "MB", "M", "TIB", "TB", "T"} {
		if !strings.HasSuffix(upper, suffix) {
			continue
		}
		number := strings.TrimSpace(value[:len(value)-len(suffix)])
		unit := suffix
		switch suffix {
		case "GIB", "GB", "G":
			unit = "GB"
		case "MIB", "MB", "M":
			unit = "MB"
		case "TIB", "TB", "T":
			unit = "TB"
		}
		return number + " " + unit
	}
	if _, err := strconv.Atoi(value); err == nil {
		return value + " MB"
	}
	return value
}

func coreCount(cores string) string {
	if cores == "1" {
		return i18n.T("1 core")
	}
	return i18n.Tf("%s cores", cores)
}

func (v *View) layoutOverview(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	th := e.Th
	if machine == nil {
		return kit.Text(th, th.T.Body, th.R.Fg2, i18n.T("Machine details are still arriving."))(gtx)
	}
	recent := common.Recent(e, resource.ID)
	width := gtx.Constraints.Max.X
	screen := func(gtx layout.Context) layout.Dimensions {
		most, more := gtx.Dp(420), 0
		if drives(resource, machine) {
			more = gtx.Dp(batonHigh)
		}
		if e.Snap.Screens[resource.ID.Key()] == nil || resource.State.Tone() == model.ToneIdle {
			most = gtx.Dp(220)
		}
		gtx.Constraints = layout.Exact(image.Pt(width, min(width*9/16, most)+more))
		return appkit.Plate{Light: &v.light}.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return v.layoutScreen(gtx, e, resource, machine) })
	}
	rest := func(gtx layout.Context) layout.Dimensions { return v.layoutParts(gtx, e, resource, machine, recent) }
	return common.Stack(gtx, th.Sp.S5, screen, rest)
}

func (v *View) layoutParts(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine, recent layout.Widget) layout.Dimensions {
	th := e.Th
	if drives(resource, machine) {
		if did := steps(e, machine.Control); did != nil {
			recent = did
		}
	}
	about := common.Section(th, i18n.T("About"), common.Facts(th, aboutFacts(e, resource, machine)))
	snapshots := common.Section(th, i18n.T("Snapshots"), func(gtx layout.Context) layout.Dimensions {
		return v.layoutNewest(gtx, e, resource, machine)
	})
	if resource.State != model.StateRunning && resource.State != model.StatePaused {
		return common.Columns(gtx, th, columnMin,
			func(gtx layout.Context) layout.Dimensions { return common.Stack(gtx, th.Sp.S5, about) },
			func(gtx layout.Context) layout.Dimensions { return common.Stack(gtx, th.Sp.S5, snapshots, recent) },
		)
	}
	v.net.update(machine, e.Snap.At)
	return common.Columns(gtx, th, columnMin,
		func(gtx layout.Context) layout.Dimensions {
			return common.Stack(gtx, th.Sp.S5,
				common.LoadCard(th, func(gtx layout.Context) layout.Dimensions { return v.layoutTaken(gtx, e, resource, machine) }),
				v.connect(gtx, e, resource, machine),
			)
		},
		func(gtx layout.Context) layout.Dimensions {
			return common.Stack(gtx, th.Sp.S5, snapshots, about, recent)
		},
	)
}

// wayIn is an address of the machine and what it is for.
type wayIn struct{ title, value string }

func waysInto(machine *store.Machine) []wayIn {
	var ways []wayIn
	if machine.SSH != "" {
		ways = append(ways, wayIn{i18n.T("From a terminal"), acts.SSHCommand(machine)})
	}
	for _, forward := range machine.Forwards {
		ways = append(ways, wayIn{i18n.Tf("Its port %s", forward.Guest), "localhost:" + forward.Host})
	}
	if ip := guestIP(machine); ip != "" {
		ways = append(ways, wayIn{i18n.T("Its own address"), ip})
	}
	return ways
}

// connect is every way into the running machine, ready to copy.
func (v *View) connect(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Widget {
	ways := waysInto(machine)
	if len(ways) == 0 {
		return nil
	}
	if len(v.copies) < len(ways) {
		v.copies = make([]kit.IconPlaque, len(ways))
	}
	rows := make([]common.Row, len(ways))
	for i, way := range ways {
		button := &v.copies[i]
		if button.Clicked(gtx) {
			e.Nav.Copy(way.value, way.value)
		}
		rows[i] = common.Row{Title: way.value, Detail: way.title, Control: func(gtx layout.Context) layout.Dimensions {
			button.Small, button.Kind, button.Icon, button.Description = true, kit.PlaqueQuiet, icons.ContentCopy, i18n.Tf("Copy %s", way.value)
			return button.Layout(gtx, e.Th)
		}}
	}
	return common.Section(e.Th, i18n.T("Connect"), func(gtx layout.Context) layout.Dimensions { return v.connectRows.Layout(gtx, e.Th, rows...) })
}

// layoutNewest is the snapshot one would go back to, and the button for the
// next one.
func (v *View) layoutNewest(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	th := e.Th
	if v.takeNow.Clicked(gtx) {
		acts.Run(e, resource.ID, "snapshot")
	}
	if v.showAll.Clicked(gtx) {
		e.Nav.SetTab(model.KindMachine, tabSnapshots)
	}
	kept := acts.Snapshots(machine)
	title, detail := i18n.T("None yet"), i18n.T("Take one before a risky change, and go back to it if it goes wrong.")
	if len(kept) > 0 {
		title, detail = kept[0].Name, i18n.Tf("The newest, taken %s", snapshotAge(kept[0], e.Now))
		if len(kept) > 1 {
			detail += i18n.Tf(". %d in all", len(kept))
		}
	}
	act, _ := acts.Find(acts.For(e, resource.ID), "snapshot")
	return v.newestRows.Layout(gtx, th, common.Row{Title: title, Detail: detail, Wide: true, Control: func(gtx layout.Context) layout.Dimensions {
		buttons := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if act.Off() {
				gtx = gtx.Disabled()
			}
			v.takeNow.Small, v.takeNow.Kind, v.takeNow.Icon, v.takeNow.Label = true, kit.PlaqueTonal, icons.Backup, i18n.T("Take one")
			return v.takeNow.Layout(gtx, th)
		})}
		if len(kept) > 0 {
			buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				v.showAll.Small, v.showAll.Kind, v.showAll.Label = true, kit.PlaqueQuiet, i18n.T("Show all")
				return v.showAll.Layout(gtx, th)
			}))
		}
		return layout.Flex{Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx, buttons...)
	}})
}

func aboutFacts(e *env.Env, resource model.Resource, machine *store.Machine) []kit.Fact {
	auto := func(value string) string {
		if value == "" || value == "auto" {
			return i18n.T("Automatic")
		}
		return value
	}
	var facts []kit.Fact
	add := func(label, value string) {
		if value != "" {
			facts = append(facts, kit.Fact{Label: label, Value: value})
		}
	}
	add(i18n.T("System"), guestOS(e, machine))
	if resource.State != model.StateRunning && resource.State != model.StatePaused {
		cores := auto(machine.Cores)
		if cores != i18n.T("Automatic") {
			cores = coreCount(cores)
		}
		add(i18n.T("Processor"), cores)
		add(i18n.T("Memory"), auto(displaySize(machine.RAM)))
		add(i18n.T("Disk"), stoppedDisk(machine))
		// the history goes back only so far, so a disk that exists may have run
		last := lastRunReading(e.Snap.Events, resource, e.Now)
		if resource.State.Tone() != model.ToneBusy && (last != neverStarted || !machine.Installed) {
			add(i18n.T("Last run"), last)
		}
	}
	choices, network := networkChoices(machine.Network)
	add(i18n.T("Screen"), screens[screenOf(machine.Display)].name)
	add(i18n.T("Network"), choices[network].name)
	return facts
}

func stoppedDisk(machine *store.Machine) string {
	size := displaySize(machine.Disk)
	switch {
	case !machine.Installed && size == "":
		return i18n.T("Made on the first start")
	case !machine.Installed:
		return i18n.Tf("%s, made on the first start", size)
	case size == "":
		return format.Bytes(machine.DiskUsed)
	}
	return i18n.Tf("%s of %s", format.Bytes(machine.DiskUsed), size)
}

var neverStarted = i18n.T("Never started")

func lastRunReading(events []model.Event, resource model.Resource, now time.Time) string {
	var latest time.Time
	started := i18n.Tf("Started %s", resource.Name)
	stopped := i18n.Tf("Stopped %s", resource.Name)
	for _, event := range events {
		if event.Target != resource.ID || (event.Text != started && event.Text != stopped) {
			continue
		}
		if latest.IsZero() || event.At.After(latest) {
			latest = event.At
		}
	}
	if latest.IsZero() {
		return neverStarted
	}
	return format.Ago(latest, now)
}

type networkState struct {
	at                time.Time
	rx, tx            uint64
	inbound, outbound float64
	initialized       bool
}

func (n *networkState) reset() { *n = networkState{} }

func (n *networkState) update(machine *store.Machine, at time.Time) {
	if machine == nil || machine.Stats == nil || machine.Stats.NetRXBytes == nil || machine.Stats.NetTXBytes == nil || at.IsZero() {
		return
	}
	rx, tx := *machine.Stats.NetRXBytes, *machine.Stats.NetTXBytes
	if !n.initialized {
		n.at, n.rx, n.tx, n.initialized = at, rx, tx, true
		return
	}
	if !at.After(n.at) || (rx == n.rx && tx == n.tx) {
		return
	}
	if rx < n.rx || tx < n.tx {
		n.at, n.rx, n.tx = at, rx, tx
		n.inbound, n.outbound = 0, 0
		return
	}
	seconds := at.Sub(n.at).Seconds()
	n.inbound = float64(rx-n.rx) / seconds
	n.outbound = float64(tx-n.tx) / seconds
	n.at, n.rx, n.tx = at, rx, tx
}

func guestIP(machine *store.Machine) string {
	if machine != nil && machine.Stats != nil {
		return machine.Stats.GuestIP
	}
	return ""
}

func guestOS(e *env.Env, machine *store.Machine) string {
	if machine == nil {
		return ""
	}
	slug := machine.OS
	if slug == "" && machine.Stats != nil {
		slug = machine.Stats.GuestOS
	}
	for _, system := range e.Snap.Catalog.OS {
		if !strings.EqualFold(system.OS, slug) {
			continue
		}
		for _, release := range system.Releases {
			if strings.Contains(strings.ToLower(machine.Name), strings.ToLower(release)) {
				return strings.TrimSpace(system.Name + " " + release)
			}
		}
		if system.Name != "" {
			return system.Name
		}
		break
	}
	if machine.Stats != nil && machine.Stats.GuestOS != "" {
		return machine.Stats.GuestOS
	}
	return slug
}

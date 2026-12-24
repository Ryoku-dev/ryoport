package fleet

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
)

// cell is one figure of a row: its words, how full its meter is, and what the
// column sorts it by. A figure nobody knows is an empty cell and sorts last.
type cell struct {
	text  string
	meter float64
	sort  float64
	known bool
}

func words(value string) cell { return cell{text: value, meter: -1, known: value != ""} }

func figure(value string, sort float64) cell {
	return cell{text: value, meter: -1, sort: sort, known: true}
}

func share(fraction float64) cell {
	return cell{text: format.Percent(fraction), meter: fraction, sort: fraction, known: true}
}

// column is one figure the table compares rows by. A table without room for
// them all keeps those with the lowest rank.
type column struct {
	title string
	width unit.Dp
	rank  int
	mono  bool
	// share is a part of a whole, which has a small meter where there is room.
	share bool
	of    func(e *env.Env, r model.Resource) cell
}

var (
	cpuColumn = column{title: "CPU", width: 92, rank: 0, share: true, of: func(e *env.Env, r model.Resource) cell {
		return latest(e, r, model.MetricCPU)
	}}
	hostColumn = column{title: i18n.T("Runs on"), width: 118, rank: 2, of: func(e *env.Env, r model.Resource) cell {
		if r.Host != "" {
			return words(r.Host)
		}
		return words(strings.ToLower(here))
	}}
	uptimeColumn = column{title: i18n.T("Up for"), width: 84, rank: 5, of: func(e *env.Env, r model.Resource) cell {
		up := acts.Uptime(e, r)
		if up <= 0 {
			return cell{meter: -1}
		}
		return figure(shortDuration(up), up.Seconds())
	}}
)

// tight is the columns for a table of half a window: shares lose their meters,
// so memory and disk can stand beside the processor.
func tight(columns []column) []column {
	for i, c := range columns {
		if !c.share {
			continue
		}
		columns[i].width = 53
		if utf8.RuneCountInString(c.title) > 4 {
			columns[i].width = 68
		}
		columns[i].of = func(e *env.Env, r model.Resource) cell {
			out := c.of(e, r)
			out.meter = -1
			return out
		}
	}
	return columns
}

func columnsOf(page store.Page) []column {
	switch page {
	case store.PageServers:
		return []column{
			{title: i18n.T("Address"), width: 210, rank: 4, mono: true, of: func(e *env.Env, r model.Resource) cell { return words(r.Detail) }},
			cpuColumn,
			{title: i18n.T("Memory"), width: 92, rank: 1, share: true, of: func(e *env.Env, r model.Resource) cell { return latest(e, r, model.MetricMem) }},
			{title: i18n.T("Disk"), width: 92, rank: 2, share: true, of: serverDisk},
			{title: i18n.T("Load"), width: 64, rank: 3, of: func(e *env.Env, r model.Resource) cell {
				if p := probe(e, r); p != nil {
					return figure(strconv.FormatFloat(p.Load1, 'f', 2, 64), p.Load1)
				}
				return cell{meter: -1}
			}},
			{title: i18n.T("Answers in"), width: 90, rank: 6, of: func(e *env.Env, r model.Resource) cell {
				if ms, ok := latency(e, r); ok {
					return figure(format.Latency(ms), float64(ms))
				}
				return cell{meter: -1}
			}},
			uptimeColumn,
		}
	case store.PageContainers:
		return []column{
			cpuColumn,
			{title: i18n.T("Memory"), width: 92, rank: 1, of: containerMemory},
			{title: i18n.T("Ports"), width: 130, rank: 3, mono: true, of: func(e *env.Env, r model.Resource) cell { return words(ports(e.Snap.Containers[r.ID.Key()])) }},
			{title: i18n.T("Image"), width: 230, rank: 5, mono: true, of: func(e *env.Env, r model.Resource) cell {
				if c := e.Snap.Containers[r.ID.Key()]; c != nil {
					return words(shortImage(c.Image))
				}
				if r.Host != "" {
					return words(shortImage(r.Detail))
				}
				return cell{meter: -1}
			}},
			uptimeColumn,
		}
	}
	if page == store.PageHome {
		return []column{
			cpuColumn,
			{title: i18n.T("Memory"), width: 124, rank: 1, of: anyMemory},
			{title: i18n.T("Disk"), width: 124, rank: 2, of: anyDisk},
			uptimeColumn,
		}
	}
	return []column{
		cpuColumn,
		{title: i18n.T("Memory"), width: 124, rank: 1, of: machineMemory},
		{title: i18n.T("Disk used"), width: 92, rank: 2, of: func(e *env.Env, r model.Resource) cell {
			if m := e.Snap.Machines[r.ID.Key()]; m != nil && m.DiskUsed > 0 {
				return figure(format.Bytes(m.DiskUsed), float64(m.DiskUsed))
			}
			return cell{meter: -1}
		}},
		{title: i18n.T("Disk size"), width: 84, rank: 3, of: func(e *env.Env, r model.Resource) cell {
			size := int64(0)
			if m := e.Snap.Machines[r.ID.Key()]; m != nil {
				size = format.ParseSize(m.Disk)
			} else if p := e.Snap.Passthrough[r.ID.Key()]; p != nil {
				size = int64(p.DiskGB) << 30
			}
			if size > 0 {
				return figure(format.Bytes(size), float64(size))
			}
			return cell{meter: -1}
		}},
		{title: i18n.T("Cores"), width: 60, rank: 6, of: func(e *env.Env, r model.Resource) cell {
			if n := machineCores(e, r); n > 0 {
				return figure(strconv.Itoa(n), float64(n))
			}
			return cell{meter: -1}
		}},
		{title: i18n.T("Address"), width: 130, rank: 4, mono: true, of: func(e *env.Env, r model.Resource) cell { return words(machineAddress(e, r)) }},
		uptimeColumn,
	}
}

func hostedMemory(e *env.Env, r model.Resource) cell {
	h, _ := e.Snap.Hosted(r.ID)
	if used, total := e.Snap.MemoryOf(h); used > 0 {
		return figure(format.Progress(used, total), float64(used))
	}
	return cell{meter: -1}
}

func containerMemory(e *env.Env, r model.Resource) cell {
	if r.Host != "" {
		out := hostedMemory(e, r)
		if out.known {
			out.text = format.Bytes(int64(out.sort)) // the column is narrow
		}
		return out
	}
	c := e.Snap.Containers[r.ID.Key()]
	if c == nil || c.Stats == nil || c.State != "running" {
		return cell{meter: -1}
	}
	return figure(format.Bytes(int64(c.Stats.MemoryUsed)), float64(c.Stats.MemoryUsed))
}

func anyMemory(e *env.Env, r model.Resource) cell {
	switch r.Kind {
	case model.KindMachine, model.KindPassthrough:
		return machineMemory(e, r)
	case model.KindContainer:
		return containerMemory(e, r)
	}
	p := probe(e, r)
	if p == nil || p.MemTotalKb == 0 {
		return cell{meter: -1}
	}
	used, total := (p.MemTotalKb-p.MemAvailKb)<<10, p.MemTotalKb<<10
	return figure(format.Progress(used, total), float64(used))
}

func anyDisk(e *env.Env, r model.Resource) cell {
	switch r.Kind {
	case model.KindMachine, model.KindPassthrough:
		return machineDisk(e, r)
	case model.KindServer:
		return serverDisk(e, r)
	}
	return cell{meter: -1}
}

func latest(e *env.Env, r model.Resource, metric model.Metric) cell {
	up := r.State.Tone() == model.ToneAlive || r.State == model.StateDegraded || r.State == model.StatePaused
	if series := e.Snap.Series(r.ID, metric); up && series != nil {
		if value, _, ok := series.Last(); ok {
			return share(value)
		}
	}
	return cell{meter: -1}
}

func probe(e *env.Env, r model.Resource) *remote.Probe {
	s := e.Snap.Servers[r.ID.Key()]
	if s == nil || s.Probe == nil || !s.Probe.OK || r.State == model.StateOffline {
		return nil
	}
	return s.Probe
}

func serverDisk(e *env.Env, r model.Resource) cell {
	p := probe(e, r)
	if p == nil || p.DiskTotalKb == 0 {
		return cell{meter: -1}
	}
	return share(float64(p.DiskPct) / 100)
}

func latency(e *env.Env, r model.Resource) (int, bool) {
	if s := e.Snap.Servers[r.ID.Key()]; s != nil && s.Reach != nil && s.Reach.Up {
		return s.Reach.RTTMs, s.Reach.RTTMs >= 0
	}
	if c := e.Snap.Consoles[r.ID.Key()]; c != nil && c.Reach != nil && c.Reach.Up && c.Kind != "serial" {
		return c.Reach.RTTMs, c.Reach.RTTMs >= 0
	}
	return 0, false
}

func machineMemory(e *env.Env, r model.Resource) cell {
	if p := e.Snap.Passthrough[r.ID.Key()]; p != nil && r.Kind == model.KindPassthrough {
		return figure(format.Bytes(int64(p.RAMMB)<<20), float64(p.RAMMB)*(1<<20))
	}
	if r.Host != "" {
		return hostedMemory(e, r)
	}
	m := e.Snap.Machines[r.ID.Key()]
	if m == nil {
		return cell{meter: -1}
	}
	total := format.ParseSize(m.RAM)
	if total <= 0 {
		return cell{meter: -1}
	}
	if m.Stats != nil && m.Stats.HostRSSMB != nil && m.Running {
		used := int64(*m.Stats.HostRSSMB) << 20
		return figure(format.Progress(min(used, total), total), float64(used))
	}
	return figure(format.Bytes(total), float64(total))
}

func machineDisk(e *env.Env, r model.Resource) cell {
	if p := e.Snap.Passthrough[r.ID.Key()]; p != nil && r.Kind == model.KindPassthrough {
		return figure(format.Bytes(int64(p.DiskGB)<<30), float64(p.DiskGB)*(1<<30))
	}
	m := e.Snap.Machines[r.ID.Key()]
	if m == nil {
		return cell{meter: -1}
	}
	total := format.ParseSize(m.Disk)
	switch {
	case total > 0 && m.DiskUsed > 0:
		return figure(format.Progress(m.DiskUsed, total), float64(m.DiskUsed))
	case total > 0:
		return figure(format.Bytes(total), 0)
	case m.DiskUsed > 0:
		return figure(format.Bytes(m.DiskUsed), float64(m.DiskUsed))
	}
	return cell{meter: -1}
}

func machineCores(e *env.Env, r model.Resource) int {
	if p := e.Snap.Passthrough[r.ID.Key()]; p != nil && r.Kind == model.KindPassthrough {
		return p.VCPUs
	}
	if m := e.Snap.Machines[r.ID.Key()]; m != nil {
		n, _ := strconv.Atoi(m.Cores)
		return n
	}
	return 0
}

func machineAddress(e *env.Env, r model.Resource) string {
	m := e.Snap.Machines[r.ID.Key()]
	switch {
	case m == nil || !m.Running:
		return ""
	// on QEMU's own network every machine has the same address, and nothing
	// here can reach it
	case m.Stats != nil && m.Stats.GuestIP != "" && !strings.HasPrefix(m.Stats.GuestIP, "10.0.2."):
		return m.Stats.GuestIP
	case m.SSH != "":
		return "localhost:" + m.SSH
	}
	return ""
}

// ports lists what a container publishes on this computer, once each.
func ports(c *store.Container) string {
	if c == nil {
		return ""
	}
	var out []string
	for _, port := range c.Ports {
		if !port.Published() {
			continue
		}
		label := strconv.Itoa(port.HostPort)
		if port.HostPort != port.ContainerPort {
			label += "→" + strconv.Itoa(port.ContainerPort)
		}
		seen := false
		for _, have := range out {
			seen = seen || have == label
		}
		if !seen {
			out = append(out, label)
		}
	}
	return strings.Join(out, " ")
}

// shortImage drops what every image has: the registry and a digest.
func shortImage(image string) string {
	image, _, _ = strings.Cut(image, "@")
	if first, rest, ok := strings.Cut(image, "/"); ok && strings.ContainsAny(first, ".:") {
		image = rest
	}
	return strings.TrimPrefix(image, "library/")
}

func shortDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return i18n.T("now")
	case d < time.Hour:
		return i18n.Tf("%s min", strconv.Itoa(int(d.Minutes())))
	case d < 48*time.Hour:
		return strconv.Itoa(int(d.Hours())) + " h"
	}
	return i18n.Tf("%s days", strconv.Itoa(int(math.Round(d.Hours()/24))))
}

// meterWidth is the small bar beside a share, for comparing rows at a glance.
const meterWidth = 34

func layoutCell(gtx layout.Context, e *env.Env, c cell, mono bool, quiet color.NRGBA) layout.Dimensions {
	style := e.Th.T.Body
	if mono {
		style = e.Th.T.MonoSm
	}
	label := func(gtx layout.Context) layout.Dimensions {
		return kit.Label{Style: style, Color: quiet, MaxLines: 1}.Layout(gtx, e.Th, c.text)
	}
	if c.meter < 0 {
		return label(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(36)
			return kit.Label{Style: style, Color: quiet, MaxLines: 1, Align: text.End}.Layout(gtx, e.Th, c.text)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Dp(meterWidth), max(2, gtx.Dp(3)))
			kit.FillBlade(gtx, e.Th, image.Rectangle{Max: size}, e.Th.R.Vein)
			if used := int(float64(size.X) * min(1, c.meter)); used > 0 {
				fill := quiet
				if c.meter >= .9 {
					fill = e.Th.R.Amber
				}
				kit.FillBlade(gtx, e.Th, image.Rect(0, 0, max(size.Y, used), size.Y), fill)
			}
			return layout.Dimensions{Size: size}
		}),
	)
}

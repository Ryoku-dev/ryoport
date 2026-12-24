package server

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
	"github.com/ryoku-dev/ryoport/ui/pages/container"
)

// Guest is the page of a container or a machine that a server runs: its log,
// or for a machine what its host knows of it, with the facts beside it.
type Guest struct {
	header common.Header
	bar    acts.Bar
	stage  common.Stage
	text   container.LogText
	load   common.Load
	screen common.Screen
	door   common.Door
	reread kit.Plaque
	answer Run
	// read is whose text was asked for, and how it was then: one that starts
	// or stops has more to say.
	read model.ID
	was  model.State
}

func NewGuest() *Guest { return &Guest{answer: *NewRun()} }

func (g *Guest) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	r, ok := e.Snap.Resource(e.Nav.Selected)
	h, found := e.Snap.Hosted(e.Nav.Selected)
	if !ok || !found {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	th := e.Th
	g.text.Find = ""
	command, err := h.Command("logs")
	if err != nil {
		command, _ = h.Command("info")
		g.text.Find = i18n.T("Find in its settings")
	}
	if again := g.reread.Clicked(gtx); again || g.read != r.ID || g.was != r.State && r.State.Tone() != model.ToneBusy {
		g.read, g.was = r.ID, r.State
		e.Ops.ReadOn(h.Alias, command)
	}
	list := slices.DeleteFunc(acts.For(e, r.ID), func(act env.Act) bool { return act.ID == "logs" })
	claim, _ := common.StateWords(e, r)
	proof := i18n.Tf("%s on %s.", claim, h.Alias)
	if since := h.Since(); since != "" {
		proof = i18n.Tf("%s on %s.", since, h.Alias)
	}
	if h.State == "failed" {
		proof = i18n.Tf("On %s. %s.", h.Alias, h.Why())
	}
	header := func(gtx layout.Context) layout.Dimensions {
		return g.header.Layout(gtx, e, common.HeaderContent{
			Tone: r.State.Tone(), Mark: common.Mark(e, r, 32, th.R.Fg), Name: r.Name, Outline: -1,
			Proof: []common.Span{{Text: proof}},
			Acts:  func(gtx layout.Context) layout.Dimensions { return g.bar.Layout(gtx, e, list) },
		})
	}
	text := func(gtx layout.Context) layout.Dimensions { return g.layoutText(gtx, e, h.Alias, command) }
	if g.stage.Fits(gtx) {
		scene := common.Scene{Hero: text}
		if readings := guestReadings(e, h); len(readings) > 0 {
			scene.Hero = func(gtx layout.Context) layout.Dimensions {
				return g.load.Layout(gtx, e, readings, e.Snap.Series(h.ID, model.MetricCPU), e.Snap.Series(h.ID, model.MetricMem))
			}
			// the text is what one came for, and the load a strip over it
			scene.Foot, scene.FootHigh = text, gtx.Metric.PxToDp(gtx.Constraints.Max.Y+e.Under)*60/100
		}
		if shown := e.Snap.Screens[r.ID.Key()]; shown != nil && h.Up() {
			// one with a screen looks as a machine here does; its settings are
			// lines at the side
			scene.Foot, scene.FootHigh = scene.Hero, 0
			scene.Ratio = float32(shown.Image.Rect.Dx()) / float32(max(1, shown.Image.Rect.Dy()))
			scene.Hero = func(gtx layout.Context) layout.Dimensions {
				g.screen.Layout(gtx, e, r, false, true)
				return g.door.Layout(gtx, e, r.Name, acts.MainOf(e, r.ID), false, func(layout.Context) layout.Dimensions { return layout.Dimensions{} })
			}
		}
		facts := guestFacts(h, claim)
		if run, ok := latestRun(e.Snap.Runs, h.Alias, command); ok && r.Kind == model.KindHostedMachine {
			for _, set := range remote.SettingsOf(h.Engine, run.Results[0].Output) {
				facts = append(facts, kit.Fact{Label: common.Word(set[0]), Value: set[1], Mono: set[0] == "Disk" || set[0] == "Network" || set[0] == "Address"})
			}
		}
		scene.Side = []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return common.Stack(gtx, th.Sp.S5,
				common.Section(th, i18n.T("About"), common.Facts(th, facts)),
				func(gtx layout.Context) layout.Dimensions { return g.layoutRead(gtx, e, h.Alias, command) },
				common.Recent(e, r.ID),
			)
		}}
		return g.stage.Layout(gtx, e, header, scene)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(header), layout.Flexed(1, text), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: th.Sp.S4, Right: th.Sp.S4, Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return g.layoutRead(gtx, e, h.Alias, command)
		})
	}))
}

func (g *Guest) layoutText(gtx layout.Context, e *env.Env, alias, command string) layout.Dimensions {
	run, ok := latestRun(e.Snap.Runs, alias, command)
	if ok && run.Results[0].Done {
		result := run.Results[0]
		if result.Error == "" && result.Exit == 0 {
			return g.text.Layout(gtx, e, alias+" "+command, result.Output, run.Started)
		}
		return layout.UniformInset(e.Th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return g.answer.results(gtx, e, run)(gtx)
		})
	}
	return layout.UniformInset(e.Th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return kit.Skeleton{Active: true, Rows: 6}.Layout(gtx, e.Th)
	})
}

// layoutRead says how old the text is and reads it again.
func (g *Guest) layoutRead(gtx layout.Context, e *env.Env, alias, command string) layout.Dimensions {
	says := i18n.T("Reading it now.")
	if run, ok := latestRun(e.Snap.Runs, alias, command); ok && run.Results[0].Done {
		says = i18n.Tf("Read %s.", format.Ago(run.Started, e.Now))
	}
	g.reread.Small, g.reread.Kind, g.reread.Icon, g.reread.Label = true, kit.PlaqueTonal, icons.Refresh, i18n.T("Read again")
	return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg2, says)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return g.reread.Layout(gtx, e.Th) }),
	)
}

// guestReadings are how busy it is, once its engine said so.
func guestReadings(e *env.Env, h store.Hosted) []common.Reading {
	cpu, mem := e.Snap.Series(h.ID, model.MetricCPU), e.Snap.Series(h.ID, model.MetricMem)
	if cpu == nil || !h.Up() {
		return nil
	}
	out := []common.Reading{{What: i18n.T("processor"), Series: cpu, Words: format.Percent}}
	if _, total := e.Snap.MemoryOf(h); mem != nil && total > 0 {
		out = append(out, common.Reading{What: i18n.Tf("of %s memory", format.Bytes(total)), Series: mem, Words: func(share float64) string { return format.Bytes(int64(share * float64(total))) }})
	}
	return out
}

func guestFacts(h store.Hosted, claim string) []kit.Fact {
	facts := []kit.Fact{{Label: i18n.T("State"), Value: claim}, {Label: i18n.T("Server"), Value: h.Alias}}
	add := func(label, value string) { facts = append(facts, kit.Fact{Label: label, Value: value}) }
	switch h.Engine {
	case remote.Docker, remote.Podman:
		facts = append(facts, kit.Fact{Label: i18n.T("Image"), Value: h.About(), Mono: true})
	}
	if since, up := strings.CutPrefix(h.Since(), "Up "); up {
		add(i18n.T("Up for"), since)
	}
	if h.State == "failed" {
		add(i18n.T("Exit code"), strconv.Itoa(h.Exit))
		if !h.Ended.IsZero() {
			add(i18n.T("Ended"), h.Ended.Local().Format("Monday 2 January, 15:04"))
		}
	}
	if p := h.Guest; p != nil {
		add(i18n.T("Node"), p.Node)
		add(i18n.T("Number"), strconv.Itoa(p.VMID))
	}
	return append(facts, kit.Fact{Label: i18n.T("Runs in"), Value: map[string]string{remote.Docker: "Docker", remote.Podman: "Podman", remote.Libvirt: "libvirt", store.Proxmox: "Proxmox"}[h.Engine]})
}

package passthrough

import (
	"fmt"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	backend "github.com/ryoku-dev/ryoport/internal/passthrough"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// View shows one GPU-passthrough machine.
type View struct {
	pane   common.Pane
	header common.Header
	bar    acts.Bar
	stage  common.Stage
	door   common.Door
	load   common.Load
	setup  kit.Plaque
}

func New() *View { return &View{} }

func (v *View) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Snap == nil || e.Nav == nil || e.Ops == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	id := e.Nav.Selected
	resource, ok := e.Snap.Resource(id)
	stored := e.Snap.Passthrough[id.Key()]
	if !ok || resource.Kind != model.KindPassthrough || stored == nil {
		return kit.Empty{Icon: icons.ScreenShare, Title: i18n.T("This machine is gone"), Body: i18n.T("Choose another one from the list.")}.Layout(gtx, e.Th)
	}
	header := func(gtx layout.Context) layout.Dimensions {
		return v.header.Layout(gtx, e, common.HeaderContent{
			Tone:    resource.State.Tone(),
			Mark:    common.Mark(e, resource, 32, e.Th.R.Fg),
			Name:    resource.Name,
			Outline: -1,
			Proof:   passthroughProof(stored.Machine),
			Acts:    func(gtx layout.Context) layout.Dimensions { return v.bar.Layout(gtx, e, acts.For(e, id)) },
		})
	}
	if v.stage.Fits(gtx) {
		return v.stage.Layout(gtx, e, v.pane.Headed(e, header, nil, 0), v.scene(e, resource, stored))
	}
	return v.pane.Layout(gtx, e, header, nil, 0, func(gtx layout.Context) layout.Dimensions {
		return v.body(gtx, e, resource, stored)
	})
}

// scene is what the machine takes while it runs, or else the way to start it.
// Its screen is on its own graphics card, where no picture of it can be taken.
func (v *View) scene(e *env.Env, resource model.Resource, stored *store.Passthrough) common.Scene {
	th := e.Th
	scene := common.Scene{Hero: func(gtx layout.Context) layout.Dimensions {
		if resource.State == model.StateRunning && stored.Stats != nil {
			return v.layoutLoad(gtx, e, resource.ID, stored)
		}
		common.Backdrop(gtx, e, resource, 0)
		return v.door.Layout(gtx, e, resource.Name, acts.MainOf(e, resource.ID), true, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(th.Sp.S5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				state, _ := common.StateWords(e, resource)
				return common.Stack(gtx, th.Sp.S1, kit.Text(th, th.T.Body, th.R.Fg2, state), kit.Text(th, th.T.Name, th.R.Fg, guestOS(stored.OS)))
			})
		})
	}}
	if !e.Snap.GPU.Ready {
		scene.Side = append(scene.Side, func(gtx layout.Context) layout.Dimensions { return v.layoutSetup(gtx, e) })
	}
	scene.Side = append(scene.Side, func(gtx layout.Context) layout.Dimensions {
		return common.Stack(gtx, th.Sp.S5, common.Aside(th, i18n.T("About"), kit.Facts(th, facts(stored))), common.Recent(e, resource.ID))
	})
	return scene
}

func (v *View) body(gtx layout.Context, e *env.Env, resource model.Resource, stored *store.Passthrough) layout.Dimensions {
	th := e.Th
	var load, setup layout.Widget
	if resource.State == model.StateRunning && stored.Stats != nil {
		load = common.LoadCard(th, func(gtx layout.Context) layout.Dimensions { return v.layoutLoad(gtx, e, resource.ID, stored) })
	}
	if !e.Snap.GPU.Ready {
		setup = common.OnCard(th, func(gtx layout.Context) layout.Dimensions { return v.layoutSetup(gtx, e) })
	}
	about := common.Section(th, i18n.T("About"), common.Facts(th, facts(stored)))
	recent := common.Recent(e, resource.ID)
	return common.Stack(gtx, th.Sp.S5, setup, func(gtx layout.Context) layout.Dimensions {
		if load == nil && recent == nil {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(620))
			return about(gtx)
		}
		left, right := load, []layout.Widget{about, recent}
		if load == nil {
			left, right = about, right[1:]
		}
		return common.Columns(gtx, th, 300, left, func(gtx layout.Context) layout.Dimensions { return common.Stack(gtx, th.Sp.S5, right...) })
	})
}

func facts(stored *store.Passthrough) []kit.Fact {
	return []kit.Fact{
		{Label: i18n.T("System"), Value: guestOS(stored.OS)},
		{Label: i18n.T("Processor"), Value: i18n.Tf("%d cores", stored.VCPUs), Mono: true},
		{Label: i18n.T("Memory"), Value: format.Bytes(int64(stored.RAMMB) << 20), Mono: true},
		{Label: i18n.T("Disk"), Value: i18n.Tf("%d GB", stored.DiskGB), Mono: true},
		{Label: i18n.T("Opens in"), Value: "Looking Glass"},
	}
}

func (v *View) layoutLoad(gtx layout.Context, e *env.Env, id model.ID, stored *store.Passthrough) layout.Dimensions {
	cpu := e.Snap.Series(id, model.MetricCPU)
	used, total := int64(stored.Stats.MemoryKB)<<10, int64(stored.RAMMB)<<20
	processor := common.Reading{What: "processor", Value: i18n.T("Measuring"), Series: cpu, Words: format.Percent}
	memory := common.Reading{What: i18n.Tf("of %s memory", format.Bytes(total)), Value: format.Bytes(used), Share: float64(used) / float64(max(total, 1))}
	return v.load.Layout(gtx, e, []common.Reading{processor, memory}, cpu)
}

// layoutSetup says what keeps the graphics card from being handed over, with
// the way to put it right.
func (v *View) layoutSetup(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	if v.setup.Clicked(gtx) {
		e.Ops.OpenHubGPU()
	}
	message := strings.TrimSpace(e.Snap.GPU.Blocker)
	if message == "" {
		message = i18n.T("Set it up in Ryoku Settings, then come back.")
	}
	return common.Stack(gtx, th.Sp.S3,
		kit.Text(th, th.T.Title, th.R.Fg, i18n.T("The graphics card isn't ready to hand over")),
		common.Note(th, th.T.Body, message),
		func(gtx layout.Context) layout.Dimensions {
			return common.Acts(gtx, th.Sp.S2, func(gtx layout.Context) layout.Dimensions {
				v.setup.Kind, v.setup.Icon, v.setup.Label = kit.PlaqueTonal, icons.Tune, i18n.T("Graphics card settings")
				return v.setup.Layout(gtx, th)
			})
		},
	)
}

func passthroughProof(machine backend.Machine) []common.Span {
	return []common.Span{
		{Text: i18n.T("A passthrough machine, opens in Looking Glass. ")},
		{Text: fmt.Sprintf("%d", machine.VCPUs), Mono: true},
		{Text: i18n.T(" cores, ")},
		{Text: fmt.Sprintf("%d", machine.RAMMB/1024), Mono: true},
		{Text: i18n.T(" GB.")},
	}
}

func guestOS(os string) string {
	switch strings.ToLower(os) {
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	default:
		return os
	}
}

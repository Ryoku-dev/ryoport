package passthrough

import (
	"fmt"
	"strings"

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
		return kit.Empty{Icon: icons.ScreenShare, Title: "This machine is gone", Body: "Choose another one from the list."}.Layout(gtx, e.Th)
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
	return v.pane.Layout(gtx, e, header, nil, 0, func(gtx layout.Context) layout.Dimensions {
		return v.body(gtx, e, resource, stored)
	})
}

func (v *View) body(gtx layout.Context, e *env.Env, resource model.Resource, stored *store.Passthrough) layout.Dimensions {
	th := e.Th
	var load, setup layout.Widget
	if resource.State == model.StateRunning && stored.Stats != nil {
		load = func(gtx layout.Context) layout.Dimensions { return layoutLoad(gtx, e, resource.ID, stored) }
	}
	if !e.Snap.GPU.Ready {
		setup = common.OnCard(th, func(gtx layout.Context) layout.Dimensions { return v.layoutSetup(gtx, e) })
	}
	about := common.Section(th, "About", common.Facts(th, []kit.Fact{
		{Label: "System", Value: guestOS(stored.OS)},
		{Label: "Processor", Value: fmt.Sprintf("%d cores", stored.VCPUs), Mono: true},
		{Label: "Memory", Value: format.Bytes(int64(stored.RAMMB) << 20), Mono: true},
		{Label: "Disk", Value: fmt.Sprintf("%d GB", stored.DiskGB), Mono: true},
		{Label: "Opens in", Value: "Looking Glass"},
	}))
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

func layoutLoad(gtx layout.Context, e *env.Env, id model.ID, stored *store.Passthrough) layout.Dimensions {
	th := e.Th
	var cpu []float64
	reading := ""
	if series := e.Snap.Series(id, model.MetricCPU); series != nil && series.Len() > 0 {
		cpu = series.Values()
		reading = format.Percent(cpu[len(cpu)-1])
	}
	used, total := int64(stored.Stats.MemoryKB)<<10, int64(stored.RAMMB)<<20
	share := 0.0
	if total > 0 {
		share = min(1, float64(used)/float64(total))
	}
	return common.Stack(gtx, th.Sp.S4,
		common.Figure(th, "Processor", kit.Text(th, th.T.Mono, th.R.Fg, reading), func(gtx layout.Context) layout.Dimensions {
			return kit.EngravedChart{Values: cpu, Min: 0, Max: 1, Height: 112, Ticks: []string{"10 min ago", "5 min", "now"}, Empty: "Measuring"}.Layout(gtx, th)
		}),
		common.OnCard(th, common.Meter(th, "Memory", format.Bytes(used)+" of "+format.Bytes(total), share)),
	)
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
		message = "Set it up in Ryoku Settings, then come back."
	}
	return common.Stack(gtx, th.Sp.S3,
		kit.Text(th, th.T.Title, th.R.Fg, "The graphics card isn't ready to hand over"),
		common.Note(th, th.T.Body, message),
		func(gtx layout.Context) layout.Dimensions {
			return common.Acts(gtx, th.Sp.S2, func(gtx layout.Context) layout.Dimensions {
				v.setup.Kind, v.setup.Icon, v.setup.Label = kit.PlaqueTonal, icons.Tune, "Graphics card settings"
				return v.setup.Layout(gtx, th)
			})
		},
	)
}

func passthroughProof(machine backend.Machine) []common.Span {
	return []common.Span{
		{Text: "A passthrough machine, opens in Looking Glass. "},
		{Text: fmt.Sprintf("%d", machine.VCPUs), Mono: true},
		{Text: " cores, "},
		{Text: fmt.Sprintf("%d", machine.RAMMB/1024), Mono: true},
		{Text: " GB."},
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

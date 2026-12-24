package machine

import (
	"slices"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

const (
	tabSnapshots = "Snapshots"
	columnMin    = unit.Dp(300)
)

var machineTabs = [...]string{"Overview", "Hardware", tabSnapshots, "Sharing"}

type View struct {
	header common.Header
	pane   common.Pane

	bar        acts.Bar
	restart    kit.Plaque
	hardware   hardwareState
	snapshots  snapshotState
	sharing    sharingState
	net        networkState
	install    kit.Plaque
	machineKey string
	front      front
	light      appkit.Light

	// The overview's own controls.
	copies           []kit.IconPlaque
	takeNow, showAll kit.Plaque
	connectRows      common.Group
	newestRows       common.Group
}

func New() *View { return &View{} }

func (v *View) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if index, ok := v.pane.Tab(gtx); ok && index >= 0 && index < len(machineTabs) {
		e.Nav.SetTab(model.KindMachine, machineTabs[index])
	}

	id := e.Nav.Selected
	resource, ok := e.Snap.Resource(id)
	if !ok || resource.Kind != model.KindMachine {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	machine := e.Snap.Machines[id.Key()]
	job, making := e.Snap.JobFor(id)
	if v.machineKey != id.Key() {
		v.machineKey = id.Key()
		v.hardware.reset()
		v.sharing.reset()
		v.net.reset()
	}
	outline := -1.0
	tone := resource.State.Tone()
	proof := proofFor(machine, resource, e.Snap.Events, e.Now)
	if making {
		tone = model.ToneBusy
		outline = max(0, min(1, job.Progress))
		proof = jobProof(job)
	}

	selected := tabIndex(e.Nav.Tab(model.KindMachine))
	staged := !making && machine != nil && selected == 0 && e.Snap.Host.Engine.Ready && v.front.stage.Fits(gtx)
	var below layout.Widget
	if !staged {
		below = v.restartNote(gtx, e, resource, machine)
	}
	header := func(gtx layout.Context) layout.Dimensions {
		return v.header.Layout(gtx, e, common.HeaderContent{
			Tone:    tone,
			Mark:    common.Mark(e, resource, 32, e.Th.R.Fg),
			Name:    resource.Name,
			Outline: outline,
			Proof:   proof,
			Acts: func(gtx layout.Context) layout.Dimensions {
				list := acts.Late(acts.For(e, id), "restart")
				if selected == 0 && drives(resource, machine) {
					// the strip under the screen has these
					list = slices.DeleteFunc(list, func(act env.Act) bool { return act.ID == "take" || act.ID == "give" || act.ID == "open" })
				}
				return v.bar.Layout(gtx, e, list)
			},
			Below: below,
		})
	}

	if making {
		return v.pane.Layout(gtx, e, header, nil, 0, func(gtx layout.Context) layout.Dimensions {
			return v.layoutBecoming(gtx, e, machine, job)
		})
	}

	if staged {
		return v.front.stage.Layout(gtx, e, v.pane.Headed(e, header, machineTabs[:], selected), v.scene(gtx, e, resource, machine))
	}
	body := v.tabBody(e, resource, machine, selected)
	if !e.Snap.Host.Engine.Ready {
		body = v.engineMissing(e)
	}
	return v.pane.Layout(gtx, e, header, machineTabs[:], selected, body)
}

func (v *View) tabBody(e *env.Env, resource model.Resource, machine *store.Machine, selected int) layout.Widget {
	switch selected {
	case 1:
		return func(gtx layout.Context) layout.Dimensions {
			return v.layoutHardware(gtx, e, resource, machine)
		}
	case 2:
		return func(gtx layout.Context) layout.Dimensions {
			return v.layoutSnapshots(gtx, e, resource, machine)
		}
	case 3:
		return func(gtx layout.Context) layout.Dimensions {
			return v.layoutSharing(gtx, e, resource, machine)
		}
	default:
		return func(gtx layout.Context) layout.Dimensions {
			return v.layoutOverview(gtx, e, resource, machine)
		}
	}
}

// restartNote says that what was changed waits for a restart, with the button
// for it.
func (v *View) restartNote(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Widget {
	if machine == nil || !machine.RestartToApply || resource.State != model.StateRunning {
		return nil
	}
	if v.restart.Clicked(gtx) {
		e.Ops.Restart(resource.Name)
	}
	th := e.Th
	return func(gtx layout.Context) layout.Dimensions {
		return appkit.ToneCard(gtx, th, 0, model.ToneBusy, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S2, Left: th.Sp.S4, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
					layout.Rigid(appkit.Icon(th, icons.RestartAlt, 20, th.R.Fg2)),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: th.T.Body, Color: th.R.Fg}.Layout(gtx, th, i18n.T("Your changes are saved. They take effect when it restarts."))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						v.restart.Small, v.restart.Kind, v.restart.Label = true, kit.PlaqueTonal, i18n.T("Restart now")
						return v.restart.Layout(gtx, th)
					}),
				)
			})
		})
	}
}

func (v *View) engineMissing(e *env.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if v.install.Clicked(gtx) {
			e.Ops.InstallEngine()
		}
		v.install.Kind, v.install.Icon, v.install.Label = kit.PlaqueGold, icons.Settings, i18n.T("Install the engine")
		empty := func(gtx layout.Context) layout.Dimensions {
			return kit.Empty{Icon: icons.Settings, Title: i18n.T("The machine engine is not ready"), Body: i18n.T("Install Quickemu and its display tools before starting or changing local machines."), Actions: []*kit.Plaque{&v.install}}.Layout(gtx, e.Th)
		}
		return empty(gtx)
	}
}

func tabIndex(tab string) int {
	for i, candidate := range machineTabs {
		if tab == candidate {
			return i
		}
	}
	return 0
}

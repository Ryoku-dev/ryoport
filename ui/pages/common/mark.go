package common

import (
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

func Mark(e *env.Env, r model.Resource, size unit.Dp, ink color.NRGBA) layout.Widget {
	path := ""
	if e != nil && e.Snap != nil {
		switch r.Kind {
		case model.KindMachine:
			if machine := e.Snap.Machines[r.ID.Key()]; machine != nil {
				path = machine.Logo
			}
			if path == "" {
				path = e.Snap.Catalog.Logos[r.Icon]
			}
		case model.KindPassthrough:
			path = e.Snap.Catalog.Logos[r.Icon]
		case model.KindServer:
			if server := e.Snap.Servers[r.ID.Key()]; server != nil && server.Probe != nil {
				path = e.Snap.Catalog.Logos[build.DistroSlug(server.Probe.Distro)]
			}
		}
	}
	if path != "" && e != nil && e.Logos != nil {
		return e.Logos.Widget(path, size, r.Name, ink)
	}
	return appkit.Icon(e.Th, KindIcon(r.Kind), size, ink)
}

func KindIcon(k model.Kind) *widget.Icon {
	switch k {
	case model.KindMachine, model.KindHostedMachine:
		return icons.DesktopWindows
	case model.KindPassthrough:
		return icons.ScreenShare
	case model.KindConsole:
		return icons.SettingsEthernet
	case model.KindServer:
		return icons.Dns
	case model.KindContainer, model.KindHostedContainer:
		return icons.DeployedCode
	default:
		return nil
	}
}

// Traits are what sets a machine apart, in quiet ink: amber is for what needs
// the reader, and being disposable is only a fact.
func Traits(r model.Resource) []kit.Mark {
	marks := kit.ResourceMarks(r.Disposable, false, r.Sealed)
	for i := range marks {
		marks[i].Attention = false
	}
	return marks
}

// StateMark is the state of r before its words: a flake in its colour, or who
// drives it.
func StateMark(e *env.Env, r model.Resource) layout.Widget {
	if r.Kind == model.KindMachine && r.State == model.StateRunning && e.Snap.Machines[r.ID.Key()] != nil {
		switch state := e.Snap.Machines[r.ID.Key()].Control; {
		case state.Holder == control.Person:
			return appkit.Icon(e.Th, icons.Person, 16, e.Th.R.Stone(appkit.Tone(DriverTone(state))))
		case state.Holder == control.Agent:
			return appkit.Icon(e.Th, icons.SmartToy, 16, e.Th.R.Stone(appkit.Tone(DriverTone(state))))
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		return kit.Flake(gtx, e.Th, appkit.Tone(r.State.Tone()), 1, 9)
	}
}

// DriverTone is the colour of who drives a machine: an agent at work, one that
// needs help, or the person.
func DriverTone(state control.State) model.Tone {
	switch {
	case state.Holder == control.Person:
		return model.ToneAlive
	case state.Ask != "":
		return model.ToneAttention
	}
	return model.ToneBusy
}

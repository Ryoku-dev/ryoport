package common

import (
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/build"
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

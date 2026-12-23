package acts

import (
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

// New is every way to make or add something: those of one section, or all of
// them for any other page.
func New(e *env.Env, page store.Page) []env.Act {
	open := func(kind env.DraftKind) func() { return func() { e.Nav.Open(env.Draft{Kind: kind}) } }
	var out []env.Act
	if page != store.PageServers {
		out = append(out,
			env.Act{ID: "catalogue", Label: "New machine from the catalogue", Icon: icons.Computer, Run: func() {
				e.Nav.Go(store.PageCreate)
				e.Ops.LoadCatalog(false)
			}},
			env.Act{ID: "instant", Label: "New machine from a cloud image, ready at once", Icon: icons.Cloud, Run: open(env.DraftInstant)},
			env.Act{ID: "import", Label: "New machine from an ISO file", Icon: icons.Album, Run: open(env.DraftImport)},
		)
		if len(e.Snap.Catalog.Templates) > 0 {
			out = append(out, env.Act{ID: "spawn", Label: "New machine from a template", Icon: icons.ContentCopy, Run: open(env.DraftSpawn)})
		}
		if e.Snap.Host.Passthrough {
			out = append(out, env.Act{ID: "passthrough", Label: "New machine with its own graphics card", Icon: icons.DeveloperBoard, Run: open(env.DraftPassthrough)})
		}
	}
	if page != store.PageMachines {
		out = append(out,
			env.Act{ID: "server", Label: "Add a server over SSH", Icon: icons.Dns, Group: groupPower, Run: open(env.DraftServer)},
			env.Act{ID: "console", Label: "Add a serial, Telnet, RDP or VNC console", Icon: icons.SettingsEthernet, Group: groupPower, Run: open(env.DraftConsole)},
		)
	}
	return out
}

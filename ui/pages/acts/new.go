package acts

import (
	"slices"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

// New is every way to make or add something: those of one section, or all of
// them for any other page.
func New(e *env.Env, page store.Page) []env.Act {
	open := func(kind env.DraftKind) func() { return func() { e.Nav.Open(env.Draft{Kind: kind}) } }
	var out []env.Act
	if e.Snap.Host.Containers.Reachable && (page == store.PageContainers || page == "") {
		out = append(out,
			env.Act{ID: "container", Label: i18n.T("Run a container"), Icon: icons.DeployedCode, Group: groupChange, Run: open(env.DraftContainer)},
			env.Act{ID: "compose", Label: i18n.T("Start a compose file…"), Icon: icons.Hub, Group: groupChange, Run: func() {
				if e.Files == nil {
					return
				}
				e.Files.ChooseFile([]string{".yaml", ".yml"}, func(path string, err error) {
					if err == nil && path != "" {
						e.Ops.ComposeUp(path)
					}
				})
			}},
		)
	}
	if page != store.PageServers && page != store.PageContainers {
		out = append(out,
			env.Act{ID: "catalogue", Label: i18n.T("New machine from the catalogue"), Icon: icons.Computer, Run: func() {
				e.Nav.Go(store.PageCreate)
				e.Ops.LoadCatalog(false)
			}},
			env.Act{ID: "instant", Label: i18n.T("New machine from a cloud image"), Icon: icons.Cloud, Run: open(env.DraftInstant)},
			env.Act{ID: "import", Label: i18n.T("New machine from an ISO file"), Icon: icons.Album, Run: open(env.DraftImport)},
		)
		if len(e.Snap.Catalog.Templates) > 0 {
			out = append(out, env.Act{ID: "spawn", Label: i18n.T("New machine from a template"), Icon: icons.ContentCopy, Run: open(env.DraftSpawn)})
		}
		if e.Snap.Host.Passthrough {
			out = append(out, env.Act{ID: "passthrough", Label: i18n.T("New machine with its own graphics card"), Icon: icons.DeveloperBoard, Run: open(env.DraftPassthrough)})
		}
	}
	if page != store.PageMachines && page != store.PageContainers {
		out = append(out,
			env.Act{ID: "server", Label: i18n.T("Add a server over SSH"), Icon: icons.Dns, Group: groupPower, Run: open(env.DraftServer)},
			env.Act{ID: "console", Label: i18n.T("Add a serial, Telnet, RDP or VNC console"), Icon: icons.SettingsEthernet, Group: groupPower, Run: open(env.DraftConsole)},
		)
	}
	// what the reader is among comes first
	if first, ok := map[store.Page]int{store.PageServers: groupPower, store.PageContainers: groupChange}[e.Nav.Page]; ok {
		for i, act := range out {
			if act.Group == first {
				out[i].Group = groupUse
			} else {
				out[i].Group = act.Group + 1
			}
		}
		slices.SortStableFunc(out, func(a, b env.Act) int { return a.Group - b.Group })
	}
	return out
}

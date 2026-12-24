package env

import (
	"slices"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/widget"

	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

// Destination is one place the rail goes. Ctrl and its number go there too,
// so the rail, the shortcuts and the palette name the same places in the
// same order.
type Destination struct {
	Page     store.Page
	Label    string
	Icon     *widget.Icon
	Shortcut string
	// Detail is what the palette says going there shows.
	Detail string
}

// Destinations are the rail's places in order, Settings last at its foot.
var Destinations = [...]Destination{
	{Page: store.PageHome, Label: i18n.T("Home"), Icon: icons.Home, Shortcut: "Ctrl 1", Detail: i18n.T("See what needs you, what runs and how this computer is doing")},
	{Page: store.PageMachines, Label: i18n.T("Machines"), Icon: icons.Computer, Shortcut: "Ctrl 2", Detail: i18n.T("Virtual machines and GPU passthrough guests")},
	{Page: store.PageServers, Label: i18n.T("Servers"), Icon: icons.Dns, Shortcut: "Ctrl 3", Detail: i18n.T("SSH servers and serial, Telnet, RDP or VNC consoles")},
	{Page: store.PageContainers, Label: i18n.T("Containers"), Icon: icons.DeployedCode, Shortcut: "Ctrl 4", Detail: i18n.T("Docker or Podman containers and compose projects")},
	{Page: store.PageActivity, Label: i18n.T("Activity"), Icon: icons.History, Shortcut: "Ctrl 5", Detail: i18n.T("Jobs, alerts and recent events")},
	{Page: store.PageSettings, Label: i18n.T("Settings"), Icon: icons.Tune, Shortcut: "Ctrl 6", Detail: i18n.T("Ryoport and new machine defaults")},
}

// Offers reports whether the window offers page at all. Containers needs an
// engine here or containers on a server, as a passthrough guest needs a GPU it can hand
// over; Ctrl 4 and the palette skip it while the rail hides it.
func Offers(page store.Page, snapshot *store.Snapshot) bool {
	return page != store.PageContainers || snapshot != nil && (snapshot.Host.Containers.Installed ||
		slices.ContainsFunc(snapshot.Resources, func(r model.Resource) bool { return r.Kind == model.KindHostedContainer }))
}

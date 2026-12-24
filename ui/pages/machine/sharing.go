package machine

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/internal/vm"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type sharingState struct {
	usb                    map[string]*usbSwitch
	remove                 map[string]*kit.IconPlaque
	host, guest            kit.TextField
	add                    kit.Plaque
	err                    string
	open, change, off      kit.Plaque
	ports, folder, devices common.Group
}

// needed are the names of devices this computer is itself used through. lsusb
// tells no more about a device than its name.
var needed = regexp.MustCompile(`(?i)keyboard|mouse|trackpad|touchpad|receiver|hid|ethernet|network|wireless|wi-?fi|wlan|lan\b|bluetooth`)

type usbSwitch struct {
	kit.Toggle
	last bool
}

func (s *sharingState) reset() {
	s.usb, s.remove, s.err = nil, nil, ""
	s.host.SetText("")
	s.guest.SetText("")
}

func (v *View) layoutSharing(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	th := e.Th
	if machine == nil {
		return kit.Text(th, th.T.Body, th.R.Fg2, i18n.T("Sharing details are not available."))(gtx)
	}
	return common.Stack(gtx, th.Sp.S5,
		common.Section(th, i18n.T("Shared folder"), func(gtx layout.Context) layout.Dimensions { return v.layoutFolder(gtx, e, resource, machine) }),
		common.Section(th, i18n.T("Forwarded ports"), func(gtx layout.Context) layout.Dimensions { return v.layoutPorts(gtx, e, resource, machine) }),
		common.Section(th, i18n.T("USB devices"), func(gtx layout.Context) layout.Dimensions { return v.layoutUSB(gtx, e, resource, machine) }),
	)
}

// layoutPorts lists the forwards and has the line for one more. They work at
// once, on a running machine too.
func (v *View) layoutPorts(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	th, s := e.Th, &v.sharing
	if s.remove == nil {
		s.remove = make(map[string]*kit.IconPlaque)
	}
	submit := s.add.Clicked(gtx)
	for _, field := range []*kit.TextField{&s.host, &s.guest} {
		field.Submit, field.Filter, field.Mono = true, "0123456789", true
		for {
			event, ok := field.Update(gtx)
			if !ok {
				break
			}
			_, enter := event.(widget.SubmitEvent)
			submit = submit || enter
		}
	}
	if submit {
		spec, problem := forwardFrom(s.host.Text(), s.guest.Text(), machine.Forwards)
		if s.err = problem; problem == "" {
			e.Ops.AddForward(resource.Name, spec)
			s.host.SetText("")
			s.guest.SetText("")
			s.host.Focus(gtx)
		}
	}
	rows := make([]common.Row, 0, len(machine.Forwards)+1)
	for _, forward := range machine.Forwards {
		spec := forwardSpec(forward)
		remove := s.remove[spec]
		if remove == nil {
			remove = new(kit.IconPlaque)
			s.remove[spec] = remove
		}
		if remove.Clicked(gtx) {
			e.Ops.RemoveForward(resource.Name, spec)
		}
		rows = append(rows, common.Row{Title: "localhost:" + forward.Host, Detail: i18n.Tf("Leads to port %s in %s", forward.Guest, resource.Name), Control: func(gtx layout.Context) layout.Dimensions {
			remove.Small, remove.Kind, remove.Icon, remove.Description = true, kit.PlaqueQuiet, icons.Close, i18n.Tf("Stop forwarding port %s", forward.Host)
			return remove.Layout(gtx, th)
		}})
	}
	rows = append(rows, common.Row{Title: i18n.T("Forward a port"), Detail: i18n.Tf("Opens a port of this computer that leads into %s.", resource.Name), Wide: true, Control: func(gtx layout.Context) layout.Dimensions {
		field := func(f *kit.TextField, label, example string) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(92))
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				f.Label, f.Placeholder = label, example
				return f.Layout(gtx, th)
			})
		}
		return layout.Flex{Alignment: layout.End, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
			field(&s.host, i18n.T("Port here"), "8080"),
			field(&s.guest, i18n.T("Its port"), "80"),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				s.add.Kind, s.add.Icon, s.add.Label = kit.PlaqueTonal, icons.Add, i18n.T("Add")
				return s.add.Layout(gtx, th)
			}),
		)
	}})
	return common.Stack(gtx, th.Sp.S2,
		func(gtx layout.Context) layout.Dimensions { return s.ports.Layout(gtx, th, rows...) },
		func(gtx layout.Context) layout.Dimensions {
			if s.err == "" {
				return layout.Dimensions{}
			}
			return kit.Label{Style: th.T.Caption, Color: th.R.Jasper}.Layout(gtx, th, s.err)
		},
	)
}

// forwardFrom reads the two ports of a new forward. A lone port leads to the
// same one inside.
func forwardFrom(host, guest string, have []vm.PortForward) (spec, problem string) {
	if guest == "" {
		guest = host
	}
	if host == "" {
		host = guest
	}
	from, err1 := strconv.Atoi(host)
	to, err2 := strconv.Atoi(guest)
	switch {
	case err1 != nil || err2 != nil || from < 1 || to < 1 || from > 65535 || to > 65535:
		return "", i18n.T("Use port numbers from 1 to 65535, such as 8080 and 80.")
	case from < 1024:
		return "", i18n.Tf("Ports below 1024 on this computer need an administrator. Use %s, for example.", strconv.Itoa(8000+from))
	case slices.ContainsFunc(have, func(f vm.PortForward) bool { return f.Host == strconv.Itoa(from) }):
		return "", i18n.Tf("Port %s of this computer already leads into this machine.", host)
	}
	return strconv.Itoa(from) + ":" + strconv.Itoa(to), ""
}

func (v *View) layoutFolder(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	th, s, name := e.Th, &v.sharing, resource.Name
	home, _ := os.UserHomeDir()
	shared := machine.Shared != "none"
	title, detail := i18n.T("Your Public folder"), i18n.T("Windows and most Linux guests show it under Network.")
	if shared && machine.Shared != "" {
		title = machine.Shared
	}
	if !shared {
		title, detail = i18n.T("Nothing is shared"), i18n.Tf("%s sees no folder of this computer.", name)
	}
	if s.change.Clicked(gtx) {
		value := machine.Shared
		if value == "" || !shared {
			value = filepath.Join(home, "Public")
			if _, err := os.Stat(value); err != nil {
				value = ""
			}
		}
		e.Nav.AskText(env.Prompt{
			Title: i18n.Tf("Share a folder with %s", name), Body: i18n.T("The system inside can read and change everything in it."), Label: i18n.T("Folder"), Placeholder: i18n.T("Such as ~/Projects"), Value: value, Action: i18n.T("Share folder"),
			Check: checkFolder(home),
			Run:   func(path string) { e.Ops.SetConfig(name, "public_dir", expand(home, path)) },
		})
	}
	if s.off.Clicked(gtx) {
		e.Ops.SetConfig(name, "public_dir", "none")
	}
	if s.open.Clicked(gtx) {
		e.Ops.OpenFolder(name)
	}
	button := func(b *kit.Plaque, label string, icon *widget.Icon) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			b.Small, b.Kind, b.Icon, b.Label = true, kit.PlaqueTonal, icon, label
			return b.Layout(gtx, th)
		}
	}
	rows := []common.Row{
		{Title: title, Detail: detail, Wide: true, Control: func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(button(&s.change, i18n.T("Choose…"), icons.FolderOpen))}
			if shared {
				children = append(children, layout.Rigid(button(&s.off, i18n.T("Share nothing"), icons.Close)))
			}
			return layout.Flex{Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx, children...)
		}},
		{Title: i18n.T("Its own files"), Detail: machine.Dir, Control: func(gtx layout.Context) layout.Dimensions {
			if machine.Dir == "" {
				gtx = gtx.Disabled()
			}
			return button(&s.open, i18n.T("Open"), icons.FolderOpen)(gtx)
		}},
	}
	return s.folder.Layout(gtx, th, rows...)
}

func expand(home, path string) string {
	path = strings.TrimSpace(path)
	if path == "~" || strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[1:])
	}
	return path
}

func checkFolder(home string) func(string) string {
	return func(path string) string {
		path = expand(home, path)
		if !filepath.IsAbs(path) {
			return i18n.T("Write the whole path, such as ~/Projects.")
		}
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			return i18n.T("There is no such folder.")
		}
		return ""
	}
}

func (v *View) layoutUSB(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	th, s := e.Th, &v.sharing
	if len(machine.USB) == 0 {
		return common.OnCard(th, common.Quiet(th, th.T.Body, i18n.T("No USB devices are plugged into this computer that a machine could use.")))(gtx)
	}
	if s.usb == nil {
		s.usb = make(map[string]*usbSwitch)
	}
	rows := make([]common.Row, len(machine.USB))
	for i, device := range machine.USB {
		control := s.usb[device.ID]
		if control == nil || control.last != device.Assigned {
			control = &usbSwitch{last: device.Assigned}
			control.Value = device.Assigned
			s.usb[device.ID] = control
		}
		detail := i18n.T("Used by this computer")
		if device.Assigned {
			detail = i18n.Tf("Handed to %s while it runs", resource.Name)
			if machine.RestartToApply {
				detail = i18n.Tf("Goes to %s when it restarts", resource.Name)
			}
		}
		if device.Barred {
			detail = i18n.Tf("This account may not open it, so a machine can't either. A udev rule for %s changes that.", device.ID)
		}
		rows[i] = common.Row{Title: device.Name, Detail: detail, Control: func(gtx layout.Context) layout.Dimensions {
			before := control.Value
			dims := control.Layout(gtx, th)
			if control.Value == before {
				return dims
			}
			if control.Value && needed.MatchString(device.Name) {
				control.Value = before
				e.Nav.Ask(env.Confirm{
					Title: i18n.Tf("Hand over %s?", device.Name), Body: i18n.Tf("This computer cannot use it while %s runs. If it is your only keyboard, mouse or way online, you are without it until then.", resource.Name), Action: i18n.T("Hand it over"), Safe: true,
					Run: func() { e.Ops.SetUSB(resource.Name, device.ID, true) },
				})
				return dims
			}
			e.Ops.SetUSB(resource.Name, device.ID, control.Value)
			return dims
		}}
	}
	return s.devices.Layout(gtx, th, rows...)
}

func forwardSpec(forward vm.PortForward) string {
	if forward.Host == "" {
		return forward.Guest
	}
	return forward.Host + ":" + forward.Guest
}

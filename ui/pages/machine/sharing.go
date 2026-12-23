package machine

import (
	"strings"

	"gioui.org/layout"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/internal/vm"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type usbControl struct {
	toggle kit.Toggle
	button kit.Plaque
	last   bool
	init   bool
}

type sharingState struct {
	usb                      map[string]*usbControl
	remove                   []kit.Plaque
	forward                  kit.TextField
	add, overviewAdd, folder kit.Plaque
	err                      string
	addOpen                  bool
	devices, ports, folders  common.Group
}

func (s *sharingState) reset() {
	s.usb = nil
	s.remove = nil
	s.forward.SetText("")
	s.err = ""
	s.addOpen = false
}

func (s *sharingState) usbFor(device vm.USBDevice) *usbControl {
	if s.usb == nil {
		s.usb = make(map[string]*usbControl)
	}
	control := s.usb[device.ID]
	if control == nil {
		control = &usbControl{}
		control.button.Small = true
		s.usb[device.ID] = control
	}
	if !control.init || device.Assigned != control.last {
		control.toggle.Value = device.Assigned
		control.last = device.Assigned
		control.init = true
	}
	return control
}

func (s *sharingState) ensureForwards(n int) {
	if len(s.remove) == n {
		return
	}
	s.remove = make([]kit.Plaque, n)
	for i := range n {
		s.remove[i].Small = true
	}
}

func (v *View) layoutSharing(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	if machine == nil {
		return kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg2, "Sharing details are not available.")(gtx)
	}
	editable := resource.State == model.StateStopped
	v.sharing.ensureForwards(len(machine.Forwards))
	if editable && v.sharing.add.Clicked(gtx) {
		spec := strings.TrimSpace(v.sharing.forward.Text())
		if spec == "" || !strings.Contains(spec, ":") {
			v.sharing.err = "Use host:guest, for example 2222:22."
		} else {
			e.Ops.AddForward(resource.Name, spec)
			v.sharing.forward.SetText("")
			v.sharing.err = ""
		}
	}
	if machine.Dir != "" && v.sharing.folder.Clicked(gtx) {
		e.Ops.OpenFolder(resource.Name)
	}
	if editable {
		for i, forward := range machine.Forwards {
			if v.sharing.remove[i].Clicked(gtx) {
				e.Ops.RemoveForward(resource.Name, forwardSpec(forward))
			}
		}
	}

	children := []layout.FlexChild{
		layout.Rigid(common.SectionTitle(e.Th, "USB devices", nil)),
	}
	if !editable {
		children = append(children, layout.Rigid(common.Note(e.Th, e.Th.T.Caption, "Stop the machine to change USB devices or port forwards.")))
	}
	if len(machine.USB) == 0 {
		children = append(children, layout.Rigid(common.Note(e.Th, e.Th.T.Body, "No assignable USB devices are connected.")))
	} else {
		rows := make([]common.Row, len(machine.USB))
		for i, device := range machine.USB {
			rows[i] = v.usbRow(e, resource.Name, device, editable)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.sharing.devices.Layout(gtx, e.Th, rows...) }))
	}
	children = append(children,
		layout.Rigid(layout.Spacer{Height: 34}.Layout),
		layout.Rigid(common.SectionTitle(e.Th, "Port forwards", nil)),
	)
	if len(machine.Forwards) == 0 {
		children = append(children, layout.Rigid(common.Note(e.Th, e.Th.T.Body, "No ports are forwarded into this machine.")))
	} else {
		children = append(children, layout.Rigid(v.forwardRows(e, machine, editable)))
	}
	children = append(children,
		layout.Rigid(layout.Spacer{Height: 13}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.forwardEditor(gtx, e, editable)
		}),
		layout.Rigid(layout.Spacer{Height: 34}.Layout),
		layout.Rigid(common.SectionTitle(e.Th, "Shared folder", nil)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.sharing.folders.Layout(gtx, e.Th, hardwareRow(e, "Machine folder", machine.Dir, func(gtx layout.Context) layout.Dimensions {
				if machine.Dir == "" {
					gtx = gtx.Disabled()
				}
				v.sharing.folder.Kind, v.sharing.folder.Icon, v.sharing.folder.Label = kit.PlaqueTonal, icons.FolderOpen, "Open"
				return v.sharing.folder.Layout(gtx, e.Th)
			}))
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (v *View) layoutOverviewSharing(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	editable := resource.State == model.StateStopped
	v.sharing.ensureForwards(len(machine.Forwards))
	v.sharing.overviewAdd.Small = true
	if editable && v.sharing.overviewAdd.Clicked(gtx) {
		v.sharing.addOpen = !v.sharing.addOpen
	}
	if editable && v.sharing.addOpen && v.sharing.add.Clicked(gtx) {
		spec := strings.TrimSpace(v.sharing.forward.Text())
		if spec == "" || !strings.Contains(spec, ":") {
			v.sharing.err = "Use host:guest, for example 2222:22."
		} else {
			e.Ops.AddForward(resource.Name, spec)
			v.sharing.forward.SetText("")
			v.sharing.err = ""
			v.sharing.addOpen = false
		}
	}
	if editable {
		for i, forward := range machine.Forwards {
			if v.sharing.remove[i].Clicked(gtx) {
				e.Ops.RemoveForward(resource.Name, forwardSpec(forward))
			}
		}
	}
	add := func(gtx layout.Context) layout.Dimensions {
		if !editable {
			gtx = gtx.Disabled()
		}
		v.sharing.overviewAdd.Kind, v.sharing.overviewAdd.Icon, v.sharing.overviewAdd.Label = kit.PlaqueTonal, icons.Add, "Add"
		return v.sharing.overviewAdd.Layout(gtx, e.Th)
	}
	children := []layout.FlexChild{
		layout.Rigid(common.SectionTitle(e.Th, "USB", nil)),
	}
	if len(machine.USB) == 0 {
		message := "No USB devices are available."
		if editable {
			message = "No USB devices are set for the next start. USB devices attach when the machine starts."
		}
		children = append(children, layout.Rigid(common.Note(e.Th, e.Th.T.Caption, message)))
	} else {
		rows := make([]common.Row, len(machine.USB))
		for i, device := range machine.USB {
			rows[i] = v.overviewUSBRow(gtx, e, resource.Name, device, editable)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.sharing.devices.Layout(gtx, e.Th, rows...) }))
	}
	children = append(children,
		layout.Rigid(layout.Spacer{Height: 21}.Layout),
		layout.Rigid(common.SectionTitle(e.Th, "Port forwards", add)),
	)
	if !editable {
		children = append(children, layout.Rigid(common.Note(e.Th, e.Th.T.Caption, "Stop the machine to change these. Changes apply on the next start.")))
	}
	children = append(children, layout.Rigid(v.forwardRows(e, machine, editable)))
	if len(machine.Forwards) == 0 {
		children = append(children, layout.Rigid(common.Note(e.Th, e.Th.T.Caption, "No ports are forwarded.")))
	}
	if v.sharing.addOpen {
		children = append(children,
			layout.Rigid(layout.Spacer{Height: 8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.forwardEditor(gtx, e, editable)
			}),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (v *View) overviewUSBRow(gtx layout.Context, e *env.Env, name string, device vm.USBDevice, editable bool) common.Row {
	control := v.sharing.usbFor(device)
	if editable && control.button.Clicked(gtx) {
		e.Ops.SetUSB(name, device.ID, !device.Assigned)
	}
	kind, icon, label := kit.PlaqueTonal, icons.Add, "Attach"
	if device.Assigned {
		kind, icon, label = kit.PlaqueGold, icons.Check, "Attached"
	}
	detail := "Available on this computer"
	if device.Assigned {
		detail = "Attached to " + name
	}
	return hardwareRow(e, device.Name, detail, func(gtx layout.Context) layout.Dimensions {
		if !editable {
			gtx = gtx.Disabled()
		}
		control.button.Kind, control.button.Icon, control.button.Label = kind, icon, label
		return control.button.Layout(gtx, e.Th)
	})
}

func (v *View) usbRow(e *env.Env, name string, device vm.USBDevice, editable bool) common.Row {
	control := v.sharing.usbFor(device)
	return hardwareRow(e, device.Name, device.ID, func(gtx layout.Context) layout.Dimensions {
		if !editable {
			gtx = gtx.Disabled()
		}
		before := control.toggle.Value
		control.toggle.Label = "Attached"
		dims := control.toggle.Layout(gtx, e.Th)
		if editable && control.toggle.Value != before {
			e.Ops.SetUSB(name, device.ID, control.toggle.Value)
		}
		return dims
	})
}

func (v *View) forwardRows(e *env.Env, machine *store.Machine, editable bool) layout.Widget {
	rows := make([]common.Row, len(machine.Forwards))
	for i, forward := range machine.Forwards {
		rows[i] = hardwareRow(e, forward.Host+" to "+forward.Guest, "TCP port forward", func(gtx layout.Context) layout.Dimensions {
			if !editable {
				gtx = gtx.Disabled()
			}
			remove := &v.sharing.remove[i]
			remove.Kind, remove.Icon, remove.Label = kit.PlaqueTonal, icons.Close, "Remove"
			return remove.Layout(gtx, e.Th)
		})
	}
	return func(gtx layout.Context) layout.Dimensions { return v.sharing.ports.Layout(gtx, e.Th, rows...) }
}

func (v *View) forwardEditor(gtx layout.Context, e *env.Env, editable bool) layout.Dimensions {
	if !editable {
		gtx = gtx.Disabled()
	}
	field := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(420))
		v.sharing.forward.Mono = true
		v.sharing.forward.Label, v.sharing.forward.Placeholder, v.sharing.forward.Help, v.sharing.forward.Error = "Add a port forward", "2222:22", "Host port first, guest port second.", v.sharing.err
		return v.sharing.forward.Layout(gtx, e.Th)
	}
	if e.Th.Spec().Look.Layer || gtx.Constraints.Max.X < gtx.Dp(520) {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(8)}.Layout(gtx,
			layout.Rigid(field),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				v.sharing.add.Kind, v.sharing.add.Icon, v.sharing.add.Label = kit.PlaqueGold, icons.Add, "Add"
				return v.sharing.add.Layout(gtx, e.Th)
			}),
		)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.End, Gap: gtx.Dp(13)}.Layout(gtx,
		layout.Flexed(1, field),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			v.sharing.add.Kind, v.sharing.add.Icon, v.sharing.add.Label = kit.PlaqueGold, icons.Add, "Add"
			return v.sharing.add.Layout(gtx, e.Th)
		}),
	)
}

func forwardSpec(forward vm.PortForward) string {
	if forward.Host == "" {
		return forward.Guest
	}
	return forward.Host + ":" + forward.Guest
}

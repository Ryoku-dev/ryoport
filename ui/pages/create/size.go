package create

import (
	"runtime"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// sizeFields is what a new machine gets: cores, memory and disk, each typed or
// stepped, starting from the defaults in Settings.
type sizeFields struct {
	cores, ram, disk kit.Stepper
	ready            bool
}

func (s *sizeFields) reset() { s.ready = false }

func (s *sizeFields) prepare(e *env.Env) {
	hostRAM := int(e.Snap.HostStats.MemoryTotal >> 30)
	if hostRAM < 1 {
		hostRAM = 256
	}
	limits := func(field *kit.Stepper, low, high, step int, unit string) {
		field.Min, field.Max, field.Step, field.Unit, field.Editable = low, high, step, unit, true
	}
	limits(&s.cores, 1, max(1, e.Snap.HostStats.Cores, runtime.NumCPU()), 1, "")
	limits(&s.ram, 1, hostRAM, 1, "GB")
	limits(&s.disk, 8, 4096, 1, "GB")
	if !s.ready {
		defaults := e.Snap.Settings.Defaults
		s.cores.Value, s.ram.Value, s.disk.Value = max(1, defaults.Cores), max(1, defaults.RAMGB), max(8, defaults.DiskGB)
		s.ready = true
	}
}

func (s *sizeFields) size() build.Size {
	if !s.ready {
		return build.Size{}
	}
	return build.Size{Cores: s.cores.Value, RAMGB: s.ram.Value, DiskGB: s.disk.Value}
}

// room says when the disk could outgrow what is free here. It starts small
// and grows as it is written to, so that is no reason to refuse it.
func (s *sizeFields) room(e *env.Env) layout.Widget {
	free := int64(e.Snap.HostStats.VMDiskFree)
	if e.Snap.HostStats.VMDiskTotal == 0 || int64(s.disk.Value)<<30 <= free {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		return kit.Label{Style: e.Th.T.Caption, Color: e.Th.R.Amber}.Layout(gtx, e.Th, i18n.Tf("Only %s is free on this computer. The disk starts small and grows as the machine fills it.", format.Bytes(free)))
	}
}

func (s *sizeFields) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	s.prepare(e)
	field := func(label string, stepper *kit.Stepper) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
				layout.Rigid(kit.Text(e.Th, e.Th.T.Detail, e.Th.R.Fg2, label)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return stepper.Layout(gtx, e.Th) }),
			)
		}
	}
	return common.Stack(gtx, e.Th.Sp.S2,
		func(gtx layout.Context) layout.Dimensions {
			return common.Acts(gtx, e.Th.Sp.S3, field(i18n.T("CPU cores"), &s.cores), field(i18n.T("Memory"), &s.ram), field(i18n.T("Disk"), &s.disk))
		},
		s.room(e),
	)
}

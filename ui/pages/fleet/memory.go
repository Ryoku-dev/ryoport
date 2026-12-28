package fleet

import (
	"image"
	"image/color"
	"slices"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// memory is this computer: whose its memory is, and how busy and full it is.
type memory struct {
	// brief says how busy it is beside the title, in one line.
	brief     bool
	parts     map[string]*sharePart
	cpu, disk appkit.Count
	hot       string
}

type sharePart struct {
	appkit.Press
	width, lift appkit.Glide
}

// holder is somebody who has some of this computer's memory.
type holder struct {
	name  string
	bytes int64
	id    model.ID
	page  store.Page
}

// holders are the machines that use most, the containers together, and the
// rest of what is in use. Up to most machines have a line of their own.
func holders(e *env.Env, most int) []holder {
	s := e.Snap
	var out []holder
	left := int64(s.HostStats.MemoryUsed)
	for name, m := range s.Machines {
		if m.Stats == nil || m.Stats.HostRSSMB == nil || !m.Running {
			continue
		}
		out = append(out, holder{name: name, bytes: int64(*m.Stats.HostRSSMB) << 20, id: model.NewID(model.KindMachine, name)})
	}
	slices.SortFunc(out, func(a, b holder) int {
		if a.bytes != b.bytes {
			return int(b.bytes>>20) - int(a.bytes>>20)
		}
		return byNameOf(a.name, b.name)
	})
	if len(out) > most {
		others := holder{name: moreMachines(len(out)-most+1, most), page: store.PageMachines}
		for _, h := range out[most-1:] {
			others.bytes += h.bytes
		}
		out = append(out[:most-1], others)
	}
	containers := holder{name: i18n.T("Containers"), page: store.PageContainers}
	for _, c := range s.Containers {
		if c.Stats != nil {
			containers.bytes += int64(c.Stats.MemoryUsed)
		}
	}
	if containers.bytes > 0 {
		out = append(out, containers)
	}
	for _, h := range out {
		left -= h.bytes
	}
	return append(out, holder{name: i18n.T("Everything else"), bytes: max(0, left)})
}

func byNameOf(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func (s *memory) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	th, host := e.Th, e.Snap.HostStats
	gtx.Constraints.Min.Y = 0
	if host.MemoryTotal == 0 {
		return kit.Text(th, th.T.Body, th.R.Fg2, i18n.T("Reading how this computer is."))(gtx)
	}
	if s.parts == nil {
		s.parts = make(map[string]*sharePart)
	}
	most := 3
	if s.brief {
		most = 1
	}
	all := holders(e, most)
	inks := make([]color.NRGBA, len(all))
	for i := range all {
		inks[i] = palette.Mix(th.R.Gold, th.R.Field, float32(i)*.24)
		if i == len(all)-1 {
			inks[i] = palette.Mix(th.R.Fg3, th.R.Field, .25)
		}
	}
	hot := ""
	for _, h := range all {
		if p := s.parts[h.name]; p != nil && p.Hovered() {
			hot = h.name
		}
	}
	free := i18n.Tf("%s of %s memory free", format.Bytes(int64(host.MemoryTotal-host.MemoryUsed)), format.Bytes(int64(host.MemoryTotal)))
	names := func(gtx layout.Context) layout.Dimensions {
		each := make([]layout.Widget, len(all))
		for i, h := range all {
			each[i] = func(gtx layout.Context) layout.Dimensions {
				ink := th.R.Fg2
				if h.name == hot {
					ink = th.R.Fg
				}
				return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(6)}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						size := image.Pt(gtx.Dp(10), gtx.Dp(10))
						kit.FillPart(gtx, th, image.Rectangle{Max: size}, th.Spec().Corner.Key/2, inks[i])
						return layout.Dimensions{Size: size}
					}),
					layout.Rigid(kit.Text(th, th.T.Caption, ink, h.name+" "+format.Bytes(h.bytes))),
				)
			}
		}
		return common.Acts(gtx, th.Sp.S4, each...)
	}
	if s.brief {
		busy := ""
		if host.CPUValid {
			busy = i18n.Tf("%s processor", percent(host.CPUFraction))
			if host.VMDiskTotal > 0 {
				busy += ", "
			}
		}
		return common.Stack(gtx, th.Sp.S2,
			func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(kit.Text(th, th.T.Title, th.R.Fg, i18n.T("This computer"))),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						// the figures give way, not the card's name
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						ink, figures := th.R.Fg2, busy
						if host.VMDiskTotal > 0 {
							if host.VMDiskFree < host.VMDiskTotal/10 {
								ink = th.R.Amber
							}
							figures += i18n.Tf("%s disk free", format.Bytes(int64(host.VMDiskFree)))
						}
						return layout.E.Layout(gtx, common.Fit(th, th.T.Body, ink, figures))
					}),
				)
			},
			func(gtx layout.Context) layout.Dimensions {
				return s.layoutBlades(gtx, e, all, inks, int64(host.MemoryTotal))
			},
			names,
		)
	}
	return common.Stack(gtx, th.Sp.S3,
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(kit.Text(th, th.T.Title, th.R.Fg, i18n.T("This computer"))),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					// the figure gives way, not the card's name
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.E.Layout(gtx, common.Fit(th, th.T.Body, th.R.Fg2, free))
				}),
			)
		},
		func(gtx layout.Context) layout.Dimensions {
			return s.layoutBlades(gtx, e, all, inks, int64(host.MemoryTotal))
		},
		names,
		func(gtx layout.Context) layout.Dimensions {
			figure := func(value, what string, ink color.NRGBA) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Baseline, Gap: gtx.Dp(6)}.Layout(gtx,
						layout.Rigid(kit.Text(th, th.T.Section, ink, value)), layout.Rigid(kit.Text(th, th.T.Body, th.R.Fg2, what)))
				})
			}
			cpu, busy := i18n.T("Reading"), th.R.Fg
			if host.CPUValid {
				cpu = percent(s.cpu.To(gtx, th, host.CPUFraction))
			}
			if host.CPUFraction > .9 {
				busy = th.R.Amber
			}
			parts := []layout.FlexChild{figure(cpu, i18n.T("processor"), busy)}
			if host.VMDiskTotal > 0 {
				full := th.R.Fg
				if host.VMDiskFree < host.VMDiskTotal/10 {
					full = th.R.Amber
				}
				parts = append(parts, figure(format.Bytes(int64(s.disk.To(gtx, th, float64(host.VMDiskFree>>30)))<<30), i18n.T("disk free"), full))
			}
			return layout.Flex{Gap: gtx.Dp(th.Sp.S5)}.Layout(gtx, parts...)
		},
	)
}

// layoutBlades is the memory as one run of blades, each as long as its share.
// They grow to it, and the one under the pointer stands taller.
func (s *memory) layoutBlades(gtx layout.Context, e *env.Env, all []holder, inks []color.NRGBA, total int64) layout.Dimensions {
	th := e.Th
	size, gap := image.Pt(gtx.Constraints.Max.X, gtx.Dp(38)), gtx.Dp(3)
	rise := gtx.Dp(4)
	kit.FillPart(gtx, th, image.Rect(0, rise, size.X, size.Y-rise), th.Spec().Corner.Tile, th.R.Field)
	x := 0
	for i, h := range all {
		part := s.parts[h.name]
		if part == nil {
			part = new(sharePart)
			part.width.To(gtx, th, 0)
			s.parts[h.name] = part
		}
		if part.Clicked(gtx) {
			switch {
			case h.id != "":
				e.Nav.Select(h.id)
			case h.page != "":
				e.Nav.Go(h.page)
			}
		}
		wide := int(part.width.To(gtx, th, float32(h.bytes)/float32(total)*float32(size.X)))
		if wide <= gap {
			continue
		}
		up := int(float32(rise) * part.lift.To(gtx, th, map[bool]float32{true: 1}[part.Hovered()]))
		bounds := image.Rect(x, rise-up, min(size.X, x+wide-gap), size.Y-rise+up)
		kit.FillPart(gtx, th, bounds, th.Spec().Corner.Tile, inks[i])
		// a sliver is too small to press, and its name is on its page too
		if (h.id != "" || h.page != "") && bounds.Dx() >= gtx.Dp(32) {
			offset := op.Offset(bounds.Min).Push(gtx.Ops)
			area := clip.Rect{Max: bounds.Size()}.Push(gtx.Ops)
			button := gtx
			button.Constraints = layout.Exact(bounds.Size())
			part.Layout(button, th, h.name+", "+format.Bytes(h.bytes), th.Spec().Corner.Tile, false, false, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
			area.Pop()
			offset.Pop()
		}
		x += wide
	}
	return layout.Dimensions{Size: size}
}

// moreMachines names what the bar gathers up after its first most-1 parts.
func moreMachines(n, most int) string {
	switch {
	case most == 1 && n == 1:
		return i18n.T("1 machine")
	case most == 1:
		return i18n.Tf("%d machines", n)
	case n == 1:
		return i18n.T("1 more machine")
	}
	return i18n.Tf("%d more machines", n)
}

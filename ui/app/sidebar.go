package app

import (
	"image"
	"slices"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/fleet"
)

const (
	sidebarWide    = unit.Dp(240)
	sidebarNarrow  = unit.Dp(64)
	sidebarRow     = unit.Dp(38)
	sidebarItem    = unit.Dp(32)
	sidebarSide    = unit.Dp(10)
	sidebarGauge   = unit.Dp(34)
	sidebarSection = unit.Dp(34)
)

// sidebar is the way around Ryoport beside its panes: the places with how
// many of each run, the resources the reader keeps at hand, and how this
// computer copes. A medium window keeps only its icons.
type sidebar struct {
	home, find appkit.Press
	places     [len(env.Destinations)]sidebarPlace
	items      map[model.ID]*appkit.Press
}

type sidebarPlace struct {
	appkit.Press
	tip kit.Tooltip
}

// sidebarWidth is the sidebar's width in a window of class.
func sidebarWidth(class env.Class) unit.Dp {
	if class == env.Expanded {
		return sidebarWide
	}
	return sidebarNarrow
}

func (s *sidebar) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	size := gtx.Constraints.Max
	wide := e.Class == env.Expanded
	if s.home.Clicked(gtx) {
		e.Nav.Home()
	}
	if s.find.Clicked(gtx) {
		e.Nav.Palette = true
	}
	last := len(env.Destinations) - 1
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutBrand(gtx, e, wide) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutFind(gtx, e, wide) }),
	}
	for i := range env.Destinations[:last] {
		if env.Offers(env.Destinations[i].Page, e.Snap) {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutPlace(gtx, e, i, wide) }))
		}
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		if wide {
			s.layoutItems(gtx, e)
		}
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}))
	if wide && size.Y > gtx.Dp(600) && e.Snap.HostStats.MemoryTotal > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layoutGauges(gtx, e) }))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutPlace(gtx, e, last, wide) }))
	layout.Inset{Top: e.Th.Sp.S3, Bottom: e.Th.Sp.S3, Left: sidebarSide, Right: sidebarSide}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	return layout.Dimensions{Size: size}
}

// sidebarLine lays the parts of a sidebar line of one height on one axis.
func sidebarLine(gtx layout.Context, height unit.Dp, wide bool, parts ...layout.FlexChild) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(height)))
	if !wide {
		parts = parts[:1]
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if !wide {
			return layout.Flex{}.Layout(gtx, parts...)
		}
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(12)}.Layout(gtx, parts...)
		})
	})
}

func (s *sidebar) layoutBrand(gtx layout.Context, e *env.Env, wide bool) layout.Dimensions {
	th := e.Th
	return s.home.Layout(gtx, th, "Ryoport, go home", th.Spec().Corner.Nav, false, false, func(gtx layout.Context) layout.Dimensions {
		return sidebarLine(gtx, 44, wide,
			layout.Rigid(kit.BrandMark(th, 26)),
			layout.Flexed(1, kit.Text(th, th.T.Section, th.R.Fg, "Ryoport")),
		)
	})
}

// layoutFind opens the palette, which finds anything and runs any act.
func (s *sidebar) layoutFind(gtx layout.Context, e *env.Env, wide bool) layout.Dimensions {
	th := e.Th
	return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		corner := th.Spec().Corner.Search
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(sidebarRow))
		kit.FillPart(gtx, th, image.Rectangle{Max: size}, corner, th.R.Field)
		kit.StrokePart(gtx, th, image.Rectangle{Max: size}, corner, th.R.Paint(th.Spec().Paint.SearchStroke))
		return s.find.Layout(gtx, th, "Find or run anything", corner, false, false, func(gtx layout.Context) layout.Dimensions {
			return sidebarLine(gtx, sidebarRow, wide,
				layout.Rigid(appkit.Icon(th, icons.Search, 18, th.R.Fg2)),
				layout.Flexed(1, kit.Text(th, th.T.Body, th.R.Fg2, "Find or run")),
				layout.Rigid(kit.Text(th, th.T.Caption, th.R.Fg3, "Ctrl K")),
			)
		})
	})
}

func (s *sidebar) layoutPlace(gtx layout.Context, e *env.Env, i int, wide bool) layout.Dimensions {
	th, d, place := e.Th, env.Destinations[i], &s.places[i]
	if place.Clicked(gtx) {
		e.Nav.Go(d.Page)
	}
	here := d.Page == destinationFor(e.Nav.Page)
	ink, icon, quiet := th.R.Fg2, th.R.Fg2, th.R.Fg3
	if here {
		// one line is chosen: the resource below when it is the one open
		_, near := atHand(e.Snap)
		if wide && slices.ContainsFunc(near, func(r model.Resource) bool { return e.Nav.Shows(r.ID) }) {
			here, ink = false, th.R.Fg
		}
	}
	if here {
		ink, quiet = appkit.SelectionInks(th)
		icon = ink
		if th.Spec().Look.Engraved {
			icon = th.R.GoldInk
		}
	}
	count, problems := placeCount(d.Page, e.Snap)
	mark := problems > 0
	if d.Page == store.PageSettings && (e.Snap.Update.Available || e.Snap.Update.RestartPending) {
		count = "Update"
	}
	says := d.Label
	switch {
	case d.Page == store.PageSettings && count != "":
		says += ", an update is ready"
	case count != "":
		says += ", " + count + " up"
	}
	if problems > 0 {
		says += ", " + strconv.Itoa(problems) + " with a problem"
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return place.Layout(gtx, th, d.Label, th.Spec().Corner.Nav, here, false, func(gtx layout.Context) layout.Dimensions {
			parts := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					dims := appkit.Icon(th, d.Icon, 20, icon)(gtx)
					if mark && !wide {
						layoutMark(gtx, e, image.Pt(dims.Size.X-gtx.Dp(3), -gtx.Dp(3)))
					}
					return dims
				}),
				layout.Flexed(1, kit.Text(th, th.T.Row, ink, d.Label)),
			}
			tail := layout.Rigid(kit.Text(th, th.T.Caption, quiet, count))
			if mark {
				tail = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(6)}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.Flake(gtx, th, appkit.Tone(model.ToneAttention), 1, 9)
						}),
						layout.Rigid(kit.Text(th, th.T.Caption, quiet, count)),
					)
				})
			}
			parts = append(parts, tail)
			return sidebarLine(gtx, sidebarRow, wide, parts...)
		})
	}
	return layout.Inset{Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if wide {
			return body(gtx)
		}
		return place.tip.Layout(gtx, th, says, body)
	})
}

func layoutMark(gtx layout.Context, e *env.Env, at image.Point) {
	offset := op.Offset(at).Push(gtx.Ops)
	kit.Flake(gtx, e.Th, appkit.Tone(model.ToneAttention), 1, 7)
	offset.Pop()
}

// placeCount is how many of a section's resources run, and how many of them
// need somebody. A console is a way in, not something that runs.
func placeCount(page store.Page, s *store.Snapshot) (count string, problems int) {
	if !page.Section() {
		return "", 0
	}
	up, all := 0, 0
	for _, r := range s.Resources {
		if !page.Lists(r.Kind) {
			continue
		}
		if fleet.IsProblem(r) {
			problems++
		}
		if r.Kind == model.KindConsole {
			continue
		}
		all++
		if fleet.IsUp(r) {
			up++
		}
	}
	if all == 0 {
		return "", problems
	}
	return strconv.Itoa(up) + " of " + strconv.Itoa(all), problems
}

// atHand are the resources the sidebar keeps in reach: what is pinned, or
// while nothing is, what runs.
func atHand(s *store.Snapshot) (title string, list []model.Resource) {
	var up []model.Resource
	for _, r := range s.Resources {
		switch {
		case r.Pinned:
			list = append(list, r)
		case fleet.IsUp(r) && r.Kind != model.KindConsole:
			up = append(up, r)
		}
	}
	if len(list) > 0 {
		return "Pinned", list
	}
	return "Running now", up
}

func (s *sidebar) layoutItems(gtx layout.Context, e *env.Env) {
	th := e.Th
	title, list := atHand(e.Snap)
	room := (gtx.Constraints.Max.Y - gtx.Dp(sidebarSection)) / gtx.Dp(sidebarItem)
	list = list[:min(len(list), max(0, room))]
	if len(list) == 0 {
		return
	}
	if s.items == nil {
		s.items = make(map[model.ID]*appkit.Press)
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 14, Left: 12, Bottom: 4}.Layout(gtx, kit.Text(th, th.T.Caption, th.R.Fg3, title))
	})}
	for _, r := range list {
		press := s.items[r.ID]
		if press == nil {
			press = new(appkit.Press)
			s.items[r.ID] = press
		}
		if press.Clicked(gtx) {
			e.Nav.Select(r.ID)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			open := e.Nav.Shows(r.ID)
			ink := th.R.Fg2
			if open {
				ink, _ = appkit.SelectionInks(th)
			}
			return press.Layout(gtx, th, r.Name+", "+r.State.Label(), th.Spec().Corner.Nav, open, false, func(gtx layout.Context) layout.Dimensions {
				return sidebarLine(gtx, sidebarItem, true,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return kit.Flake(gtx, th, appkit.Tone(r.State.Tone()), 1, 9)
						})
					}),
					layout.Flexed(1, kit.Text(th, th.T.Body, ink, r.Name)),
				)
			})
		}))
	}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// layoutGauges is how this computer copes with what it runs.
func layoutGauges(gtx layout.Context, e *env.Env) layout.Dimensions {
	th, host := e.Th, e.Snap.HostStats
	gauge := func(name, value string, share float64) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(sidebarGauge))
			gtx.Constraints = layout.Constraints{Min: image.Pt(size.X, 0), Max: size}
			layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, kit.Text(th, th.T.Caption, th.R.Fg3, name)),
				layout.Rigid(kit.Text(th, th.T.Caption, th.R.Fg2, value)),
			)
			ink := th.R.Fg3
			if share > .9 {
				ink = th.R.Amber
			}
			y := gtx.Dp(20)
			track := image.Rect(0, y, size.X, y+max(2, gtx.Dp(4)))
			kit.FillBlade(gtx, th, track, th.R.Field)
			full := clip.Rect(image.Rect(0, y, int(float64(size.X)*min(1, max(0, share))), track.Max.Y)).Push(gtx.Ops)
			kit.FillBlade(gtx, th, track, ink)
			full.Pop()
			return layout.Dimensions{Size: size}
		})
	}
	cpu := "Reading"
	if host.CPUValid {
		cpu = strconv.Itoa(int(host.CPUFraction*100+.5)) + "%"
	}
	gauges := []layout.FlexChild{
		gauge("Processor", cpu, host.CPUFraction),
		gauge("Memory", format.Progress(int64(host.MemoryUsed), int64(host.MemoryTotal)), float64(host.MemoryUsed)/float64(host.MemoryTotal)),
	}
	if host.VMDiskTotal > 0 {
		gauges = append(gauges, gauge("Disk", format.Bytes(int64(host.VMDiskFree))+" free", 1-float64(host.VMDiskFree)/float64(host.VMDiskTotal)))
	}
	return layout.Inset{Left: 12, Right: 12, Top: th.Sp.S3, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, gauges...)
	})
}

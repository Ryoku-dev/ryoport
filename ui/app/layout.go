package app

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/fleet"
)

const (
	// paneGap stands the panes clear of the window's edge and of each other.
	paneGap      = unit.Dp(8)
	listMedium   = unit.Dp(280)
	listExpanded = unit.Dp(320)
)

type workView uint8

const (
	workHome workView = iota
	// workSection is the section's own table, with nothing open.
	workSection
	workServer
	workMachine
	workConsole
	workPassthrough
	workContainer
	workServerDraft
	workRun
	workConsoleDraft
	workPassthroughDraft
	workInstantDraft
	workImportDraft
	workSpawnDraft
	workCatalog
	workActivity
	workSettings
)

type workNavStamp struct {
	page     store.Page
	selected model.ID
	draft    env.Draft
}

func (s *shell) prepareWorkTransition(gtx layout.Context, stamp navStamp) {
	work := workNavStamp{page: stamp.page, selected: stamp.selected, draft: stamp.draft}
	if !s.workStampReady {
		s.workStampReady = true
		s.workStamp = work
		s.workEnter.Set(gtx, 1)
		return
	}
	if s.workStamp == work {
		return
	}
	s.workStamp = work
	s.workEnter = anim.Tween{Duration: s.theme.Motion.Notch, Curve: s.theme.Spec().Motion.CurveMove}
	s.workEnter.Set(gtx, 0)
	s.workEnter.Set(gtx, 1)
}

func windowClass(width unit.Dp) env.Class {
	return env.ClassFor(width)
}

// besideList reports whether the work pane shares the window with its
// section's list: something in the section is open.
func besideList(nav env.Nav, snapshot *store.Snapshot) bool {
	return nav.Page.Section() && chooseWork(nav, snapshot) != workSection
}

func chooseWork(nav env.Nav, snapshot *store.Snapshot) workView {
	switch nav.Page {
	case store.PageActivity:
		return workActivity
	case store.PageSettings:
		return workSettings
	case store.PageCreate:
		return workCatalog
	case store.PageMachines, store.PageServers, store.PageContainers:
	default:
		return workHome
	}
	switch nav.Draft.Kind {
	case env.DraftServer:
		return workServerDraft
	case env.DraftRun:
		return workRun
	case env.DraftConsole:
		return workConsoleDraft
	case env.DraftPassthrough:
		return workPassthroughDraft
	case env.DraftInstant:
		return workInstantDraft
	case env.DraftImport:
		return workImportDraft
	case env.DraftSpawn:
		return workSpawnDraft
	}
	if nav.Page.Lists(model.KindProject) && nav.Selected.Kind() == model.KindProject {
		return workContainer
	}
	if snapshot != nil && nav.Selected != "" {
		if resource, ok := snapshot.Resource(nav.Selected); ok && nav.Page.Lists(resource.Kind) {
			switch resource.Kind {
			case model.KindServer:
				return workServer
			case model.KindMachine:
				return workMachine
			case model.KindConsole:
				return workConsole
			case model.KindPassthrough:
				return workPassthrough
			case model.KindContainer:
				return workContainer
			}
		}
	}
	return workSection
}

func (s *shell) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e.Class == env.Compact {
		return s.layoutCompact(gtx, e)
	}
	return s.layoutWide(gtx, e)
}

func (s *shell) sectionList(page store.Page) *fleet.View {
	switch page {
	case store.PageServers:
		return s.servers
	case store.PageContainers:
		return s.containers
	}
	return s.machines
}

func (s *shell) layoutWide(gtx layout.Context, e *env.Env) layout.Dimensions {
	size := gtx.Constraints.Max
	gap := gtx.Dp(paneGap)
	side := gtx.Dp(sidebarWidth(e.Class))
	layoutAt(gtx, image.Point{}, image.Pt(side, size.Y), func(gtx layout.Context) layout.Dimensions {
		return s.sidebar.Layout(gtx, e)
	})

	x, height := side, size.Y-2*gap
	if besideList(*e.Nav, e.Snap) {
		width := gtx.Dp(listMedium)
		if e.Class == env.Expanded {
			width = gtx.Dp(listExpanded)
		}
		list := s.sectionList(e.Nav.Page)
		layoutAt(gtx, image.Pt(x, gap), image.Pt(width, height), func(gtx layout.Context) layout.Dimensions {
			return s.layoutPane(gtx, e, false, func(gtx layout.Context) layout.Dimensions {
				return list.Beside(gtx, e)
			})
		})
		x += width + gap
	}
	layoutAt(gtx, image.Pt(x, gap), image.Pt(size.X-gap-x, height), func(gtx layout.Context) layout.Dimensions {
		return s.layoutPane(gtx, e, true, s.workPage(e))
	})
	return layout.Dimensions{Size: size}
}

func (s *shell) layoutCompact(gtx layout.Context, e *env.Env) layout.Dimensions {
	width := gtx.Constraints.Max.X
	height := gtx.Constraints.Max.Y
	frame := e.Th.Spec().Size
	bottomHeight := gtx.Dp(unit.Dp(frame.RailBottomHeight))
	gap := gtx.Dp(unit.Dp(frame.PaneGap))
	top := gtx.Dp(unit.Dp(frame.PaneTop))
	paneHeight := max(0, height-bottomHeight-gap-top)

	body := s.workPage(e)
	if besideList(*e.Nav, e.Snap) {
		body = s.compactWorkPage(e)
	}
	layoutAt(gtx, image.Pt(0, top), image.Pt(width, paneHeight), func(gtx layout.Context) layout.Dimensions {
		return s.layoutPane(gtx, e, true, body)
	})
	layoutAt(gtx, image.Pt(0, height-bottomHeight), image.Pt(width, bottomHeight), func(gtx layout.Context) layout.Dimensions {
		return s.rail.LayoutBottom(gtx, e)
	})
	return layout.Dimensions{Size: image.Pt(width, height)}
}

func (s *shell) workPage(e *env.Env) layout.Widget {
	choice := chooseWork(*e.Nav, e.Snap)
	return func(gtx layout.Context) layout.Dimensions {
		switch choice {
		case workActivity:
			return s.activity.Layout(gtx, e)
		case workSettings:
			return s.settings.Layout(gtx, e)
		case workSection:
			return s.sectionList(e.Nav.Page).Layout(gtx, e)
		case workServer:
			return s.server.Layout(gtx, e)
		case workMachine:
			return s.machine.Layout(gtx, e)
		case workConsole:
			return s.console.Layout(gtx, e)
		case workPassthrough:
			return s.passthrough.Layout(gtx, e)
		case workContainer:
			return s.container.Layout(gtx, e)
		case workServerDraft:
			return s.serverDraft.Layout(gtx, e)
		case workRun:
			return s.run.Layout(gtx, e)
		case workConsoleDraft:
			return s.consoleDraft.Layout(gtx, e)
		case workPassthroughDraft:
			return s.passthroughDraft.Layout(gtx, e)
		case workInstantDraft:
			return s.instant.Layout(gtx, e)
		case workImportDraft:
			return s.importISO.Layout(gtx, e)
		case workSpawnDraft:
			return s.spawn.Layout(gtx, e)
		case workCatalog:
			return s.catalog.Layout(gtx, e)
		default:
			return s.home.Layout(gtx, e)
		}
	}
}

func (s *shell) compactWorkPage(e *env.Env) layout.Widget {
	page := s.workPage(e)
	return func(gtx layout.Context) layout.Dimensions {
		if s.compactBack.Clicked(gtx) {
			e.Nav.Back()
			gtx.Execute(op.InvalidateCmd{})
		}
		return (layout.Flex{Axis: layout.Vertical}).Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(8), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					s.compactBack.Small = true
					s.compactBack.Kind, s.compactBack.Icon, s.compactBack.Label = kit.PlaqueQuiet, icons.ArrowBack, "Back"
					return s.compactBack.Layout(gtx, e.Th)
				})
			}),
			layout.Flexed(1, page),
		)
	}
}

func (s *shell) layoutPane(gtx layout.Context, e *env.Env, work bool, body layout.Widget) layout.Dimensions {
	th, size := e.Th, gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	corner, ink := th.Spec().Corner.Pane, th.Planes().Pane
	if corner == 0 {
		corner = th.Spec().Corner.Card
	}
	if th.Spec().Look.Engraved {
		ink = th.R.Stone2
	}
	kit.FillPart(gtx, th, bounds, corner, ink)
	path := clip.UniformRRect(bounds, gtx.Dp(unit.Dp(corner))).Path(gtx.Ops)
	if !th.Spec().Round {
		cut := gtx.Dp(unit.Dp(corner))
		path = kit.Shape(gtx, th, bounds, cut, cut, cut, cut)
	}
	stack := clip.Outline{Path: path}.Op().Push(gtx.Ops)

	strip := 0
	if s.customDecorations() {
		strip = gtx.Dp(unit.Dp(32))
		move := clip.Rect{Max: image.Pt(size.X, strip)}.Push(gtx.Ops)
		s.decorations.MoveArea(gtx.Ops)
		move.Pop()
		if work || e.Class == env.Compact {
			s.decorations.Layout(gtx, e.Th, s.config.Mode)
		}
	}
	bodySize := image.Pt(size.X, max(0, size.Y-strip))
	body = s.transitionWorkPane(gtx, work, body)
	layoutAt(gtx, image.Pt(0, strip), bodySize, body)
	stack.Pop()
	return layout.Dimensions{Size: size}
}

func (s *shell) transitionWorkPane(gtx layout.Context, work bool, body layout.Widget) layout.Widget {
	if !work {
		return body
	}
	progress := s.workEnter.Value(gtx)
	if progress >= 1 {
		return body
	}
	return func(gtx layout.Context) layout.Dimensions {
		record := op.Record(gtx.Ops)
		dims := body(gtx)
		call := record.Stop()
		opacity := paint.PushOpacity(gtx.Ops, progress)
		call.Add(gtx.Ops)
		opacity.Pop()
		return dims
	}
}

func layoutAt(gtx layout.Context, at, size image.Point, widget layout.Widget) layout.Dimensions {
	size.X = max(0, size.X)
	size.Y = max(0, size.Y)
	stack := op.Offset(at).Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	child := gtx
	child.Constraints = layout.Exact(size)
	widget(child)
	area.Pop()
	stack.Pop()
	return layout.Dimensions{Size: size}
}

package app

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/fleet"
)

const (
	// paneGap stands the plates clear of the window's edge and of each other.
	paneGap   = unit.Dp(10)
	listWidth = unit.Dp(272)
	// controlsWidth is the room of the window's own buttons, and titleHeight
	// the strip the window is moved by, where Ryoport draws them.
	controlsWidth = unit.Dp(114)
	titleHeight   = unit.Dp(56)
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
	// workGuest is what a server runs.
	workGuest
	workServerDraft
	workRun
	workContainerDraft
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
	s.workEnter = anim.Tween{Duration: s.theme.Motion.Notch, Curve: s.theme.Spec().Motion.CurveTint}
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
	case env.DraftContainer:
		return workContainerDraft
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
			case model.KindHostedContainer, model.KindHostedMachine:
				return workGuest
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
	size, gap := gtx.Constraints.Max, gtx.Dp(paneGap)
	side := railWidth(gtx, e)
	layoutAt(gtx, image.Point{}, image.Pt(side, size.Y), func(gtx layout.Context) layout.Dimensions {
		return s.rail.Layout(gtx, e)
	})
	area := image.Rect(side, gap, size.X-gap, size.Y-gap)
	if e.Class == env.Expanded && besideList(*e.Nav, e.Snap) {
		list, width := s.sectionList(e.Nav.Page), gtx.Dp(listWidth)
		layoutAt(gtx, area.Min, image.Pt(width, area.Dy()), func(gtx layout.Context) layout.Dimensions {
			return appkit.Plate{Light: &s.listLight}.Layout(gtx, e.Th, func(gtx layout.Context) layout.Dimensions { return list.Beside(gtx, e) })
		})
		area.Min.X += width + gap
	}
	s.layoutWork(gtx, e, area)
	return layout.Dimensions{Size: size}
}

func (s *shell) layoutCompact(gtx layout.Context, e *env.Env) layout.Dimensions {
	size, gap := gtx.Constraints.Max, gtx.Dp(paneGap)
	foot := gtx.Dp(unit.Dp(e.Th.Spec().Size.RailBottomHeight))
	s.layoutWork(gtx, e, image.Rect(0, gap, size.X, size.Y-foot))
	layoutAt(gtx, image.Pt(0, size.Y-foot), image.Pt(size.X, foot), func(gtx layout.Context) layout.Dimensions {
		return s.rail.Layout(gtx, e)
	})
	return layout.Dimensions{Size: size}
}

// layoutWork lays the page out in area. The page's first line stands on the
// window and the rest of it on a plate, whose edge goes round that line at the
// top and round the bar at the foot, and glides when either changes.
func (s *shell) layoutWork(gtx layout.Context, e *env.Env, area image.Rectangle) {
	th, gap := e.Th, gtx.Dp(paneGap)
	bar := s.dock.Place(gtx, e, area)
	e.Sheet, e.Dock, e.Bar, e.At, e.Controls = new(env.Sheet), image.Rectangle{}, image.Rectangle{}, area.Min, 0
	if bar.Dy() > 0 {
		e.Dock = around(bar, gap).Sub(area.Min)
	}
	if s.dock.rest.Dy() > 0 {
		e.Bar = around(s.dock.rest, gap).Sub(area.Min)
	}
	if s.customDecorations() {
		e.Controls = gtx.Dp(controlsWidth)
		strip := clip.Rect(image.Rect(area.Min.X, 0, area.Max.X, area.Min.Y+gtx.Dp(titleHeight))).Push(gtx.Ops)
		s.decorations.MoveArea(gtx.Ops)
		strip.Pop()
	}
	offset := op.Offset(area.Min).Push(gtx.Ops)
	defer offset.Pop()
	page := gtx
	page.Constraints = layout.Exact(area.Size())
	sheet := page
	e.Under = 0
	switch {
	case e.Class != env.Compact:
		// the bar covers nothing: a page ends over it
		e.Under = gtx.Dp(env.BarRoom)
		page.Constraints = layout.Exact(image.Pt(area.Dx(), max(0, area.Dy()-e.Under)))
	case !e.Bar.Empty():
		// what scrolls goes under the bar, and its end clears it
		page.Values = map[string]any{appkit.FootKey: area.Dy() - e.Bar.Min.Y}
	}
	body := s.workPage(e)
	record := op.Record(gtx.Ops)
	s.transition(page, e, body)
	call := record.Stop()
	if e.Sheet.Column != s.dock.column {
		s.dock.column = e.Sheet.Column
		gtx.Execute(op.InvalidateCmd{})
	}
	if !e.Sheet.Own {
		edge := func(i, value int) int { return int(s.edges[i].To(gtx, th, float32(value)) + .5) }
		bites := appkit.Bites{
			NW:   image.Pt(edge(0, e.Sheet.NW.X), edge(1, e.Sheet.NW.Y)),
			NE:   image.Pt(edge(2, e.Sheet.NE.X), edge(3, e.Sheet.NE.Y)),
			Foot: e.Dock,
		}
		appkit.Plate{Bites: bites, Light: &s.workLight}.Layout(sheet, th, nil)
		// the first line is off the plate, so only the foot cuts what is on it
		cut := appkit.Plate{Bites: appkit.Bites{Foot: e.Dock}}.Clip(sheet, th).Push(gtx.Ops)
		call.Add(gtx.Ops)
		cut.Pop()
	} else {
		call.Add(gtx.Ops)
	}
	if e.Controls > 0 {
		s.decorations.Layout(page, th, s.config.Mode)
	}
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
		case workGuest:
			return s.guest.Layout(gtx, e)
		case workServerDraft:
			return s.serverDraft.Layout(gtx, e)
		case workRun:
			return s.run.Layout(gtx, e)
		case workContainerDraft:
			return s.containerDraft.Layout(gtx, e)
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

// transition fades a page in over the plate when the reader goes somewhere
// else. A page with plates of its own brings them in itself.
func (s *shell) transition(gtx layout.Context, e *env.Env, body layout.Widget) {
	progress := s.workEnter.Value(gtx)
	record := op.Record(gtx.Ops)
	body(gtx)
	call := record.Stop()
	if progress < 1 && !e.Sheet.Own {
		defer paint.PushOpacity(gtx.Ops, max(0, progress)).Pop()
	}
	call.Add(gtx.Ops)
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

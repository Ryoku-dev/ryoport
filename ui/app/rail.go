package app

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/pages/create"
)

// destinationFor is where a page belongs on the rail: the catalogue counts
// as the section it makes things for.
func destinationFor(page store.Page) store.Page {
	if page == store.PageCreate {
		return store.PageMachines
	}
	return page
}

type rail struct {
	kit        kit.Rail
	dest       []kit.RailDestination
	pages      []store.Page
	newPopover kit.Popover
	newMenu    kit.Menu
	menuItems  []kit.MenuItem
	focusNew   bool
}

func (r *rail) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	return r.layout(gtx, e, frameClass(e.Class))
}

func (r *rail) LayoutBottom(gtx layout.Context, e *env.Env) layout.Dimensions {
	return r.layout(gtx, e, kit.FrameCompact)
}

// prepare lists the rail's places. The bottom bar already labels its brand
// mark Home, so there Home is the mark alone rather than a second tile.
func (r *rail) prepare(e *env.Env, class kit.FrameClass) {
	r.dest, r.pages = r.dest[:0], r.pages[:0]
	for _, d := range env.Destinations {
		if !env.Offers(d.Page, e.Snap) || class == kit.FrameCompact && d.Page == store.PageHome {
			continue
		}
		notch := d.Page == store.PageSettings && (e.Snap.Update.Available || e.Snap.Update.RestartPending)
		r.dest = append(r.dest, kit.RailDestination{Label: d.Label, Icon: d.Icon, Notch: notch})
		r.pages = append(r.pages, d.Page)
	}
}

func (r *rail) layout(gtx layout.Context, e *env.Env, class kit.FrameClass) layout.Dimensions {
	r.prepare(e, class)
	r.kit.NewOpen = r.newPopover.Open
	selected := -1
	for i, page := range r.pages {
		if page == destinationFor(e.Nav.Page) {
			selected = i
		}
	}
	dims := r.kit.Layout(gtx, e.Th, r.dest, selected, class)
	if r.kit.HomeClicked() {
		e.Nav.Home()
		r.CloseNew()
	}
	if r.kit.NewClicked() {
		r.newPopover.Open = r.kit.NewOpen
		r.focusNew = false
	}
	if index, ok := r.kit.Selected(); ok && index < len(r.pages) {
		e.Nav.Go(r.pages[index])
		r.CloseNew()
	}
	return dims
}

func frameClass(class env.Class) kit.FrameClass {
	switch class {
	case env.Expanded:
		return kit.FrameExpanded
	case env.Medium:
		return kit.FrameMedium
	}
	return kit.FrameCompact
}

// newAnchor is where the rail draws New, in window pixels: the menu opens
// from there. The library rail places it from the same tokens: right under
// the first destination, or in the third column of the bottom bar.
func newAnchor(gtx layout.Context, class env.Class, destinations int) image.Rectangle {
	switch class {
	case env.Compact:
		column := gtx.Constraints.Max.X / (destinations + 2)
		bar := gtx.Dp(tokens.SizeRailBottomHeight)
		size := image.Pt(gtx.Dp(tokens.SizeNewPlaqueWidthCompact), gtx.Dp(tokens.SizeNewPlaqueHeightCompact))
		at := image.Pt(2*column+(column-size.X)/2, gtx.Constraints.Max.Y-bar+(bar-size.Y)/2)
		return image.Rectangle{Min: at, Max: at.Add(size)}
	case env.Medium:
		rail, tile := gtx.Dp(tokens.SizeRailMedium), gtx.Dp(tokens.SizeRailDestinationMedium)
		size := image.Pt(gtx.Dp(tokens.SizeNewPlaqueWidthCompact), gtx.Dp(tokens.SizeNewPlaqueHeightCompact))
		y := gtx.Dp(tokens.SizeRailStartMedium) + tile + gtx.Dp(tokens.SizeRailTileGap) + (tile-size.Y)/2
		at := image.Pt((rail-size.X)/2, y)
		return image.Rectangle{Min: at, Max: at.Add(size)}
	}
	rail, tile := gtx.Dp(tokens.SizeRailExpanded), gtx.Dp(tokens.SizeRailDestinationExpanded)
	size := image.Pt(gtx.Dp(tokens.SizeNewPlaqueWidth), gtx.Dp(tokens.SizeNewPlaqueHeight))
	y := gtx.Dp(tokens.SizeRailStartExpanded) + tile + gtx.Dp(tokens.SizeRailTileGap) + (tile-size.Y)/2
	at := image.Pt((rail-size.X)/2, y)
	return image.Rectangle{Min: at, Max: at.Add(size)}
}

// LayoutNewOverlay lays the New menu over the window. Its anchor is an empty
// box where the rail drew New, so the menu sits beside the plaque the reader
// pressed and a press on New while it is open only closes it.
func (r *rail) LayoutNewOverlay(gtx layout.Context, e *env.Env) {
	items := create.Items(e)
	anchor := newAnchor(gtx, e.Class, len(r.dest))
	offset := op.Offset(anchor.Min).Push(gtx.Ops)
	child := gtx
	child.Constraints.Min = image.Point{}
	child.Constraints.Max = gtx.Constraints.Max.Sub(anchor.Min)
	// the whole window, so the menu flips above New on the bottom bar
	r.newPopover.Viewport = image.Rectangle{Min: anchor.Min.Mul(-1), Max: gtx.Constraints.Max.Sub(anchor.Min)}
	r.newPopover.Layout(child,
		func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: anchor.Size()}
		},
		func(gtx layout.Context) layout.Dimensions {
			if cap(r.menuItems) < len(items) {
				r.menuItems = make([]kit.MenuItem, len(items))
			} else {
				r.menuItems = r.menuItems[:len(items)]
			}
			for i, item := range items {
				r.menuItems[i] = kit.MenuItem{Icon: item.Icon, Label: item.Label}
			}
			dims := r.newMenu.Layout(gtx, e.Th, r.menuItems)
			if r.focusNew && gtx.Source.Enabled() {
				r.newMenu.FocusItem(gtx, 0)
				r.focusNew = false
			}
			if selected, ok := r.newMenu.Clicked(gtx); ok && selected >= 0 && selected < len(items) {
				r.newPopover.Open = false
				items[selected].Do(e)
				gtx.Execute(op.InvalidateCmd{})
			}
			return dims
		},
	)
	offset.Pop()
}

func (r *rail) ToggleNew() {
	r.newPopover.Open = !r.newPopover.Open
	r.focusNew = r.newPopover.Open
}

func (r *rail) CloseNew() bool {
	wasOpen := r.newPopover.Open
	r.newPopover.Open = false
	r.focusNew = false
	return wasOpen
}

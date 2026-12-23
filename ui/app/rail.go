package app

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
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
	kit   kit.Rail
	dest  []kit.RailDestination
	pages []store.Page
}

// LayoutBottom is the bar at the foot of a compact window. The bar labels its
// brand mark Home, so Home is the mark alone rather than a second tile.
func (r *rail) LayoutBottom(gtx layout.Context, e *env.Env) layout.Dimensions {
	r.dest, r.pages = r.dest[:0], r.pages[:0]
	selected := -1
	for _, d := range env.Destinations {
		if !env.Offers(d.Page, e.Snap) || d.Page == store.PageHome {
			continue
		}
		if d.Page == destinationFor(e.Nav.Page) {
			selected = len(r.pages)
		}
		notch := d.Page == store.PageSettings && (e.Snap.Update.Available || e.Snap.Update.RestartPending)
		r.dest = append(r.dest, kit.RailDestination{Label: d.Label, Icon: d.Icon, Notch: notch})
		r.pages = append(r.pages, d.Page)
	}
	// each page has its own button for what it makes, and Ctrl N makes anything
	r.kit.HideNew = true
	dims := r.kit.Layout(gtx, e.Th, r.dest, selected, kit.FrameCompact)
	if r.kit.HomeClicked() {
		e.Nav.Home()
	}
	if index, ok := r.kit.Selected(); ok && index < len(r.pages) {
		e.Nav.Go(r.pages[index])
	}
	return dims
}

package app

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/fleet"
)

// destinationFor is where a page belongs on the rail: the catalogue counts
// as the section it makes things for.
func destinationFor(page store.Page) store.Page {
	if page == store.PageCreate {
		return store.PageMachines
	}
	return page
}

// rail is the way round Ryoport: down the side, or along the foot of a
// compact window. A place where something needs the reader is marked.
type rail struct {
	kit   kit.Rail
	dest  []kit.RailDestination
	pages []store.Page
}

func railWidth(gtx layout.Context, e *env.Env) int {
	return gtx.Dp(unit.Dp(e.Th.Spec().Size.RailExpanded))
}

func (r *rail) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	r.dest, r.pages = r.dest[:0], r.pages[:0]
	compact, selected := e.Class == env.Compact, -1
	for _, d := range env.Destinations {
		// along the foot the mark is labelled Home, so it is not a second tile
		if !env.Offers(d.Page, e.Snap) || compact && d.Page == store.PageHome {
			continue
		}
		if d.Page == destinationFor(e.Nav.Page) {
			selected = len(r.pages)
		}
		notch := needsReader(d.Page, e.Snap)
		r.dest = append(r.dest, kit.RailDestination{Label: d.Label, Icon: d.Icon, Notch: notch})
		r.pages = append(r.pages, d.Page)
	}
	// each page has its own button for what it makes, and Ctrl N makes anything
	r.kit.HideNew = true
	// the rail lies on the window, and in Lithic its chosen place is a plane
	// of the page's own, so gold is left for the page's main button
	th := *e.Th
	if th.Spec().Look.Engraved {
		th.R.Stone1, th.R.Sel, th.R.OnSel = windowPlane(e.Th), th.R.Stone2, th.R.Fg
	}
	r.kit.Brand = appkit.Torii(&th)
	class := kit.FrameExpanded
	if compact {
		class = kit.FrameCompact
	}
	dims := r.kit.Layout(gtx, &th, r.dest, selected, class)
	if r.kit.HomeClicked() {
		e.Nav.Home()
	}
	if index, ok := r.kit.Selected(); ok && index < len(r.pages) {
		e.Nav.Go(r.pages[index])
	}
	return dims
}

// needsReader reports whether something under a place waits for somebody.
func needsReader(page store.Page, s *store.Snapshot) bool {
	if page == store.PageSettings {
		return s.Update.Available || s.Update.RestartPending
	}
	for _, r := range s.Resources {
		if page.Lists(r.Kind) && fleet.IsProblem(r) {
			return true
		}
	}
	return false
}

// around is a rectangle grown on every side.
func around(r image.Rectangle, by int) image.Rectangle { return r.Inset(-by) }

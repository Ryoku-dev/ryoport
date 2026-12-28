package app

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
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

// textWidth is how wide words stand on one line with room to spare, measured
// the way the library's rail measures its labels.
func textWidth(gtx layout.Context, th *theme.Theme, style theme.TextStyle, words string) int {
	measure := gtx
	measure.Ops = new(op.Ops)
	measure.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	return kit.Label{Style: style, Color: th.R.Fg2, MaxLines: 1}.Layout(measure, th, words).Size.X
}

func railWidth(gtx layout.Context, e *env.Env) int {
	th, pad, longest := e.Th, gtx.Dp(e.Th.Sp.S1), 0
	for _, destination := range env.Destinations {
		for _, word := range strings.Fields(destination.Label) {
			longest = max(longest, textWidth(gtx, th, th.T.Caption, word))
		}
	}
	// a tile is the rail less a pad each side, and its label a tile less a pad
	// each side, so a word needs four pads laid over it
	return max(gtx.Dp(unit.Dp(th.Spec().Size.RailExpanded)), longest+4*pad)
}

// fitFootLabels shrinks the caption until the widest label stands whole in its
// foot column, never past 10/12 of its size. Two dp of air stay each side.
func fitFootLabels(gtx layout.Context, th *theme.Theme, dest []kit.RailDestination, width int) *theme.Theme {
	if len(dest) == 0 {
		return th
	}
	room, widest := width/(1+len(dest))-2*gtx.Dp(2), 0
	for _, destination := range dest {
		widest = max(widest, textWidth(gtx, th, th.T.Caption, destination.Label))
	}
	if widest == 0 || widest <= room {
		return th
	}
	small := *th
	small.T.Caption.Size = unit.Sp(float32(th.T.Caption.Size) * max(float32(room)/float32(widest), 10.0/12.0))
	return &small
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
	r.kit.Brand = appkit.Torii(e.Th)
	class, th := kit.FrameExpanded, e.Th
	if compact {
		class = kit.FrameCompact
		th = fitFootLabels(gtx, th, r.dest, gtx.Constraints.Max.X)
	}
	dims := r.kit.Layout(gtx, th, r.dest, selected, class)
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

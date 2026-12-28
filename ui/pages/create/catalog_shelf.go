package create

import (
	"image"
	"image/color"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/ui/env"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// catalogShelf shows the systems by their marks: a few large, and the rest
// small under them.
type catalogShelf struct {
	list    appkit.List
	marks   map[catalogID]*catalogMark
	reveals appkit.Reveals
	// large is how many of the first systems are shown large.
	large                    int
	largeAcross, smallAcross int
	// shown is a system to bring into sight once the lines are known, and 1 more.
	shown int
}

type catalogMark struct {
	appkit.Press
	lift appkit.Glide
}

const (
	largeMark, largeHigh = unit.Dp(164), unit.Dp(132)
	smallMark, smallHigh = unit.Dp(212), unit.Dp(52)
	// fewMatches are shown large, all of them.
	fewMatches = 12
)

func (t *catalogShelf) setGroups(hits []catalogEntry) {
	t.large = 0
	for t.large < len(hits) && hits[t.large].quick {
		t.large++
	}
	if t.large == 0 && len(hits) <= fewMatches {
		t.large = len(hits)
	}
}

// largeLines is how many lines the large ones take.
func (t *catalogShelf) largeLines() int { return (t.large + t.largeAcross - 1) / max(1, t.largeAcross) }

// line is the line of the list that shows system index. Between the large and
// the small ones there is a line with a title.
func (t *catalogShelf) line(index int) int {
	if index < t.large {
		return index / max(1, t.largeAcross)
	}
	lines := t.largeLines()
	if lines > 0 {
		lines++
	}
	return lines + (index-t.large)/max(1, t.smallAcross)
}

// under is the system down lines below index, or above it where down is less
// than 0.
func (t *catalogShelf) under(index, down, count int) int {
	for ; down != 0 && count > 0; down -= sign(down) {
		across, first := t.largeAcross, 0
		if index >= t.large {
			across, first = t.smallAcross, t.large
		}
		across = max(1, across)
		next := index + sign(down)*across
		switch {
		case down > 0 && index < t.large && next >= t.large:
			// from the last large line to the first small one
			if (index-first)/across < (t.large-1)/across {
				next = t.large - 1
			} else {
				next = t.large + (index-first)%across*max(1, t.smallAcross)/across
			}
		case down < 0 && index >= t.large && next < t.large:
			next = t.large - 1
			if t.large > 0 && t.smallAcross > 0 {
				lastLine := (t.large - 1) / max(1, t.largeAcross) * t.largeAcross
				next = min(t.large-1, lastLine+(index-first)%across*t.largeAcross/t.smallAcross)
			}
			if t.large == 0 {
				next = index
			}
		}
		if next < 0 {
			next = index
		}
		index = min(next, count-1)
	}
	return index
}

func sign(n int) int {
	if n < 0 {
		return -1
	}
	return 1
}

func (t *catalogShelf) reveal(index int) { t.shown = index + 1 }

func (t *catalogShelf) scroll() {
	if t.shown == 0 {
		return
	}
	line, pos := t.line(t.shown-1), t.list.Position
	t.shown = 0
	switch {
	case pos.Count == 0:
		t.list.ScrollTo(max(0, line-1))
	case line < pos.First || line == pos.First && pos.Offset > 0:
		t.list.ScrollTo(line)
	case line >= pos.First+pos.Count-1:
		t.list.ScrollTo(max(0, line-pos.Count+2))
	}
}

func (c *Catalog) layoutShelf(gtx layout.Context, e *env.Env) layout.Dimensions {
	t, hits, th := &c.shelf, c.hits, e.Th
	width, gap := gtx.Constraints.Max.X, gtx.Dp(th.Sp.S3)
	t.largeAcross = max(1, (width+gap)/(gtx.Dp(largeMark)+gap))
	t.smallAcross = max(1, (width+gap)/(gtx.Dp(smallMark)+gap))
	t.scroll()
	t.reveals.Begin(gtx, e.Frame)
	large := t.largeLines()
	t.list.Clear = true
	return t.list.Layout(gtx, th, t.line(len(hits)-1)+1, func(gtx layout.Context, line int) layout.Dimensions {
		from, to, across, high := line*t.largeAcross, min(t.large, (line+1)*t.largeAcross), t.largeAcross, gtx.Dp(largeHigh)
		switch {
		case line == large && large > 0:
			return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S3}.Layout(gtx, kit.Text(th, th.T.Title, th.R.Fg, i18n.T("More systems")))
		case line >= large:
			row := line - large
			if large > 0 {
				row--
			}
			from, across, high = t.large+row*t.smallAcross, t.smallAcross, gtx.Dp(smallHigh)
			to = min(len(hits), from+across)
		}
		each := (gtx.Constraints.Max.X - (across-1)*gap) / across
		for i := from; i < to; i++ {
			offset := op.Offset(image.Pt((i-from)*(each+gap), 0)).Push(gtx.Ops)
			cell := gtx
			cell.Constraints = layout.Exact(image.Pt(each, high))
			t.reveals.Part(cell, th, i, func(gtx layout.Context) layout.Dimensions { return c.layoutMark(gtx, e, i) })
			offset.Pop()
		}
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, high+gap)}
	})
}

// layoutMark is one system: its mark, its name, and how it comes.
func (c *Catalog) layoutMark(gtx layout.Context, e *env.Env, index int) layout.Dimensions {
	th, size, entry, chosen := e.Th, gtx.Constraints.Max, c.hits[index], index == c.cursor
	if chosen {
		entry = c.setup.current(entry)
	}
	mark := c.shelf.marks[entry.id]
	if mark == nil {
		mark = new(catalogMark)
		c.shelf.marks[entry.id] = mark
	}
	if mark.Clicked(gtx) {
		c.choose(gtx, index, c.narrow)
	}
	ink, quiet := th.R.Fg, th.R.Fg2
	if chosen {
		ink, quiet = appkit.SelectionInks(th)
	}
	how := i18n.Tf("Installer, %s", entry.release)
	if entry.edition != "" {
		how += ", " + editionName(entry.edition)
	}
	if entry.id.source == cloudImages {
		how = i18n.Tf("Cloud image, %s", cloudSize(entry.image.Size))
	}
	corner, large := th.Spec().Corner.Card, index < c.shelf.large
	target := float32(0)
	if mark.Hovered() || chosen {
		target = 1
	}
	up := mark.lift.To(gtx, th, target)
	kit.FillPart(gtx, th, image.Rectangle{Max: size}, corner, th.R.Field)
	words := func(gtx layout.Context) layout.Dimensions {
		return common.Stack(gtx, 0, kit.Text(th, th.T.Row, ink, entry.name), common.Fit(th, th.T.Caption, quiet, how))
	}
	return mark.Layout(gtx, th, entry.name+", "+how, corner, chosen, false, func(gtx layout.Context) layout.Dimensions {
		if !large {
			return layout.Inset{Left: th.Sp.S3, Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = 0
					return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
						layout.Rigid(catalogLogo(e, entry, 24, ink)), layout.Flexed(1, words))
				})
			})
		}
		common.Faint(gtx, th, up, func(size unit.Dp) layout.Widget { return catalogLogo(e, entry, size, th.R.Fg) })
		pad := gtx.Dp(th.Sp.S4)
		at := op.Offset(image.Pt(pad, pad-int(float32(gtx.Dp(3))*up))).Push(gtx.Ops)
		logo := gtx
		logo.Constraints.Min = image.Point{}
		catalogLogo(e, entry, 36, ink)(logo)
		at.Pop()
		layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return layout.Inset{Left: th.Sp.S4, Right: th.Sp.S3, Bottom: th.Sp.S3}.Layout(gtx, words)
		})
		return layout.Dimensions{Size: size}
	})
}

func catalogRule(e *env.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, max(1, gtx.Dp(1)))
		kit.Fill(gtx, e.Th, image.Rectangle{Max: size}, 0, e.Th.R.Vein)
		return layout.Dimensions{Size: size}
	}
}

func catalogLogo(e *env.Env, entry catalogEntry, size unit.Dp, ink color.NRGBA) layout.Widget {
	if e.Logos == nil {
		return layout.Spacer{Width: size, Height: size}.Layout
	}
	return e.Logos.Widget(e.Snap.Catalog.Logos[entry.id.slug], size, entry.name, ink)
}

func editionName(edition string) string { return strings.ReplaceAll(edition, "_", " ") }

func cloudSize(size string) string {
	if mb, ok := strings.CutSuffix(size, "M"); ok {
		return i18n.Tf("about %s MB", mb)
	}
	return size
}

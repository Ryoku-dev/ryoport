package common

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/ui/env"
)

// The plate under the tabs ends where the side of the page begins, whatever
// the title says: tabs once hung over its edge.
func TestTabsStayOnTheirPlate(t *testing.T) {
	th := theme.New(palette.FromPalette(palette.Load(palette.Dark), palette.Look{}))
	const width, aside, tabs = 1160, 346, 330
	for title := 100; title <= 700; title += 10 {
		e := &env.Env{Th: th, Sheet: &env.Sheet{Aside: aside}}
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(width, 800)}}
		box := func(wide, high int) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(min(wide, gtx.Constraints.Max.X), high)}
			}
		}
		size := Top(gtx, e, box(title, 44), box(tabs, 40), box(200, 40)).Size
		beside := e.Sheet.NW.X < width
		if beside && e.Sheet.NW.X+tabs > width-aside {
			t.Errorf("title of %d: tabs from %d end after the plate, at %d", title, e.Sheet.NW.X, width-aside)
		}
		if !beside && size.Y < 44+40 {
			t.Errorf("title of %d: the tabs are nowhere", title)
		}
	}
}

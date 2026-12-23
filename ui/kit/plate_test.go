package kit

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
)

// A plate's edge must stay inside the plate and go round each bite it was
// given, whatever the bites leave between them.
func TestPlateCornersGoRoundTheBites(t *testing.T) {
	size := f32.Pt(800, 500)
	for _, test := range []struct {
		name  string
		bites Bites
		has   []f32.Point
		n     int
	}{
		{"whole", Bites{}, []f32.Point{{}, {X: 800, Y: 500}}, 4},
		{"title and tools", Bites{NW: image.Pt(200, 60), NE: image.Pt(150, 60)}, []f32.Point{{Y: 60}, {X: 800, Y: 60}}, 8},
		{"no room between them", Bites{NW: image.Pt(500, 60), NE: image.Pt(290, 40)}, []f32.Point{{Y: 60}, {X: 800, Y: 60}}, 4},
		{"bar in the middle", Bites{Foot: image.Rect(300, 440, 500, 520)}, []f32.Point{{X: 800, Y: 500}, {Y: 500}}, 8},
		{"bar over the right edge", Bites{Foot: image.Rect(700, 440, 900, 520)}, []f32.Point{{X: 800, Y: 440}, {Y: 500}}, 6},
		{"bar over the left edge", Bites{Foot: image.Rect(-90, 440, 100, 520)}, []f32.Point{{Y: 440}, {X: 800, Y: 500}}, 6},
		{"bar wider than the plate", Bites{Foot: image.Rect(-9, 440, 900, 520)}, []f32.Point{{Y: 440}, {X: 800, Y: 440}}, 4},
		{"bar under the plate", Bites{Foot: image.Rect(300, 500, 500, 560)}, nil, 4},
	} {
		got := Plate{Bites: test.bites}.corners(size, 16)
		if len(got) != test.n {
			t.Errorf("%s: %d corners, want %d: %v", test.name, len(got), test.n, got)
		}
		for _, want := range test.has {
			if !slices.Contains(got, want) {
				t.Errorf("%s: no corner at %v: %v", test.name, want, got)
			}
		}
		for _, p := range got {
			if p.X < 0 || p.Y < 0 || p.X > size.X || p.Y > size.Y {
				t.Errorf("%s: %v is off the plate", test.name, p)
			}
		}
	}
}

// In Lithic the window, a plate and a tile on it are three tones, and a tile is
// a card of the library's: they were one flat plane told apart by a line.
func TestLithicPlatesAreLayers(t *testing.T) {
	for _, mode := range []palette.Mode{palette.Dark, palette.Light} {
		th := theme.New(palette.FromPalette(palette.Load(mode), palette.Look{}))
		planes := th.Planes()
		if PlateInk(th) != planes.Pane || TileInk(th) != planes.Card {
			t.Errorf("mode %v: a plate or a tile leaves the library's planes", mode)
		}
		if planes.Side == planes.Pane || planes.Pane == planes.Card {
			t.Errorf("mode %v: two layers have one tone", mode)
		}
	}
}

func TestHillsEndWithTheNewestReading(t *testing.T) {
	points := hillPoints([]float64{0, 0, 1}, image.Pt(350, 100), 1, 0, LandscapeSteps)
	last := points[len(points)-1]
	if last.X < 349 || last.Y > 5 {
		t.Errorf("the newest reading is at %v, want the top of the right edge", last)
	}
	if first := points[0]; first.X >= 0 || first.Y < 95 {
		t.Errorf("the oldest is at %v, want the ground left of the edge", first)
	}
}

// Two tiles side by side, one at a fifth and one full, looked equally busy
// when each filled its own height.
func TestAWholeLandStandsForAllOfIt(t *testing.T) {
	quiet := model.NewSeries(8)
	for i := range 4 {
		quiet.Push(.19, time.Unix(int64(i), 0))
	}
	th := theme.New(palette.FromPalette(palette.Load(palette.Dark), palette.Look{}))
	if top := (&Landscape{Whole: true}).top(layout.Context{Ops: new(op.Ops)}, th, []*model.Series{quiet}); top != 1 {
		t.Errorf("the height stands for %v, want all", top)
	}
}

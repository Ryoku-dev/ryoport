package kit

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

func TestColumnCount(t *testing.T) {
	tests := []struct {
		width int
		want  int
	}{
		{width: 199, want: 1},
		{width: 200, want: 2},
		{width: 320, want: 3},
	}
	for _, test := range tests {
		if got := columnCount(test.width, 96, 8, 6); got != test.want {
			t.Errorf("columnCount(%d) = %d, want %d", test.width, got, test.want)
		}
	}
	if got := columnCount(1000, 96, 8, 1); got != 9 {
		t.Errorf("columnCount for one tile = %d, want 9: a lone tile keeps its column width", got)
	}
}

func TestRowOffsetsKeepVariableElements(t *testing.T) {
	offsets := fillRowOffsets(nil, []int{56, 36, 0, 48}, 4, 56)
	want := []int{0, 60, 100, 160}
	if len(offsets) != len(want) {
		t.Fatalf("offset count = %d, want %d", len(offsets), len(want))
	}
	for i := range want {
		if offsets[i] != want[i] {
			t.Fatalf("offset %d = %d, want %d", i, offsets[i], want[i])
		}
	}
}

func TestLogoCacheKeyIncludesPathAndPixelSize(t *testing.T) {
	base := logoCacheKey("/logos/fedora.svg", 32)
	if base != logoCacheKey("/logos/fedora.svg", 32) {
		t.Fatal("equal path and pixel size produced different keys")
	}
	if base == logoCacheKey("/logos/fedora.svg", 48) {
		t.Fatal("different pixel sizes produced the same key")
	}
	if base == logoCacheKey("/logos/ubuntu.svg", 32) {
		t.Fatal("different paths produced the same key")
	}
}

func TestNormalizeCompactSimpleIconPaths(t *testing.T) {
	const arch = "M11.39.605C10.376 3.092 9.764 4.72 8.635 7.132c.693.734 1.543 1.589 2.923 2.554-1.484-.61-2.496-1.224-3.252-1.86C6.86 10.842 4.596 15.138 0 23.395c3.612-2.085 6.412-3.37 9.021-3.862a6.61 6.61 0 01-.171-1.547l.003-.115c.058-2.315 1.261-4.095 2.687-3.973 1.426.12 2.534 2.096 2.478 4.409a6.52 6.52 0 01-.146 1.243c2.58.505 5.352 1.787 8.914 3.844-.702-1.293-1.33-2.459-1.929-3.57-.943-.73-1.926-1.682-3.933-2.713 1.38.359 2.367.772 3.137 1.234-6.09-11.334-6.582-12.84-8.67-17.74zM22.898 21.36v-.623h-.234v-.084h.562v.084h-.234v.623h.331v-.707h.142l.167.5.034.107a2.26 2.26 0 01.038-.114l.17-.493H24v.707h-.091v-.593l-.206.593h-.084l-.205-.602v.602h-.091"
	const ubuntu = "M17.61.455a3.41 3.41 0 0 0-3.41 3.41 3.41 3.41 0 0 0 3.41 3.41 3.41 3.41 0 0 0 3.41-3.41 3.41 3.41 0 0 0-3.41-3.41zM12.92.8C8.923.777 5.137 2.941 3.148 6.451a4.5 4.5 0 0 1 .26-.007 4.92 4.92 0 0 1 2.585.737A8.316 8.316 0 0 1 12.688 3.6 4.944 4.944 0 0 1 13.723.834 11.008 11.008 0 0 0 12.92.8zm9.226 4.994a4.915 4.915 0 0 1-1.918 2.246 8.36 8.36 0 0 1-.273 8.303 4.89 4.89 0 0 1 1.632 2.54 11.156 11.156 0 0 0 .559-13.089zM3.41 7.932A3.41 3.41 0 0 0 0 11.342a3.41 3.41 0 0 0 3.41 3.409 3.41 3.41 0 0 0 3.41-3.41 3.41 3.41 0 0 0-3.41-3.41zm2.027 7.866a4.908 4.908 0 0 1-2.915.358 11.1 11.1 0 0 0 7.991 6.698 11.234 11.234 0 0 0 2.422.249 4.879 4.879 0 0 1-.999-2.85 8.484 8.484 0 0 1-.836-.136 8.304 8.304 0 0 1-5.663-4.32zm11.405.928a3.41 3.41 0 0 0-3.41 3.41 3.41 3.41 0 0 0 3.41 3.41 3.41 3.41 0 0 0 3.41-3.41 3.41 3.41 0 0 0-3.41-3.41z"

	for _, tc := range []struct {
		name      string
		path      string
		fragments []string
	}{
		{
			name: "arch",
			path: arch,
			fragments: []string{
				"M 11.39 .605 C 10.376 3.092",
				"c .693 .734 1.543 1.589",
				"a 6.61 6.61 0 0 1 -.171 -1.547",
				"z M 22.898 21.36 v -.623",
			},
		},
		{
			name: "ubuntu",
			path: ubuntu,
			fragments: []string{
				"M 17.61 .455 a 3.41 3.41 0 0 0 -3.41",
				"z M 12.92 .8 C 8.923 .777",
				"z M 3.41 7.932 A 3.41 3.41",
				"z m 11.405 .928 a 3.41 3.41",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizePathData(tc.path)
			for _, fragment := range tc.fragments {
				if !strings.Contains(got, fragment) {
					t.Fatalf("normalized path does not contain %q:\n%s", fragment, got)
				}
			}
		})
	}
}

func TestColouredArt(t *testing.T) {
	paint := func(fills ...color.RGBA) *image.RGBA {
		canvas := image.NewRGBA(image.Rect(0, 0, 10, 10))
		for i, fill := range fills {
			draw.Draw(canvas, image.Rect(0, i*10/len(fills), 10, (i+1)*10/len(fills)), image.NewUniform(fill), image.Point{}, draw.Src)
		}
		return canvas
	}
	bone := color.RGBA{230, 220, 203, 255}
	if colouredArt(paint(bone)) {
		t.Fatal("a single fill counts as coloured art")
	}
	edge := paint(bone)
	edge.SetRGBA(0, 0, color.RGBA{115, 110, 101, 128})
	if colouredArt(edge) {
		t.Fatal("antialiased edges count as a second colour")
	}
	if !colouredArt(paint(color.RGBA{255, 255, 255, 255}, color.RGBA{0, 120, 212, 255})) {
		t.Fatal("a mark on its own disc is not coloured art")
	}
}

func TestWindowsLogoPath(t *testing.T) {
	for _, path := range []string{"/logos/windows.svg", "/logos/windows.png", "/logos/WINDOWS.SVG"} {
		if !isWindowsLogo(path) {
			t.Fatalf("isWindowsLogo(%q) = false, want true", path)
		}
	}
	for _, path := range []string{"/logos/windows-11.svg", "/logos/windows.svg.old", "/logos/ubuntu.svg"} {
		if isWindowsLogo(path) {
			t.Fatalf("isWindowsLogo(%q) = true, want false", path)
		}
	}
}

func TestMapScrollDelta(t *testing.T) {
	tests := []struct {
		name      string
		delta     float32
		pxPerDP   float32
		x11       bool
		want      float32
		wantNotch bool
	}{
		{name: "Wayland notch", delta: 150, pxPerDP: 2, want: 240, wantNotch: true},
		{name: "Wayland two notches", delta: 300, pxPerDP: 1.5, want: 360, wantNotch: true},
		{name: "Wayland negative notch", delta: -150, pxPerDP: 2, want: -240, wantNotch: true},
		{name: "Wayland notch tolerance", delta: 150.4, pxPerDP: 2, want: 240, wantNotch: true},
		{name: "Wayland fractional touchpad", delta: 10.25, pxPerDP: 2, want: 20.5},
		{name: "Wayland rejects X11 notch", delta: 10, pxPerDP: 2, want: 20},
		{name: "X11 notch", delta: 10, pxPerDP: 1.5, x11: true, want: 180, wantNotch: true},
		{name: "X11 negative two notches", delta: -20, pxPerDP: 2, x11: true, want: -480, wantNotch: true},
		{name: "X11 fractional passthrough", delta: -3.25, pxPerDP: 2, x11: true, want: -6.5},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, notch := mapScrollDelta(test.delta, test.pxPerDP, test.x11)
			if notch != test.wantNotch {
				t.Fatalf("notch = %v, want %v", notch, test.wantNotch)
			}
			if math.Abs(float64(got-test.want)) > 0.001 {
				t.Fatalf("pixels = %v, want %v", got, test.want)
			}
		})
	}
}

// boxes reports whether th's shaper draws any letter of s in f as a box.
func boxes(th *theme.Theme, f font.Font, s string) bool {
	th.Shaper.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.I(16), MaxWidth: 1 << 20}, s)
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		if uint64(g.ID)&(1<<32-1) == 0 {
			return true
		}
	}
	return false
}

// A machine or server named in Hindi drew as boxes: Gio's system font lookup ignores the
// script, so the styles' Geologica never reached a Devanagari font. Every text style must.
func TestTextStylesShapeHindiWithASystemFont(t *testing.T) {
	const word = "प्यार"
	if boxes(styleTheme(design.Lithic), font.Font{Typeface: "Noto Sans Devanagari"}, word) {
		t.Skip("no Devanagari font installed")
	}
	for _, style := range []design.Style{design.Lithic, design.Material, design.Adwaita, design.Fluent} {
		th := styleTheme(style)
		types := map[string]theme.TextStyle{
			"Name": th.T.Name, "Section": th.T.Section, "Title": th.T.Title, "Row": th.T.Row,
			"Body": th.T.Body, "Label": th.T.Label, "Caption": th.T.Caption, "Mono": th.T.Mono,
		}
		for name, ts := range types {
			if boxes(th, ts.Face, word) {
				t.Errorf("%v %s draws %q as boxes", style, name, word)
			}
		}
	}
}

func styleTheme(style design.Style) *theme.Theme {
	roles := palette.FromPalette(palette.Load(palette.Dark), palette.Look{})
	return theme.New(roles).In(style, roles)
}

// In Material a run of rows is one segmented group, as Android's Settings draws
// it: 16 on the group's outer edges, 4 between rows, 12 under the pointer and 16
// when chosen, 2 apart (material/components.md, segmented list).
func TestMaterialRowsAreOneSegmentedGroup(t *testing.T) {
	th := styleTheme(design.Material)
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	bounds := image.Rect(0, 0, 320, 56)
	corner := th.Spec().Corner
	for _, test := range []struct {
		name        string
		first, last bool
		inner       float32
		want        [4]int // NW NE SE SW
	}{
		{"first", true, false, corner.RowInner, [4]int{16, 16, 4, 4}},
		{"middle", false, false, corner.RowInner, [4]int{4, 4, 4, 4}},
		{"last", false, true, corner.RowInner, [4]int{4, 4, 16, 16}},
		{"only", true, true, corner.RowInner, [4]int{16, 16, 16, 16}},
		{"middle hovered", false, false, corner.RowHover, [4]int{12, 12, 12, 12}},
		{"first hovered keeps its outer corner", true, false, corner.RowHover, [4]int{16, 16, 12, 12}},
		{"middle chosen", false, false, corner.Row, [4]int{16, 16, 16, 16}},
	} {
		if got := segmentCorners(gtx, th, bounds, test.first, test.last, test.inner); got != test.want {
			t.Errorf("%s: corners = %v, want %v", test.name, got, test.want)
		}
	}
	if got := (&RowList{Grouped: true}).RowGap(gtx, th); got != 2 {
		t.Errorf("a grouped list's rows stand %d apart, want 2", got)
	}

	// the row itself: rest, under the pointer, chosen
	anim.SetReduce(true)
	t.Cleanup(func() { anim.SetReduce(false) })
	var press Press
	var router input.Router
	inner := func(selected bool) float32 {
		ops := new(op.Ops)
		gtx := layout.Context{Ops: ops, Source: router.Source(), Metric: gtx.Metric, Constraints: layout.Exact(bounds.Max)}
		press.Row(gtx, th, "row", false, false, selected, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		router.Frame(ops)
		return press.inner.Value(gtx)
	}
	if got := inner(false); got != corner.RowInner {
		t.Errorf("a resting row's inner corner = %v, want %v", got, corner.RowInner)
	}
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(100, 28)})
	if got := inner(false); got != corner.RowHover {
		t.Errorf("a hovered row's inner corner = %v, want %v", got, corner.RowHover)
	}
	if got := inner(true); got != corner.Row {
		t.Errorf("a chosen row's inner corner = %v, want %v", got, corner.Row)
	}
}

// The other styles keep their rows as they were: Lithic square and flush, the
// row list's own gap between its rows.
func TestRowsStayInTheOtherStyles(t *testing.T) {
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	for _, style := range []design.Style{design.Lithic, design.Adwaita, design.Fluent} {
		th := styleTheme(style)
		if segmented(th) {
			t.Errorf("%s draws its rows as segments", style)
		}
		if got := gtx.Dp(SegmentGap(th)); got != 0 {
			t.Errorf("%s puts %d between flush rows", style, got)
		}
		if got, want := (&RowList{Grouped: true}).RowGap(gtx, th), gtx.Dp(tokens.SizeRowListGap); got != want {
			t.Errorf("%s list gap = %d, want %d", style, got, want)
		}
	}
	if got := RowCorner(styleTheme(design.Lithic)); got != 0 {
		t.Errorf("a Lithic row's corner = %v, want square", got)
	}
}

// A chosen row's hover, press and ripple take the selection's ink in the styles that
// layer their states, as the library's tablet does; Lithic keeps the row's own.
func TestChosenRowsLayerTheSelectionInk(t *testing.T) {
	bounds := image.Rect(0, 0, 320, 56)
	for _, style := range []design.Style{design.Material, design.Adwaita, design.Fluent, design.Lithic} {
		th := styleTheme(style)
		var press Press
		ink := func(selected bool) color.NRGBA {
			gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(bounds.Max)}
			press.Row(gtx, th, "row", true, true, selected, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
			return press.plane.Ink
		}
		want, _ := SelectionInks(th)
		if !th.Spec().Look.Layer {
			want = color.NRGBA{}
		}
		if got := ink(true); got != want {
			t.Errorf("%s: a chosen row's layer ink = %v, want %v", style, got, want)
		}
		if got := ink(false); got != (color.NRGBA{}) {
			t.Errorf("%s: a resting row's layer ink = %v, want the row's own", style, got)
		}
	}
}

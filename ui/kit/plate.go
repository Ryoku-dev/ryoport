package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	lithic "github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Bites are the pieces a plate gives up to what stands beside it on the
// window: a title at its top left, tools at its top right, a smaller plate in
// its lower right corner, and the bar at its foot. NW, NE and SE are sizes;
// Foot is a place on the plate, and may reach past its sides.
type Bites struct {
	NW, NE, SE image.Point
	Foot       image.Rectangle
}

// Light is the glow on a plate's edge near the pointer.
type Light = lithic.EdgeLight

// Plate is a big surface whose edge flows round what is docked at it.
type Plate struct {
	Bites
	Ink color.NRGBA
	// Light, where it is kept between frames, lights the plate's edge near the pointer in Lithic
	Light *Light
}

// PlateInk is the plane of a plate.
func PlateInk(th *theme.Theme) color.NRGBA { return th.Planes().Pane }

// TileInk is the plane of a tile on a plate: a card in Lithic, the style's
// control tone elsewhere.
func TileInk(th *theme.Theme) color.NRGBA {
	if th.Spec().Look.Engraved {
		return th.Planes().Card
	}
	return th.R.Field
}

// FillTile lays a tile on its plate, with the style's line round a card.
func FillTile(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, corner float32, ink color.NRGBA) {
	lithic.FillPart(gtx, th, bounds, corner, ink)
	if line := th.Planes().CardStroke; line.A > 0 && th.Spec().Look.Engraved {
		lithic.StrokePart(gtx, th, bounds, corner, line)
	}
}

// WorkInk washes the part of a plane whose work is done. Gio blends in linear
// light, where a wash comes out stronger on dark; the other styles keep it so.
func WorkInk(th *theme.Theme) color.NRGBA {
	if th.Spec().Look.Engraved && th.R.Dark {
		return palette.WithAlpha(th.R.Gold, .08)
	}
	return palette.WithAlpha(th.R.Gold, .26)
}

// PlateCorner is the corner of a plate in pixels: a dialog's, the largest a
// style has for a surface.
func PlateCorner(gtx layout.Context, th *theme.Theme) float32 {
	return float32(gtx.Dp(unit.Dp(th.Spec().Corner.Dialog)))
}

// Layout draws the plate as large as it may be and body cut to its shape.
func (p Plate) Layout(gtx layout.Context, th *theme.Theme, body layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	shape := p.path(gtx, th, size)
	ink := p.Ink
	if ink.A == 0 {
		ink = PlateInk(th)
	}
	area := clip.Outline{Path: shape}.Op().Push(gtx.Ops)
	paint.Fill(gtx.Ops, ink)
	gtx.Constraints = layout.Exact(size)
	if body != nil {
		body(gtx)
	}
	area.Pop()
	if line := th.Planes().PaneStroke; line.A > 0 {
		// half of it falls outside the plate, so it is cut to the plate and drawn twice as wide
		inside := clip.Outline{Path: p.path(gtx, th, size)}.Op().Push(gtx.Ops)
		paint.FillShape(gtx.Ops, line, clip.Stroke{Path: p.path(gtx, th, size), Width: float32(2 * max(1, gtx.Dp(1)))}.Op())
		inside.Pop()
	}
	if p.Light != nil {
		p.Light.Along(gtx, th, image.Rectangle{Max: size}, func() clip.Op {
			return clip.Stroke{Path: p.path(gtx, th, size), Width: float32(gtx.Dp(1.5))}.Op()
		})
	}
	return layout.Dimensions{Size: size}
}

// Clip is the plate's shape with its top corners left square, for what is laid
// over it and may stand off it at the top.
func (p Plate) Clip(gtx layout.Context, th *theme.Theme) clip.Op {
	size := gtx.Constraints.Max
	corners := p.corners(f32.Pt(float32(size.X), float32(size.Y)), float32(gtx.Dp(th.Sp.S4)))
	above := float32(size.Y)
	for i := range corners {
		if corners[i].Y == 0 {
			corners[i].Y = -above
		}
	}
	return clip.Outline{Path: smooth(gtx.Ops, corners, PlateCorner(gtx, th), th.Spec().Round)}.Op()
}

func (p Plate) path(gtx layout.Context, th *theme.Theme, size image.Point) clip.PathSpec {
	slant := float32(gtx.Dp(th.Sp.S4))
	return smooth(gtx.Ops, p.corners(f32.Pt(float32(size.X), float32(size.Y)), slant), PlateCorner(gtx, th), th.Spec().Round)
}

// corners are the plate's corners clockwise from its top left, before they are
// cut or rounded. A bite's wall leans by slant, so the edge flows into it.
func (p Plate) corners(size f32.Point, slant float32) []f32.Point {
	w, h := size.X, size.Y
	pt := func(v image.Point) (float32, float32) { return min(w, float32(v.X)), min(h, float32(v.Y)) }
	lean := slant * .4
	nwX, nwY := pt(p.NW)
	neX, neY := pt(p.NE)
	seX, seY := pt(p.SE)
	out := make([]f32.Point, 0, 16)
	if nwX > 0 && nwX+neX+4*slant > w {
		// no room to rise between the two: the plate starts under both
		top := max(nwY, neY)
		out = append(out, f32.Pt(0, top), f32.Pt(w, top))
	} else {
		if nwX > 0 && nwY > 0 {
			out = append(out, f32.Pt(0, nwY), f32.Pt(nwX-lean, nwY), f32.Pt(nwX+lean, 0))
		} else {
			out = append(out, f32.Pt(0, 0))
		}
		if neX > 0 && neY > 0 {
			out = append(out, f32.Pt(w-neX-lean, 0), f32.Pt(w-neX+lean, neY), f32.Pt(w, neY))
		} else {
			out = append(out, f32.Pt(w, 0))
		}
	}

	left, right, top := float32(p.Foot.Min.X), float32(p.Foot.Max.X), float32(p.Foot.Min.Y)
	foot := !p.Foot.Empty() && top < h && right > 0 && left < w
	east, west := foot && right+3*slant > w, foot && left-3*slant < 0
	switch {
	case foot && east && west:
		return append(out, f32.Pt(w, top), f32.Pt(0, top))
	case foot && east:
		out = append(out, f32.Pt(w, top), f32.Pt(left+lean, top), f32.Pt(left-lean, h))
	case seX > 0 && seY > 0:
		out = append(out, f32.Pt(w, h-seY), f32.Pt(w-seX+lean, h-seY), f32.Pt(w-seX-lean, h))
	default:
		out = append(out, f32.Pt(w, h))
	}
	switch {
	case foot && west:
		return append(out, f32.Pt(right+lean, h), f32.Pt(right-lean, top), f32.Pt(0, top))
	case foot && !east:
		out = append(out, f32.Pt(right+lean, h), f32.Pt(right-lean, top), f32.Pt(left+lean, top), f32.Pt(left-lean, h))
	}
	return append(out, f32.Pt(0, h))
}

// The shoulders of the library's cut: how far they reach along an edge, a share of the
// cut's leg, and into its face (spatial.Cut: .27 and .19 of the cut).
const shoulderEdge, shoulderFace = .27, .19

// smooth closes corners into a path, each cut straight or turned by r, and by
// less where two corners are near each other.
func smooth(ops *op.Ops, corners []f32.Point, r float32, round bool) clip.PathSpec {
	var path clip.Path
	path.Begin(ops)
	n := len(corners)
	for i, b := range corners {
		a, c := corners[(i+n-1)%n], corners[(i+1)%n]
		in, on := length(a.Sub(b)), length(c.Sub(b))
		cut := min(r, in/2, on/2)
		if !round {
			// room for the shoulders on the edges beside the cut
			cut = min(r, in/2/(1+shoulderEdge), on/2/(1+shoulderEdge))
		}
		from, to := b, b
		if in > 0 && on > 0 {
			from, to = b.Add(a.Sub(b).Mul(cut/in)), b.Add(c.Sub(b).Mul(cut/on))
		}
		if !round && in > 0 && on > 0 {
			// the library's cut: a straight face that turns into each edge by a small curve
			start, end := from.Add(a.Sub(b).Mul(cut*shoulderEdge/in)), to.Add(c.Sub(b).Mul(cut*shoulderEdge/on))
			face := to.Sub(from).Mul(shoulderFace)
			if i == 0 {
				path.MoveTo(start)
			} else {
				path.LineTo(start)
			}
			path.QuadTo(from, from.Add(face))
			path.LineTo(to.Sub(face))
			path.QuadTo(to, end)
			continue
		}
		if i == 0 {
			path.MoveTo(from)
		} else {
			path.LineTo(from)
		}
		if round {
			// a cubic this deep follows a circle in a right angle
			const deep = .5523
			path.CubeTo(from.Add(b.Sub(from).Mul(deep)), to.Add(b.Sub(to).Mul(deep)), to)
		} else {
			path.LineTo(to)
		}
	}
	path.Close()
	return path.End()
}

func length(p f32.Point) float32 { return float32(math.Hypot(float64(p.X), float64(p.Y))) }

// Night is what a screen with nothing on it is, in every style.
func Night(th *theme.Theme) color.NRGBA {
	night := th.R.Scrim
	night.A = 255
	return night
}

// Shade darkens the foot of a picture for words that take the last high pixels
// of it. It clears up over as much again above them.
func Shade(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, high int, strength float32) {
	dark := Night(th)
	dark.A = uint8(255 * strength)
	clear := dark
	clear.A = 0
	line := max(bounds.Min.Y, bounds.Max.Y-high)
	top := max(bounds.Min.Y, line-high)
	paint.FillShape(gtx.Ops, dark, clip.Rect(image.Rect(bounds.Min.X, line, bounds.Max.X, bounds.Max.Y)).Op())
	defer clip.Rect(image.Rect(bounds.Min.X, top, bounds.Max.X, line)).Push(gtx.Ops).Pop()
	paint.LinearGradientOp{
		Stop1: f32.Pt(0, float32(line)), Color1: dark,
		Stop2: f32.Pt(0, float32(top)), Color2: clear,
	}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// Glow is light in ink from the foot of size, gone at half its height.
func Glow(gtx layout.Context, ink color.NRGBA, size image.Point, strength float32) {
	lit, clear := ink, ink
	lit.A, clear.A = uint8(255*strength), 0
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	paint.LinearGradientOp{Stop1: f32.Pt(0, float32(size.Y)), Color1: lit, Stop2: f32.Pt(0, float32(size.Y)/2), Color2: clear}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// FillPart draws a part in the style's shape on fractions of its corner, for a
// surface that turns from one part into another.
func FillPart(gtx layout.Context, th *theme.Theme, bounds image.Rectangle, from, to, amount float32, ink color.NRGBA) {
	half := float32(gtx.Metric.PxToDp(min(bounds.Dx(), bounds.Dy()))) / 2
	lithic.FillPart(gtx, th, bounds, min(from, half)+(to-min(from, half))*min(1, max(0, amount)), ink)
}

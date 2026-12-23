package kit

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Torii is Ryoport's own mark, the gate over water of its icon, in the reader's
// colours. Its places are those of packaging/linux/dev.ryoku.ryoport.svg.
func Torii(th *theme.Theme) kit.BrandMarkFunc {
	return func(gtx layout.Context, size unit.Dp) layout.Dimensions {
		side := gtx.Dp(size)
		// the other styles set the mark on their accent, where a second colour is lost
		gate, sea := th.R.OnSel, th.R.OnSel
		if th.Spec().Look.Engraved {
			gate, sea = th.R.Fg, th.R.Jasper
		}
		at := func(x, y float32) f32.Point {
			return f32.Pt((x-24)/208, (y-32)/208).Mul(float32(side))
		}
		fill := func(ink color.NRGBA, draw func(p *clip.Path)) {
			var path clip.Path
			path.Begin(gtx.Ops)
			draw(&path)
			path.Close()
			paint.FillShape(gtx.Ops, ink, clip.Outline{Path: path.End()}.Op())
		}
		shape := func(points ...float32) {
			fill(gate, func(p *clip.Path) {
				p.MoveTo(at(points[0], points[1]))
				for i := 2; i < len(points); i += 2 {
					p.LineTo(at(points[i], points[i+1]))
				}
			})
		}
		shape(83, 100, 102, 100, 94, 194, 73, 194)
		shape(173, 100, 154, 100, 162, 194, 183, 194)
		shape(119, 96, 137, 96, 137, 126, 119, 126)
		shape(54, 120, 202, 120, 202, 137, 54, 137)
		fill(gate, func(p *clip.Path) {
			p.MoveTo(at(34, 58))
			p.QuadTo(at(128, 80), at(222, 58))
			p.LineTo(at(214, 88))
			p.QuadTo(at(128, 103), at(42, 88))
		})
		var water clip.Path
		water.Begin(gtx.Ops)
		water.MoveTo(at(46, 212))
		for i := range 6 {
			x, bend := 46+27.3*float32(i), float32(12)
			if i%2 == 1 {
				bend = -bend
			}
			water.QuadTo(at(x+13.65, 212-bend), at(x+27.3, 212))
		}
		paint.FillShape(gtx.Ops, sea, clip.Stroke{Path: water.End(), Width: float32(side) * 12 / 208}.Op())
		return layout.Dimensions{Size: image.Pt(side, side)}
	}
}

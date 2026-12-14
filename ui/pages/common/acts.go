package common

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// Acts lays a page's buttons in a row, gap apart, and starts a new line when
// the pane has no room for the next one.
func Acts(gtx layout.Context, gap unit.Dp, widgets ...layout.Widget) layout.Dimensions {
	type placed struct {
		size image.Point
		call op.CallOp
	}
	space, lineGap := gtx.Dp(gap), gtx.Dp(8)
	gtx.Constraints.Min = image.Point{}
	var line []placed
	var size image.Point
	width, height := 0, 0
	flush := func() {
		if len(line) == 0 {
			return
		}
		if size.Y > 0 {
			size.Y += lineGap
		}
		x := 0
		for _, item := range line {
			offset := op.Offset(image.Pt(x, size.Y+(height-item.size.Y)/2)).Push(gtx.Ops)
			item.call.Add(gtx.Ops)
			offset.Pop()
			x += item.size.X + space
		}
		size = image.Pt(max(size.X, width), size.Y+height)
		line, width, height = line[:0], 0, 0
	}
	for _, widget := range widgets {
		macro := op.Record(gtx.Ops)
		dims := widget(gtx)
		call := macro.Stop()
		if dims.Size.X == 0 {
			continue
		}
		if len(line) > 0 && width+space+dims.Size.X > gtx.Constraints.Max.X {
			flush()
		}
		if len(line) > 0 {
			width += space
		}
		width += dims.Size.X
		height = max(height, dims.Size.Y)
		line = append(line, placed{dims.Size, call})
	}
	flush()
	return layout.Dimensions{Size: size}
}

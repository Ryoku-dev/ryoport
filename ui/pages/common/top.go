package common

import (
	"image"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoport/ui/env"
)

const (
	topHeight = unit.Dp(44)
	// topNarrow is the width under which the tools stand below the title.
	topNarrow = unit.Dp(560)
	// riseMost is wider than any row of tabs, in pixels: it is measured first.
	riseMost = 4096
	// Tabs and filters start at one place on every page, or on the next step
	// after it where the title is longer.
	riseAt   = unit.Dp(400)
	riseStep = unit.Dp(40)
)

// Top is a page's first line. The title and the tools stand on the window
// itself, one at each end, and the page's plate rises between them with rise
// on it: its tabs or its filters. Where that does not fit, rise is the first
// line on the plate.
func Top(gtx layout.Context, e *env.Env, title, rise, tools layout.Widget) layout.Dimensions {
	th := e.Th
	if e.Sheet == nil {
		e.Sheet = new(env.Sheet)
	}
	width, pad := gtx.Constraints.Max.X, gtx.Dp(th.Sp.S3)
	room := width - e.Controls
	if e.Class == env.Compact {
		room -= pad // no plate's edge stands between the tools and the window's
	}
	gtx.Constraints.Min = image.Point{}
	measure := func(w layout.Widget, most int) (image.Point, op.CallOp) {
		record := op.Record(gtx.Ops)
		size := image.Point{}
		if w != nil {
			gtx := gtx
			gtx.Constraints.Max.X = max(0, most)
			size = w(gtx).Size
		}
		return size, record.Stop()
	}
	put := func(at image.Point, call op.CallOp) {
		defer op.Offset(at).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
	}
	height := gtx.Dp(topHeight)
	if width < gtx.Dp(topNarrow) {
		name, nameCall := measure(title, room-2*pad)
		put(image.Pt(pad, max(0, height-name.Y)/2), nameCall)
		y := max(height, name.Y)
		if set, setCall := measure(tools, width-2*pad); set.X > 0 {
			put(image.Pt(pad, y+pad/2), setCall)
			y += pad/2 + set.Y
		}
		y += pad / 2
		e.Sheet.NW, e.Sheet.NE = image.Pt(width, y), image.Point{}
		return underTop(gtx, y, pad, pad, measureRise(gtx, rise, width-2*pad), put)
	}
	set, setCall := measure(tools, room*6/10)
	name, nameCall := measure(title, room-set.X-4*pad)
	left := name.X + 2*pad
	if step := gtx.Dp(riseStep); rise != nil && width >= gtx.Dp(1000) {
		left = max(gtx.Dp(riseAt), (left+step-1)/step*step)
	}
	between := func() (right, free int) {
		right = set.X + e.Controls
		if set.X > 0 {
			right += pad
		}
		return right, width - left - max(right, e.Sheet.Aside) - 6*pad
	}
	right, free := between()
	line, lineCall := image.Point{}, op.CallOp{}
	if rise != nil {
		// the tabs say where one is, so they go before the last of the tools,
		// which are in the menu too
		line, lineCall = measure(rise, riseMost)
		if over := line.X - free; over > 0 && set.X-over > gtx.Dp(200) && len(i18n.Table()) == 0 {
			set, setCall = measure(tools, set.X-over)
			right, free = between()
		}
		// beside others the plate can't give way, so the title does
		if over := line.X - free; over > 0 && e.Sheet.Aside > 0 && over < name.X/3 {
			name, nameCall = measure(title, left-2*pad-over)
			left = name.X + 2*pad
			right, free = between()
		}
		if line.X > free {
			line, lineCall = image.Point{}, op.CallOp{}
		}
	}
	height = max(height, name.Y, set.Y)
	put(image.Pt(pad, (height-name.Y)/2), nameCall)
	put(image.Pt(room-set.X, (height-set.Y)/2), setCall)
	foot := height + pad
	e.Sheet.NW, e.Sheet.NE = image.Pt(left+pad, foot), image.Pt(right+pad, foot)
	if set.X == 0 && e.Controls == 0 {
		e.Sheet.NE = image.Point{}
	}
	if line.X > 0 || rise == nil {
		put(image.Pt(left+3*pad, (height-line.Y)/2+pad/4), lineCall)
		if rise == nil {
			e.Sheet.NW.X = width
		}
		return layout.Dimensions{Size: image.Pt(width, foot)}
	}
	e.Sheet.NW.X = width
	side := gtx.Dp(th.Sp.S5) // where the rows under it start
	return underTop(gtx, foot, pad, side, measureRise(gtx, rise, width-2*side), put)
}

type risen struct {
	size image.Point
	call op.CallOp
}

func measureRise(gtx layout.Context, rise layout.Widget, width int) (out risen) {
	record := op.Record(gtx.Ops)
	if rise != nil {
		gtx.Constraints.Max.X = width
		out.size = rise(gtx).Size
	}
	out.call = record.Stop()
	return out
}

func underTop(gtx layout.Context, y, gap, side int, rise risen, put func(image.Point, op.CallOp)) layout.Dimensions {
	width := gtx.Constraints.Max.X
	if rise.size.Y == 0 {
		return layout.Dimensions{Size: image.Pt(width, y)}
	}
	put(image.Pt(side, y+gap), rise.call)
	return layout.Dimensions{Size: image.Pt(width, y+gap+rise.size.Y)}
}

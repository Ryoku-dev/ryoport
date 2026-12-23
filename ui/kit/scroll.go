package kit

import (
	"image"
	"math"
	"os"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	lithic "github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

const (
	wheelStepDP        = 120
	notchScrollTime    = 140 * time.Millisecond
	scrollRangeLimit   = 1 << 30
	notchDecayDivisor  = 5
	scrollFloatEpsilon = 0.001
)

var scrollOnX11 = os.Getenv("WAYLAND_DISPLAY") == ""

// List is a vertical widget.List with the library's scroll rail. It owns
// wheel and touchpad scroll events so Wayland surface-pixel deltas can be
// converted to the buffer-pixel offsets used by Gio's list. The library's own
// list keeps its position private, and pages here jump to a row they choose.
type List struct {
	widget.List

	// Clear keeps the rows off the scroll rail outside Lithic, for a list
	// whose rows run to its edge.
	Clear bool

	rail lithic.ScrollRail

	scrollTag  uint8
	pending    float32
	fraction   float32
	lastDrain  time.Time
	drainUntil time.Time
}

func mapScrollDelta(delta, pxPerDP float32, x11 bool) (pixels float32, notch bool) {
	notchSize := float32(150)
	if x11 {
		notchSize = 10
	}
	notches := float32(math.Round(float64(delta / notchSize)))
	if notches != 0 && float32(math.Abs(float64(delta-notches*notchSize))) <= 0.5 {
		return notches * wheelStepDP * pxPerDP, true
	}
	return delta * pxPerDP, false
}

func (l *List) scrollRange() pointer.ScrollRange {
	var r pointer.ScrollRange
	if l.Position.First > 0 || l.Position.Offset > 0 {
		r.Min = -scrollRangeLimit
	}
	if l.Position.BeforeEnd {
		r.Max = scrollRangeLimit
	}
	return r
}

func (l *List) addOffset(delta float32) int {
	if delta < 0 {
		l.Position.BeforeEnd = true
	}
	total := l.fraction + delta
	whole := int(total)
	l.fraction = total - float32(whole)
	l.Position.Offset += whole
	return whole
}

func (l *List) queueNotch(gtx layout.Context, pixels float32) {
	l.pending += pixels
	if float32(math.Abs(float64(l.pending))) < scrollFloatEpsilon {
		l.clearPending()
		return
	}
	if l.lastDrain.IsZero() {
		l.lastDrain = gtx.Now
	}
	l.drainUntil = gtx.Now.Add(notchScrollTime)
}

func (l *List) clearPending() {
	l.pending = 0
	l.lastDrain = time.Time{}
	l.drainUntil = time.Time{}
}

func (l *List) drainNotches(gtx layout.Context) int {
	if l.pending == 0 {
		return 0
	}
	if anim.Reduced() || !gtx.Now.Before(l.drainUntil) {
		delta := l.pending
		l.clearPending()
		return l.addOffset(delta)
	}
	if l.lastDrain.IsZero() || !gtx.Now.After(l.lastDrain) {
		l.lastDrain = gtx.Now
		gtx.Execute(op.InvalidateCmd{})
		return 0
	}

	elapsed := gtx.Now.Sub(l.lastDrain)
	tau := float64(notchScrollTime) / notchDecayDivisor
	portion := float32(1 - math.Exp(-float64(elapsed)/tau))
	delta := l.pending * portion
	l.pending -= delta
	l.lastDrain = gtx.Now
	applied := l.addOffset(delta)
	if l.pending != 0 {
		gtx.Execute(op.InvalidateCmd{})
	}
	return applied
}

func (l *List) updateScroll(gtx layout.Context) (layout.Position, int) {
	before := l.Position
	filter := pointer.Filter{
		Target:  &l.scrollTag,
		Kinds:   pointer.Scroll,
		ScrollY: l.scrollRange(),
	}
	applied := 0
	for {
		event, ok := gtx.Event(filter)
		if !ok {
			break
		}
		e, ok := event.(pointer.Event)
		if !ok {
			continue
		}
		pixels, notch := mapScrollDelta(e.Scroll.Y, gtx.Metric.PxPerDp, scrollOnX11)
		if notch && !anim.Reduced() {
			l.queueNotch(gtx, pixels)
			continue
		}
		applied += l.addOffset(pixels)
	}
	applied += l.drainNotches(gtx)
	return before, applied
}

// ScrollPages scrolls by pages of the height the list has.
func (l *List) ScrollPages(gtx layout.Context, pages float32) {
	if pages == 0 {
		return
	}
	l.clearPending()
	l.Position.BeforeEnd = true
	l.Position.Offset += int(pages * float32(gtx.Constraints.Max.Y))
}

func sameListPosition(a, b layout.Position) bool {
	return a.First == b.First && a.Offset == b.Offset
}

// Gutter is the room Clear leaves beside the rows.
func (l *List) Gutter(th *theme.Theme) unit.Dp {
	if l.Clear && th.Spec().Look.Layer {
		return th.Sp.S3
	}
	return 0
}

// FootKey is where layout.Context.Values holds how many pixels of a page's foot
// the bar covers. A list ends that much lower, so its last row can be seen.
const FootKey = "ryoport.foot"

func (l *List) Layout(gtx layout.Context, th *theme.Theme, n int, el layout.ListElement) layout.Dimensions {
	l.Axis = layout.Vertical
	foot, _ := gtx.Values[FootKey].(int)
	gtx.Values = nil // a list inside this one ends where it ends
	before, applied := l.updateScroll(gtx)
	dims := l.List.Layout(gtx, n, func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Right: l.Gutter(th)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			dims := el(gtx, i)
			if i == n-1 {
				dims.Size.Y += foot
			}
			return dims
		})
	})

	// The catcher sits above the rows, so it must pass presses through: a
	// non-pass area would hide every row from the pointer. Gio hands a scroll
	// to the topmost handler first and only the part outside its range goes
	// further, so the list still gets every scroll it can use.
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect(image.Rectangle{Max: dims.Size}).Push(gtx.Ops)
	event.Op(gtx.Ops, &l.scrollTag)
	area.Pop()
	pass.Pop()

	if applied != 0 && sameListPosition(before, l.Position) && l.pending != 0 {
		l.clearPending()
		l.fraction = 0
	}

	rail := gtx
	rail.Constraints = layout.Exact(dims.Size)
	l.rail.Layout(rail, th, &l.List.List, n)
	return dims
}

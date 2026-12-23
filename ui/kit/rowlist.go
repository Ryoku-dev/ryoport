package kit

import (
	"image"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	lithic "github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/spatial"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// RowList is the fleet's list: the library's row list draws the same
// gliding selection, but the fleet moves a keyboard cursor apart from the
// selection and scrolls it into view itself, which needs the list's position.
type RowList struct {
	List
	// Grouped says the rows are one run of Press.Row: a style that sets rows
	// apart as segments stands them its SegmentGap apart.
	Grouped bool
	// Dense rows of a table touch, where the style has no segments.
	Dense bool

	heights       []int
	offsets       []int
	defaultHeight int
	slabFrom      spatial.Span
	slabPainted   spatial.Span
	slabStart     time.Time
	slabDuration  time.Duration
	slabPosition  layout.Position
	selected      int
	selectedReady bool
	slabVisible   bool
}

func fillRowOffsets(dst, heights []int, gap, fallback int) []int {
	if cap(dst) < len(heights) {
		dst = make([]int, len(heights))
	} else {
		dst = dst[:len(heights)]
	}
	y := 0
	for i, height := range heights {
		dst[i] = y
		if height <= 0 {
			height = fallback
		}
		y += height
		if i+1 < len(heights) {
			y += gap
		}
	}
	return dst
}

func (l *RowList) resize(n, fallback int) {
	if l.defaultHeight != fallback {
		l.heights = nil
		l.offsets = nil
		l.defaultHeight = fallback
	}
	if cap(l.heights) < n {
		next := make([]int, n)
		copy(next, l.heights)
		l.heights = next
	} else {
		old := len(l.heights)
		l.heights = l.heights[:n]
		if n > old {
			clear(l.heights[old:])
		}
	}
}

// RowGap is the room the list leaves between its rows.
func (l *RowList) RowGap(gtx layout.Context, th *theme.Theme) int {
	if l.Grouped && segmented(th) {
		return gtx.Dp(SegmentGap(th))
	}
	if l.Dense {
		return 0
	}
	return gtx.Dp(tokens.SizeRowListGap)
}

// Height is how tall the rows are together, as far as they have been drawn.
func (l *RowList) Height() int {
	if n := len(l.offsets); n > 0 {
		return l.offsets[n-1] + max(l.heights[n-1], 0)
	}
	return 0
}

func (l *RowList) Layout(gtx layout.Context, th *theme.Theme, n int, selected int, row func(gtx layout.Context, i int) layout.Dimensions) layout.Dimensions {
	n = max(0, n)
	gap := l.RowGap(gtx, th)
	fallback := gtx.Dp(th.RowHeight())
	l.resize(n, fallback)
	l.List.Gap = gap

	macro := op.Record(gtx.Ops)
	dims := l.List.Layout(gtx, th, n, func(gtx layout.Context, i int) layout.Dimensions {
		dims := row(gtx, i)
		if i >= 0 && i < len(l.heights) {
			l.heights[i] = dims.Size.Y
		}
		return dims
	})
	content := macro.Stop()

	l.offsets = fillRowOffsets(l.offsets, l.heights, gap, fallback)
	visible := false
	targetY, slabH := 0, fallback
	if selected >= 0 && selected < len(l.offsets) && l.Position.First >= 0 && l.Position.First < len(l.offsets) {
		targetY = l.offsets[selected] - l.offsets[l.Position.First] - l.Position.Offset
		slabH = l.heights[selected]
		if slabH <= 0 {
			slabH = fallback
		}
		visible = targetY < dims.Size.Y && targetY+slabH > 0
	}
	// outside Lithic a chosen row draws its own plane
	if visible && !th.Spec().Look.Layer {
		target := spatial.Span{Start: float64(targetY), End: float64(targetY + slabH), Cross: 1}
		switch {
		case !l.selectedReady || !l.slabVisible || anim.Reduced() || !sameListPosition(l.slabPosition, l.Position):
			l.slabDuration = 0
		case l.selected != selected:
			l.slabFrom = l.slabPainted
			l.slabStart = gtx.Now
			distance := (target.Start - l.slabFrom.Start) / float64(max(1, gtx.Metric.PxPerDp))
			l.slabDuration = spatial.GlideDuration(distance, tokens.MotionGlide, tokens.MotionGlideMax)
		}
		l.slabPainted = target
		if l.slabDuration > 0 {
			progress := float64(gtx.Now.Sub(l.slabStart)) / float64(l.slabDuration)
			if progress < 1 {
				l.slabPainted = spatial.GlideAt(l.slabFrom, target, max(0, progress))
				gtx.Execute(op.InvalidateCmd{})
			} else {
				l.slabDuration = 0
			}
		}
		span := l.slabPainted
		width := int(math.Round(float64(dims.Size.X) * span.Cross))
		bounds := image.Rect(0, int(math.Round(span.Start)), width, int(math.Round(span.End)))
		stack := clip.Rect(image.Rectangle{Max: dims.Size}).Push(gtx.Ops)
		lithic.FillPart(gtx, th, bounds, RowCorner(th), th.R.Select())
		stack.Pop()
	}
	l.selected = selected
	l.selectedReady = true
	l.slabVisible = visible
	l.slabPosition = l.Position
	content.Add(gtx.Ops)
	return dims
}

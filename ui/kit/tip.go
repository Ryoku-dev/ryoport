package kit

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// Tip is a tooltip for a button that comes and goes. One that is taken away
// from under the pointer never hears that the pointer left, and would come
// back still speaking.
type Tip struct {
	kit.Tooltip
	seen uint64
}

func (t *Tip) Layout(gtx layout.Context, th *theme.Theme, frame uint64, says string, w layout.Widget) layout.Dimensions {
	t.settle(frame)
	return t.Tooltip.Layout(gtx, th, says, w)
}

func (t *Tip) settle(frame uint64) {
	if t.seen+1 < frame {
		t.Tooltip = kit.Tooltip{}
	}
	t.seen = frame
}

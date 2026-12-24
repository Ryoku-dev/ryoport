package create

import (
	"image"
	"slices"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/ui/env"
)

// catalogChoices picks a release or an edition. A single one is only named.
type catalogChoices struct{ picker kit.Picker }

func (c *catalogChoices) reset(gtx layout.Context) {
	if c.picker.Open() {
		c.picker.Close(gtx)
	}
}

func (c *catalogChoices) focus(gtx layout.Context) { c.picker.Focus(gtx) }

func (c *catalogChoices) Layout(gtx layout.Context, e *env.Env, label string, values []string, selected, defaultValue string, choose func(string)) layout.Dimensions {
	if len(values) == 0 {
		return layout.Dimensions{}
	}
	if len(values) == 1 {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
			layout.Rigid(kit.Text(e.Th, e.Th.T.Detail, e.Th.R.Fg2, label)),
			layout.Rigid(kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg, editionName(values[0]))),
		)
	}
	labels := make([]string, len(values))
	for i, value := range values {
		labels[i] = editionName(value)
		if value == defaultValue {
			labels[i] += i18n.T(" (default)")
		}
	}
	index := slices.Index(values, selected)
	if i, changed := c.picker.Changed(gtx); changed && i >= 0 && i < len(values) {
		index = i
		choose(values[i])
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	c.picker.Viewport = image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Constraints.Max.Y+gtx.Dp(154))
	return c.picker.Layout(gtx, e.Th, label, labels, index)
}

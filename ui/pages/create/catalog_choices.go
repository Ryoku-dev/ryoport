package create

import (
	"image"
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

type catalogChoices struct {
	list    appkit.RowList
	rows    map[string]*catalogRow
	picker  kit.Picker
	compact bool
}

func (c *catalogChoices) reset(gtx layout.Context) {
	if c.picker.Open() {
		c.picker.Close(gtx)
	}
	c.rows = nil
	c.list.ScrollTo(0)
}

func (c *catalogChoices) focus(gtx layout.Context, selected string) {
	if c.compact {
		c.picker.Focus(gtx)
	} else if row := c.rows[selected]; row != nil {
		gtx.Execute(key.FocusCmd{Tag: &row.Clickable})
	}
}

func (c *catalogChoices) Layout(gtx layout.Context, e *env.Env, label string, values []string, selected, defaultValue string, height int, compact bool, choose func(string)) layout.Dimensions {
	if len(values) == 0 {
		return layout.Dimensions{}
	}
	if !compact && c.picker.Open() {
		c.picker.Close(gtx)
	}
	c.compact = compact
	if len(values) == 1 {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
			layout.Rigid(kit.Text(e.Th, e.Th.T.Title, e.Th.R.Fg, label)),
			layout.Rigid(kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg2, editionName(values[0]))),
		)
	}
	index := slices.Index(values, selected)
	if compact {
		labels := make([]string, len(values))
		for i, value := range values {
			labels[i] = editionName(value)
		}
		if i, changed := c.picker.Changed(gtx); changed && i >= 0 && i < len(values) {
			index = i
			choose(values[i])
		}
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(268))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		c.picker.Viewport = image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Constraints.Max.Y+gtx.Dp(154))
		return c.picker.Layout(gtx, e.Th, label, labels, index)
	}
	rowHeight := gtx.Dp(36)
	gap := gtx.Dp(tokens.SizeRowListGap)
	visible := max(1, (height-gtx.Dp(30)+gap)/(rowHeight+gap))
	if c.rows == nil {
		c.rows = make(map[string]*catalogRow)
		c.list.ScrollTo(max(0, index-visible+1))
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		layout.Rigid(kit.Text(e.Th, e.Th.T.Title, e.Th.R.Fg, label)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = min(visible, len(values))*(rowHeight+gap) - gap
			c.list.Clear = len(values) > visible
			return c.list.Layout(gtx, e.Th, len(values), index, func(gtx layout.Context, i int) layout.Dimensions {
				value := values[i]
				row := c.rows[value]
				if row == nil {
					row = new(catalogRow)
					c.rows[value] = row
				}
				if row.Clicked(gtx) && selected != value {
					choose(value)
					gtx.Execute(op.InvalidateCmd{})
				}
				gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, rowHeight))
				isSelected := selected == value
				return row.surface(gtx, e, editionName(value), isSelected, func(gtx layout.Context) layout.Dimensions {
					title, quiet := e.Th.R.Fg, e.Th.R.Fg2
					if isSelected {
						title, quiet = appkit.SelectionInks(e.Th)
					}
					return layout.Inset{Left: e.Th.Sp.S3, Right: e.Th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
							layout.Flexed(1, kit.Text(e.Th, e.Th.T.Body, title, editionName(value))),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if value == defaultValue {
									return kit.Text(e.Th, e.Th.T.Caption, quiet, "Default")(gtx)
								}
								return layout.Dimensions{}
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if isSelected {
									return appkit.Icon(e.Th, icons.Check, 18, title)(gtx)
								}
								return layout.Spacer{Width: 18}.Layout(gtx)
							}),
						)
					})
				})
			})
		}),
	)
}

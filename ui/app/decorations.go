package app

import (
	"image"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	gioapp "gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

type decorations struct {
	window   *gioapp.Window
	minimize kit.IconPlaque
	maximize kit.IconPlaque
	close    kit.IconPlaque
}

func (d *decorations) MoveArea(ops *op.Ops) {
	system.ActionInputOp(system.ActionMove).Add(ops)
}

func (d *decorations) Layout(gtx layout.Context, th *theme.Theme, mode gioapp.WindowMode) {
	macro := op.Record(gtx.Ops)
	controlsWidth := gtx.Dp(unit.Dp(108))
	controlsHeight := gtx.Dp(unit.Dp(32))
	// in the middle of a page's first line, with its tools
	at := image.Pt(gtx.Constraints.Max.X-controlsWidth-gtx.Dp(unit.Dp(6)), gtx.Dp(unit.Dp(6)))
	layoutAt(gtx, at, image.Pt(controlsWidth, controlsHeight), func(gtx layout.Context) layout.Dimensions {
		d.minimize.Small = true
		d.maximize.Small = true
		d.close.Small = true
		maximizeIcon := icons.CropSquare
		maximizeAction := system.ActionMaximize
		maximizeLabel := i18n.T("Maximize")
		if mode == gioapp.Maximized {
			maximizeIcon = icons.FilterNone
			maximizeAction = system.ActionUnmaximize
			maximizeLabel = i18n.T("Restore")
		}
		dims := (layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(unit.Dp(4))}).Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d.minimize.Kind, d.minimize.Icon, d.minimize.Description = kit.PlaqueQuiet, icons.Remove, i18n.T("Minimize")
				return d.minimize.Layout(gtx, th)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d.maximize.Kind, d.maximize.Icon, d.maximize.Description = kit.PlaqueQuiet, maximizeIcon, maximizeLabel
				return d.maximize.Layout(gtx, th)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d.close.Kind, d.close.Icon, d.close.Description = kit.PlaqueQuiet, icons.Close, i18n.T("Close")
				return d.close.Layout(gtx, th)
			}),
		)
		if d.minimize.Clicked(gtx) {
			d.window.Perform(system.ActionMinimize)
		}
		if d.maximize.Clicked(gtx) {
			d.window.Perform(maximizeAction)
		}
		if d.close.Clicked(gtx) {
			d.window.Perform(system.ActionClose)
		}
		return dims
	})
	call := macro.Stop()
	op.Defer(gtx.Ops, call)
}

func (s *shell) customDecorations() bool {
	return !s.config.Decorated && s.config.Mode != gioapp.Fullscreen
}

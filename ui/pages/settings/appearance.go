package settings

import (
	"gioui.org/layout"
	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/config"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

var (
	appearanceLabels = []string{i18n.T("Dark"), i18n.T("Light")}
	appearanceValues = []string{"dark", "light"}
	densityLabels    = []string{i18n.T("Comfortable"), i18n.T("Compact")}
	densityValues    = []string{"comfortable", "compact"}
)

// layoutAppearance offers only what the desktop does not decide. On a Ryoku
// desktop the style, the colours and reduced motion are Ryoku Settings'
// choice, so the page points there and keeps density alone.
func (v *View) layoutAppearance(gtx layout.Context, e *env.Env) layout.Dimensions {
	density := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return v.settingRow(gtx, e.Th, i18n.T("Density"), i18n.T("Compact shows more rows without changing the information."), false, e.Desktop, func(gtx layout.Context) layout.Dimensions {
			v.densityMode.Labels, v.densityMode.Selected = densityLabels, v.density
			dimensions := v.densityMode.Layout(gtx, e.Th)
			if selected, changed := v.densityMode.Changed(); changed && selected >= 0 && selected < len(densityValues) {
				v.density = selected
				value := densityValues[selected]
				e.Ops.UpdateSettings(func(settings *config.Settings) { settings.Appearance.Density = value })
			}
			return dimensions
		})
	})
	if e.Desktop {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.settingRow(gtx, e.Th, i18n.T("Style and colours"), i18n.T("Ryoport wears the ones you chose for all of Ryoku."), true, false, func(gtx layout.Context) layout.Dimensions {
					v.openStyle.Small, v.openStyle.Kind, v.openStyle.Icon, v.openStyle.Label = true, kit.PlaqueTonal, icons.Tune, i18n.T("Change")
					return v.openStyle.Layout(gtx, e.Th)
				})
			}),
			density,
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.settingRow(gtx, e.Th, i18n.T("Colour"), i18n.T("Dark or light stone."), true, false, func(gtx layout.Context) layout.Dimensions {
				v.modeChoice.Labels, v.modeChoice.Selected = appearanceLabels, v.mode
				dimensions := v.modeChoice.Layout(gtx, e.Th)
				if selected, changed := v.modeChoice.Changed(); changed && selected >= 0 && selected < len(appearanceValues) {
					v.mode = selected
					value := appearanceValues[selected]
					e.Ops.UpdateSettings(func(settings *config.Settings) { settings.Appearance.Mode = value })
				}
				return dimensions
			})
		}),
		density,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.settingRow(gtx, e.Th, i18n.T("Reduce motion"), i18n.T("Changes place instantly instead of moving between states."), false, true, func(gtx layout.Context) layout.Dimensions {
				before := v.reduce.Value
				dimensions := v.reduce.Layout(gtx, e.Th)
				if v.reduce.Value != before {
					value := v.reduce.Value
					e.Ops.UpdateSettings(func(settings *config.Settings) { settings.Appearance.ReduceMotion = value })
				}
				return dimensions
			})
		}),
	)
}

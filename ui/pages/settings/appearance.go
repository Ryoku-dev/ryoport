package settings

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoport/internal/config"
	"github.com/ryoku-dev/ryoport/ui/env"
)

var (
	appearanceLabels = []string{"Dark", "Light"}
	appearanceValues = []string{"dark", "light"}
	densityLabels    = []string{"Comfortable", "Compact"}
	densityValues    = []string{"comfortable", "compact"}
)

// layoutAppearance offers only what the desktop does not decide. On a Ryoku
// desktop the style, the colours and reduced motion are Ryoku Settings'
// choice, so the page points there and keeps density alone.
func (v *View) layoutAppearance(gtx layout.Context, e *env.Env) layout.Dimensions {
	density := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return v.settingRow(gtx, e.Th, "Density", "Compact shows more rows without changing the information.", false, e.Desktop, func(gtx layout.Context) layout.Dimensions {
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
				return v.settingRow(gtx, e.Th, "Style and colours", "Ryoport wears the style, colours and motion set in Ryoku Settings › Appearance.", true, false, nil)
			}),
			density,
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.settingRow(gtx, e.Th, "Colour", "Dark or light stone.", true, false, func(gtx layout.Context) layout.Dimensions {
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
			return v.settingRow(gtx, e.Th, "Reduce motion", "Changes place instantly instead of moving between states.", false, true, func(gtx layout.Context) layout.Dimensions {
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

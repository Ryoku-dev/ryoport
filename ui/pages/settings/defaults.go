package settings

import (
	"slices"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/config"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

var (
	displayLabels = []string{"Window", "SPICE", "Headless"}
	displayValues = []string{"window", "spice", "headless"}
)

func (v *View) layoutDefaults(gtx layout.Context, e *env.Env) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.settingRow(gtx, e.Th, "Processor", "The starting number of virtual CPU cores.", true, false, func(gtx layout.Context) layout.Dimensions {
				v.cores.Unit = "cores"
				dimensions := v.cores.Layout(gtx, e.Th)
				if v.cores.Changed() {
					value := v.cores.Value
					e.Ops.UpdateSettings(func(settings *config.Settings) { settings.Defaults.Cores = value })
				}
				return dimensions
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.settingRow(gtx, e.Th, "Memory", "Guest memory, separate from storage.", false, false, func(gtx layout.Context) layout.Dimensions {
				v.ram.Unit = "GB"
				dimensions := v.ram.Layout(gtx, e.Th)
				if v.ram.Changed() {
					value := v.ram.Value
					e.Ops.UpdateSettings(func(settings *config.Settings) { settings.Defaults.RAMGB = value })
				}
				return dimensions
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.settingRow(gtx, e.Th, "Disk", "The initial virtual disk size.", false, false, func(gtx layout.Context) layout.Dimensions {
				v.disk.Unit = "GB"
				dimensions := v.disk.Layout(gtx, e.Th)
				if v.disk.Changed() {
					value := v.disk.Value
					e.Ops.UpdateSettings(func(settings *config.Settings) { settings.Defaults.DiskGB = value })
				}
				return dimensions
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.settingRow(gtx, e.Th, "Display", "How a newly made machine opens by default.", false, true, func(gtx layout.Context) layout.Dimensions {
				return v.displayPick.Layout(gtx, e.Th, "", displayLabels, v.display)
			})
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			tools := func(gtx layout.Context) layout.Dimensions { return v.layoutTools(gtx, e) }
			if e.Th.Spec().Look.Layer {
				return common.OnCard(e.Th, tools)(gtx)
			}
			return tools(gtx)
		}),
	)
}

func (v *View) layoutTools(gtx layout.Context, e *env.Env) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.Text(e.Th, e.Th.T.Row, e.Th.R.Fg, "Tools in cloud machines")),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						if len(e.Snap.Catalog.ToolSets) == 0 {
							if !e.Snap.Loaded[store.SourceCatalog] {
								return wrapText(gtx, e.Th, e.Th.T.Caption, e.Th.R.Fg3, "Tool choices appear after the machine catalogue loads.")
							}
							return layout.Dimensions{}
						}
						return appkit.Columns(gtx, 180, 8, len(e.Snap.Catalog.ToolSets), func(gtx layout.Context, index int) layout.Dimensions {
							tool := e.Snap.Catalog.ToolSets[index]
							toggle := v.toolToggle(tool.ID, slices.Contains(e.Snap.Settings.Defaults.Tools, tool.ID))
							before := toggle.Value
							label := tool.Label
							if tool.Heavy {
								label += " (large)"
							}
							toggle.Label = label
							dimensions := toggle.Layout(gtx, e.Th)
							if toggle.Value != before {
								id, on := tool.ID, toggle.Value
								e.Ops.UpdateSettings(func(settings *config.Settings) {
									settings.Defaults.Tools = withTool(settings.Defaults.Tools, id, on)
								})
							}
							return dimensions
						})
					})
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 13}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						v.extra.Label, v.extra.Placeholder, v.extra.Help, v.extra.Error = "Extra packages", "package names separated by spaces", "Added to cloud machines after the selected tool sets.", ""
						return v.extra.Layout(gtx, e.Th)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if v.extra.Text() == v.extraSaved {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: 13}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return sectionAction(gtx, e.Th, func(gtx layout.Context) layout.Dimensions {
								v.savePackages.Small = true
								v.savePackages.Kind, v.savePackages.Icon, v.savePackages.Label = kit.PlaqueTonal, icons.Save, "Save packages"
								return v.savePackages.Layout(gtx, e.Th)
							})
						})
					}),
				)
			})
		}),
	)
}

func (v *View) toolToggle(id string, initial bool) *kit.Toggle {
	toggle := v.tools[id]
	if toggle == nil {
		toggle = new(kit.Toggle)
		toggle.Value = initial
		v.tools[id] = toggle
	}
	return toggle
}

func withTool(tools []string, id string, on bool) []string {
	result := make([]string, 0, len(tools)+1)
	for _, tool := range tools {
		if tool != id {
			result = append(result, tool)
		}
	}
	if on {
		result = append(result, id)
	}
	return result
}

package settings

import (
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/config"
	"github.com/ryoku-dev/ryoport/internal/update"
	"github.com/ryoku-dev/ryoport/internal/version"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

type updateState struct {
	Title  string
	Detail string
}

func updateStateWords(info update.Info) updateState {
	current := strings.TrimPrefix(info.Current, "v")
	if current == "" {
		current = version.Version
	}
	latest := strings.TrimPrefix(info.Latest, "v")
	if info.RestartPending {
		if latest == "" {
			latest = current
		}
		return updateState{Title: i18n.T("Restart to finish"), Detail: i18n.Tf("Ryoport %s is installed and will be used after the restart.", latest)}
	}
	if info.Available {
		title := i18n.Tf("Ryoport %s is available", latest)
		if latest == "" {
			title = i18n.T("An update is available")
		}
		if info.CanInstall {
			return updateState{Title: title, Detail: i18n.Tf("You have Ryoport %s. The update can be installed here.", current)}
		}
		reason := strings.TrimSpace(info.Reason)
		switch info.Install {
		case update.InstallDistro:
			if reason == "" {
				reason = i18n.T("Use your distribution's package manager to update Ryoport.")
			}
			return updateState{Title: title, Detail: i18n.Tf("Installed by your distribution. %s", reason)}
		case update.InstallSource:
			if reason == "" {
				reason = i18n.T("Pull the latest source and rebuild Ryoport.")
			}
			return updateState{Title: title, Detail: i18n.Tf("Installed from source. %s", reason)}
		default:
			if reason == "" {
				reason = i18n.T("This installation cannot update itself.")
			}
			return updateState{Title: title, Detail: reason}
		}
	}
	if latest != "" && info.Unreleased {
		return updateState{Title: i18n.Tf("Ryoport %s is the latest release", latest), Detail: i18n.T("This build carries no release version, so Ryoport cannot compare it.")}
	}
	if latest != "" {
		return updateState{Title: i18n.T("Ryoport is up to date"), Detail: i18n.Tf("You have Ryoport %s.", current)}
	}
	return updateState{Title: "Ryoport " + current, Detail: i18n.T("Check for a newer release when you are ready.")}
}

func (v *View) layoutUpdates(gtx layout.Context, e *env.Env) layout.Dimensions {
	state := updateStateWords(e.Snap.Update)
	buttons := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(8)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				v.checkUpdate.Small = true
				v.checkUpdate.Kind, v.checkUpdate.Icon, v.checkUpdate.Label = kit.PlaqueGold, icons.Refresh, i18n.T("Check now")
				return v.checkUpdate.Layout(gtx, e.Th)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !e.Snap.Update.Available || !e.Snap.Update.CanInstall || e.Snap.Update.RestartPending {
					return layout.Dimensions{}
				}
				v.applyUpdate.Small = true
				v.applyUpdate.Kind, v.applyUpdate.Icon, v.applyUpdate.Label = kit.PlaqueGold, icons.Download, i18n.T("Install the update")
				return v.applyUpdate.Layout(gtx, e.Th)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !e.Snap.Update.RestartPending {
					return layout.Dimensions{}
				}
				v.relaunch.Small = true
				v.relaunch.Kind, v.relaunch.Icon, v.relaunch.Label = kit.PlaqueTonal, icons.RestartAlt, i18n.T("Restart Ryoport")
				return v.relaunch.Layout(gtx, e.Th)
			}),
		)
	}
	daily := func(gtx layout.Context) layout.Dimensions {
		return v.settingRow(gtx, e.Th, i18n.T("Check daily"), i18n.T("Checks release metadata in the background while Ryoport is open."), false, true, func(gtx layout.Context) layout.Dimensions {
			before := v.daily.Value
			v.daily.Label = i18n.T("Check daily")
			dimensions := v.daily.Layout(gtx, e.Th)
			if v.daily.Value != before {
				value := v.daily.Value
				e.Ops.UpdateSettings(func(settings *config.Settings) { settings.Updates.Check = value })
			}
			return dimensions
		})
	}
	// Lithic sets the buttons under the words they act on; elsewhere the two
	// rows are one group with the buttons below it
	second, third := buttons, daily
	if e.Th.Spec().Look.Layer {
		second, third = daily, buttons
	}
	gap := layout.Inset{Top: 13}
	under := gap
	if e.Th.Spec().Look.Layer {
		under = layout.Inset{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.settingRow(gtx, e.Th, state.Title, state.Detail, true, false, nil)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return under.Layout(gtx, second) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return gap.Layout(gtx, third) }),
	)
}

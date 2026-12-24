package common

import (
	"gioui.org/widget"
	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

// FixAction is the label and icon of the plaque that fixes an alert, empty
// when the alert has no fix of its own.
func FixAction(fix model.Fix) (string, *widget.Icon) {
	switch fix {
	case model.FixSavePassword:
		return i18n.T("Enter password"), icons.Key
	case model.FixDeployKey:
		return i18n.T("Deploy a key"), icons.VpnKey
	case model.FixInstallEngine:
		return i18n.T("Install the engine"), icons.InstallDesktop
	case model.FixEnableKVM:
		return i18n.T("Review engine"), icons.DeveloperBoard
	case model.FixOpenHubGPU:
		return i18n.T("GPU settings"), icons.Hub
	case model.FixOpenSettings:
		return i18n.T("Open settings"), icons.Settings
	case model.FixStartContainers:
		return i18n.T("Start the engine"), icons.PlayArrow
	case model.FixTakeControl:
		return i18n.T("Take control"), icons.Person
	case model.FixGiveBack:
		return i18n.T("Give back"), icons.SmartToy
	case model.FixJoinDockerGroup:
		return i18n.T("Grant access"), icons.Key
	}
	return "", nil
}

// ApplyFix runs the fix an alert offers, wherever the alert is shown.
func ApplyFix(e *env.Env, alert model.Alert) {
	switch alert.Fix {
	case model.FixSavePassword:
		e.Nav.AskPassword(alert.Target)
	case model.FixDeployKey:
		e.Nav.Select(alert.Target)
		e.Nav.SetTab(model.KindServer, "Access")
	case model.FixInstallEngine:
		e.Ops.InstallEngine()
	case model.FixOpenHubGPU:
		e.Ops.OpenHubGPU()
	case model.FixEnableKVM, model.FixOpenSettings:
		e.Nav.Go(store.PageSettings)
	case model.FixStartContainers:
		e.Ops.StartContainerEngine()
	case model.FixTakeControl:
		e.Ops.TakeControl(alert.Target.Key())
	case model.FixGiveBack:
		e.Ops.GiveControlBack(alert.Target.Key())
	case model.FixJoinDockerGroup:
		e.Ops.GrantContainerAccess()
	}
}

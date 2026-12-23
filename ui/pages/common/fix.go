package common

import (
	"gioui.org/widget"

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
		return "Enter password", icons.Key
	case model.FixDeployKey:
		return "Deploy a key", icons.VpnKey
	case model.FixInstallEngine:
		return "Install the engine", icons.InstallDesktop
	case model.FixEnableKVM:
		return "Review engine", icons.DeveloperBoard
	case model.FixOpenHubGPU:
		return "GPU settings", icons.Hub
	case model.FixOpenSettings:
		return "Open settings", icons.Settings
	case model.FixStartContainers:
		return "Start the engine", icons.PlayArrow
	case model.FixTakeControl:
		return "Take control", icons.Person
	case model.FixGiveBack:
		return "Give back", icons.SmartToy
	case model.FixJoinDockerGroup:
		return "Grant access", icons.Key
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

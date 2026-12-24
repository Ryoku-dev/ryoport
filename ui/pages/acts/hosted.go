package acts

import (
	"github.com/ryoku-dev/ryoport/internal/i18n"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

// hosted is what can be done to something a server runs.
func hosted(e *env.Env, r model.Resource) []env.Act {
	h, ok := e.Snap.Hosted(r.ID)
	if !ok {
		return nil
	}
	settling := ""
	if r.State.Tone() == model.ToneBusy {
		settling = i18n.T("wait until it has settled")
	}
	where := i18n.Tf("%s on %s", r.Name, h.Alias)
	do := func(action string) func() { return func() { e.Ops.HostedAction(r.ID, action) } }
	terminal := func(id, label, key, command string, place env.Place) []env.Act {
		if _, err := h.Command(command); err != nil {
			return nil
		}
		return []env.Act{{ID: id, Label: label, Icon: icons.Terminal, Key: key, Place: place, Group: groupUse, Why: settling, Run: func() { e.Ops.OpenHosted(r.ID, command) }}}
	}
	var acts []env.Act
	if h.Up() {
		label, place := i18n.T("Terminal"), env.AsMain
		if h.Engine == remote.Libvirt {
			acts = append(acts, env.Act{ID: "open", Label: i18n.T("Open"), Icon: icons.DesktopWindows, Key: "O", Place: env.AsMain, Group: groupUse, Why: settling, Run: func() { e.Ops.OpenHosted(r.ID, "screen") }})
			place = env.AsButton
		}
		if r.Kind == model.KindHostedMachine {
			label = i18n.T("Console")
		}
		acts = append(acts, terminal("terminal", label, "T", "shell", place)...)
	} else {
		acts = append(acts, env.Act{ID: "start", Label: i18n.T("Start"), Icon: icons.PlayArrow, Key: "S", Place: env.AsMain, Group: groupPower, Why: settling, Run: do("start")})
	}
	if _, err := h.Command("logs"); err == nil {
		acts = append(acts, env.Act{ID: "logs", Label: i18n.T("Logs"), Icon: icons.Description, Key: "L", Group: groupUse, Run: func() { e.Nav.Select(r.ID) }})
		acts = append(acts, terminal("terminal-logs", i18n.T("Follow the log in a terminal"), "", "follow", env.InMenu)...)
	}
	if h.Up() {
		stop := i18n.T("Stop")
		if r.Kind == model.KindHostedMachine {
			stop = i18n.T("Shut down")
		}
		acts = append(acts,
			env.Act{ID: "restart", Label: i18n.T("Restart"), Icon: icons.RestartAlt, Key: "R", Place: env.AsButton, Group: groupPower, Why: settling, Ask: i18n.Tf("Restart %s?", where), Run: do("restart")},
			env.Act{ID: "stop", Label: stop, Icon: icons.Stop, Key: "S", Place: env.AsButton, Group: groupPower, Why: settling, Ask: stop + " " + where + "?", Run: do("stop")},
		)
	}
	return append(acts, env.Act{ID: "server", Label: i18n.Tf("Show %s", h.Alias), Icon: icons.Dns, Group: groupPlace, Run: func() { e.Nav.Select(model.NewID(model.KindServer, h.Alias)) }})
}

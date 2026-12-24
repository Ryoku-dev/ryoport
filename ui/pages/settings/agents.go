package settings

import (
	"gioui.org/layout"
	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

// agentSetups is how an agent gets Ryoport's tools, once on this computer.
var agentSetups = [...]struct{ agent, line string }{
	{"Claude Code", "claude mcp add --scope user ryoport -- ryoport mcp"},
	{"Codex", "codex mcp add ryoport -- ryoport mcp"},
	{i18n.T("Any other agent"), `{"mcpServers": {"ryoport": {"command": "ryoport", "args": ["mcp"]}}}`},
}

func (v *View) layoutAgents(gtx layout.Context, e *env.Env) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return wrapText(gtx, e.Th, e.Th.T.Body, e.Th.R.Fg2, i18n.T("Ryoport notices an agent that drives a machine. You can watch it, take control and give it back. With these tools it also knows when to wait and can ask you for help."))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return column(gtx, len(agentSetups), 0, func(gtx layout.Context, i int) layout.Dimensions {
				setup, button := agentSetups[i], &v.copyAgent[i]
				if button.Clicked(gtx) {
					e.Nav.Copy(i18n.Tf("the line for %s", setup.agent), setup.line)
				}
				return v.settingRow(gtx, e.Th, setup.agent, setup.line, i == 0, i == len(agentSetups)-1, func(gtx layout.Context) layout.Dimensions {
					button.Small, button.Kind, button.Icon, button.Description = true, kit.PlaqueQuiet, icons.ContentCopy, i18n.Tf("Copy the line for %s", setup.agent)
					return button.Layout(gtx, e.Th)
				})
			})
		}),
	)
}

package server

import (
	"strings"
	"time"

	"gioui.org/layout"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type tunnelsTab struct {
	close []kit.Plaque
	spec  kit.TextField
	open  kit.Plaque
	rows  common.Group
}

func (t *tunnelsTab) Layout(gtx layout.Context, e *env.Env, server *store.Server) layout.Dimensions {
	if len(t.close) < len(server.Tunnels) {
		t.close = append(t.close, make([]kit.Plaque, len(server.Tunnels)-len(t.close))...)
	}
	rows := make([]common.Row, len(server.Tunnels))
	for i, tunnel := range server.Tunnels {
		if t.close[i].Clicked(gtx) {
			e.Ops.CloseTunnel(tunnel.ID)
		}
		opened := "Open"
		if tunnel.Opened > 0 {
			opened = "Opened " + format.Ago(time.Unix(tunnel.Opened, 0), e.Now)
		}
		rows[i] = tunnelRow(e, displayWord(tunnel.Kind), tunnel.Spec, opened, func(gtx layout.Context) layout.Dimensions {
			t.close[i].Kind, t.close[i].Icon, t.close[i].Label = kit.PlaqueLine, icons.Close, "Close"
			return t.close[i].Layout(gtx, e.Th)
		})
	}
	children := make([]layout.FlexChild, 0, 6)
	children = append(children, layout.Rigid(common.SectionTitle(e.Th, "Open tunnels", nil)))
	if len(server.Tunnels) == 0 {
		children = append(children, layout.Rigid(common.Quiet(e.Th, e.Th.T.Body, "No tunnels are open.")))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.rows.Layout(gtx, e.Th, rows...) }))

	value := strings.TrimSpace(t.spec.Text())
	errText := ""
	if value != "" {
		errText = validateTunnelSpec(value)
	}
	if value != "" && errText == "" && t.open.Clicked(gtx) {
		e.Ops.OpenTunnel(server.Alias, value)
		t.spec.SetText("")
		value = ""
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: e.Th.Sp.S5}.Layout(gtx, common.SectionTitle(e.Th, "Open a tunnel", nil))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			t.spec.Mono = true
			return cappedField(gtx, func(gtx layout.Context) layout.Dimensions {
				t.spec.Label, t.spec.Placeholder, t.spec.Help, t.spec.Error = "Tunnel", "L:8080:127.0.0.1:80", "Local L:port:host:port, remote R:port:host:port, or dynamic D:port.", errText
				return t.spec.Layout(gtx, e.Th)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if value == "" || errText != "" {
							gtx = gtx.Disabled()
						}
						t.open.Kind, t.open.Icon, t.open.Label = kit.PlaqueGold, icons.Link, "Open"
						return t.open.Layout(gtx, e.Th)
					}),
				)
			})
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func tunnelRow(e *env.Env, kind, spec, opened string, action layout.Widget) common.Row {
	return common.Row{Title: spec, Detail: kind + ", " + strings.ToLower(opened[:1]) + opened[1:], Control: action, Ruled: func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: e.Th.Sp.S2, Bottom: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg, kind)),
						layout.Rigid(kit.Text(e.Th, e.Th.T.Mono, e.Th.R.Fg2, spec)),
						layout.Rigid(kit.Text(e.Th, e.Th.T.Caption, e.Th.R.Fg3, opened)),
					)
				}),
				layout.Rigid(action),
			)
		})
	}}
}

func validateTunnelSpec(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "Enter a tunnel."
	}
	if _, _, err := remote.ParseTunnelSpec(value); err != nil {
		return "Use L:port:host:port, R:port:host:port, or D:port."
	}
	return ""
}

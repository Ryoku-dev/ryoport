package server

import (
	"strings"

	"gioui.org/layout"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type accessTab struct {
	password kit.TextField
	set      kit.Plaque
	clear    kit.Plaque
	deploy   []kit.Plaque
	keyName  kit.TextField
	makeKey  kit.Plaque
	keys     common.Group
}

func (a *accessTab) Layout(gtx layout.Context, e *env.Env, server *store.Server) layout.Dimensions {
	auth := "SSH key or agent"
	if server.Auth == "password" {
		auth = "Password"
	}
	lastReachable := "Not yet"
	if server.Reach != nil && server.Reach.Up {
		lastReachable = "Just now"
	}
	facts := []kit.Fact{
		{Label: "Address", Value: server.HostName, Mono: true},
		{Label: "Port", Value: formatInt(server.Port), Mono: true},
		{Label: "User", Value: server.User},
		{Label: "Identity file", Value: server.IdentityFile, Mono: true},
		{Label: "Proxy jump", Value: server.ProxyJump, Mono: true},
		{Label: "Authentication", Value: auth},
		{Label: "Last reachable", Value: lastReachable},
	}
	if e.Snap.Host.Keyring {
		if a.set.Clicked(gtx) {
			password := a.password.Text()
			if strings.TrimSpace(password) != "" {
				e.Ops.SetPassword(server.Alias, password)
				a.password.SetText("")
			}
		}
		if a.clear.Clicked(gtx) {
			e.Ops.ClearPassword(server.Alias)
			a.password.SetText("")
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(common.SectionTitle(e.Th, "What Ryoport knows", nil)),
		layout.Rigid(common.Facts(e.Th, facts)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if server.Probe != nil && !server.Probe.NeedAuth {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: e.Th.Sp.S3}.Layout(gtx,
				common.Quiet(e.Th, e.Th.T.Caption, "Nothing else is probed until Ryoport can sign in."))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: e.Th.Sp.S5}.Layout(gtx, common.SectionTitle(e.Th, "Password", nil))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !e.Snap.Host.Keyring {
				return kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg2, "Saving a password needs secret-tool from libsecret.")(gtx)
			}
			return cappedField(gtx, func(gtx layout.Context) layout.Dimensions {
				a.password.Secret = true
				a.password.Label, a.password.Placeholder, a.password.Help, a.password.Error = "Password", "New password", "Saved in your keyring, never on a command line.", ""
				return a.password.Layout(gtx, e.Th)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !e.Snap.Host.Keyring {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						setGTX := gtx
						if strings.TrimSpace(a.password.Text()) == "" {
							setGTX = gtx.Disabled()
						}
						a.set.Kind, a.set.Icon, a.set.Label = kit.PlaqueGold, icons.Save, "Set password"
						return a.set.Layout(setGTX, e.Th)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						a.clear.Kind, a.clear.Icon, a.clear.Label = kit.PlaqueLine, icons.Close, "Clear password"
						return a.clear.Layout(gtx, e.Th)
					}),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: e.Th.Sp.S5}.Layout(gtx, common.SectionTitle(e.Th, "SSH keys", nil))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.layoutKeys(gtx, e, server.Alias)
		}),
	)
}

func (a *accessTab) layoutKeys(gtx layout.Context, e *env.Env, alias string) layout.Dimensions {
	if len(a.deploy) < len(e.Snap.Keys.Files) {
		a.deploy = append(a.deploy, make([]kit.Plaque, len(e.Snap.Keys.Files)-len(a.deploy))...)
	}
	rows := make([]common.Row, 0, len(e.Snap.Keys.Agent)+len(e.Snap.Keys.Files))
	for _, key := range e.Snap.Keys.Agent {
		label := key.Comment
		if label == "" {
			label = key.Type + " agent key"
		}
		rows = append(rows, keyRow(e, label, key.Fingerprint, nil))
	}
	for i, key := range e.Snap.Keys.Files {
		if a.deploy[i].Clicked(gtx) {
			e.Ops.DeployKey(alias, key.Path)
		}
		rows = append(rows, keyRow(e, key.Path, key.Fingerprint, func(gtx layout.Context) layout.Dimensions {
			a.deploy[i].Kind, a.deploy[i].Icon, a.deploy[i].Label = kit.PlaqueLine, icons.Upload, "Deploy"
			return a.deploy[i].Layout(gtx, e.Th)
		}))
	}
	children := make([]layout.FlexChild, 0, 3)
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.keys.Layout(gtx, e.Th, rows...) }))
	if len(e.Snap.Keys.Agent) == 0 && len(e.Snap.Keys.Files) == 0 {
		children = append(children, layout.Rigid(common.Quiet(e.Th, e.Th.T.Body, "No SSH keys found.")))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: e.Th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if a.makeKey.Clicked(gtx) {
				name := strings.TrimSpace(a.keyName.Text())
				if name == "" {
					name = "ryoport"
				}
				e.Ops.Keygen(name, "ed25519")
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.End, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return cappedField(gtx, func(gtx layout.Context) layout.Dimensions {
						a.keyName.Label, a.keyName.Placeholder, a.keyName.Help, a.keyName.Error = "New key name", "ryoport", "Makes an Ed25519 key in your SSH folder.", ""
						return a.keyName.Layout(gtx, e.Th)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					a.makeKey.Kind, a.makeKey.Icon, a.makeKey.Label = kit.PlaqueGold, icons.Key, "Make a key"
					return a.makeKey.Layout(gtx, e.Th)
				}),
			)
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func keyRow(e *env.Env, label, fingerprint string, action layout.Widget) common.Row {
	return common.Row{Title: label, Detail: fingerprint, Control: action, Ruled: func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: e.Th.Sp.S2, Bottom: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg, label)),
					layout.Rigid(kit.Text(e.Th, e.Th.T.MonoSm, e.Th.R.Fg3, fingerprint)),
				)
			})}
			if action != nil {
				children = append(children, layout.Rigid(action))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx, children...)
		})
	}}
}

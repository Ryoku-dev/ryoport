package server

import (
	"strings"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// accessTab is how one gets into the server: the password kept for it, the
// keys it can be given, and what it is known by.
type accessTab struct {
	password            kit.TextField
	save, forget, reset kit.Plaque
	deploy              map[string]*kit.Plaque
	keyName             kit.TextField
	makeKey             kit.Plaque
	ways, keys          common.Group
}

func (a *accessTab) Layout(gtx layout.Context, e *env.Env, server *store.Server) layout.Dimensions {
	th := e.Th
	return common.Stack(gtx, th.Sp.S5,
		common.Section(th, "Signing in", func(gtx layout.Context) layout.Dimensions { return a.layoutWays(gtx, e, server) }),
		common.Section(th, "Your keys", func(gtx layout.Context) layout.Dimensions { return a.layoutKeys(gtx, e, server.Alias) }),
	)
}

func (a *accessTab) layoutWays(gtx layout.Context, e *env.Env, server *store.Server) layout.Dimensions {
	th, alias := e.Th, server.Alias
	kept := server.Auth == "password"
	if submit := consumeDraftSubmit(gtx, &a.password); (a.save.Clicked(gtx) || submit) && strings.TrimSpace(a.password.Text()) != "" {
		e.Ops.SetPassword(alias, a.password.Text())
		a.password.SetText("")
	}
	if a.forget.Clicked(gtx) {
		e.Ops.ClearPassword(alias)
	}
	if a.reset.Clicked(gtx) {
		acts.Run(e, model.NewID(model.KindServer, alias), "hostkey")
	}
	button := func(b *kit.Plaque, label string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			b.Small, b.Kind, b.Label = true, kit.PlaqueTonal, label
			return b.Layout(gtx, th)
		}
	}
	key := "SSH picks one, or your agent has it"
	if server.IdentityFile != "" {
		key = server.IdentityFile
	}
	rows := []common.Row{{Title: "Key", Detail: key}}
	password := common.Row{Title: "Password", Detail: "None kept. A key is safer.", Wide: true}
	switch {
	case !e.Snap.Host.Keyring:
		password.Detail = "Keeping one needs secret-tool, from libsecret."
	case kept:
		password.Detail = "Kept in your keyring, never on a command line."
		password.Control = button(&a.forget, "Forget it")
	default:
		password.Control = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(200))
					a.password.Secret, a.password.Placeholder = true, "Password"
					return a.password.Layout(gtx, th)
				}),
				layout.Rigid(button(&a.save, "Keep")),
			)
		}
	}
	rows = append(rows, password, common.Row{
		Title: "Host key", Detail: "Known from the first connection. Forget it only when the server was reinstalled.", Control: button(&a.reset, "Forget…"),
	})
	return a.ways.Layout(gtx, th, rows...)
}

func (a *accessTab) layoutKeys(gtx layout.Context, e *env.Env, alias string) layout.Dimensions {
	th := e.Th
	if a.deploy == nil {
		a.deploy = make(map[string]*kit.Plaque)
	}
	submit := consumeDraftSubmit(gtx, &a.keyName)
	if a.makeKey.Clicked(gtx) || submit {
		name := strings.TrimSpace(a.keyName.Text())
		if name == "" {
			name = "ryoport"
		}
		e.Ops.Keygen(name, "ed25519")
		a.keyName.SetText("")
	}
	var rows []common.Row
	for _, key := range e.Snap.Keys.Files {
		b := a.deploy[key.Path]
		if b == nil {
			b = new(kit.Plaque)
			a.deploy[key.Path] = b
		}
		if b.Clicked(gtx) {
			e.Ops.DeployKey(alias, key.Path)
		}
		rows = append(rows, common.Row{Title: key.Path, Detail: key.Fingerprint, Wide: true, Control: func(gtx layout.Context) layout.Dimensions {
			b.Small, b.Kind, b.Icon, b.Label = true, kit.PlaqueTonal, icons.Upload, "Put on "+alias
			return b.Layout(gtx, th)
		}})
	}
	for _, key := range e.Snap.Keys.Agent {
		label := key.Comment
		if label == "" {
			label = key.Type + " key"
		}
		rows = append(rows, common.Row{Title: label, Detail: "In your agent, " + key.Fingerprint})
	}
	rows = append(rows, common.Row{Title: "Make a new key", Detail: "An Ed25519 key in ~/.ssh.", Wide: true, Control: func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(200))
				a.keyName.Placeholder = "ryoport"
				return a.keyName.Layout(gtx, th)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				a.makeKey.Small, a.makeKey.Kind, a.makeKey.Label = true, kit.PlaqueTonal, "Make"
				return a.makeKey.Layout(gtx, th)
			}),
		)
	}})
	return a.keys.Layout(gtx, th, rows...)
}

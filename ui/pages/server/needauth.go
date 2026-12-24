package server

import (
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/key"
	"gioui.org/layout"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type authView struct {
	password kit.TextField
	signIn   kit.Plaque
	useKey   kit.Plaque
	// asked is the server the field was last shown for.
	asked string
	// tried is what was known of the server when a password was sent to it, at sent.
	tried *remote.Probe
	sent  time.Time
}

func (a *authView) Layout(gtx layout.Context, e *env.Env, server *store.Server) layout.Dimensions {
	if server == nil {
		return layout.Dimensions{}
	}
	focusPassword := e.Nav.TakeFocusPassword() || a.asked != server.Alias
	a.asked = server.Alias
	if !e.Snap.Host.Keyring {
		return a.layoutWithoutKeyring(gtx, e)
	}
	if focusPassword {
		gtx.Execute(key.FocusCmd{Tag: &a.password.Editor})
	}
	user := server.User
	if user == "" {
		user = "user"
	}
	host := server.HostName
	if host == "" {
		host = server.Alias
	}
	// until it has been asked again, or for as long as that may take
	a.signIn.Busy = server.Probe == a.tried && e.Now.Sub(a.sent) < 15*time.Second && a.password.Text() == ""
	label := i18n.Tf("Password for %s@%s", user, host)
	if entered := consumeDraftSubmit(gtx, &a.password); a.signIn.Clicked(gtx) || entered {
		password := a.password.Text()
		if strings.TrimSpace(password) != "" {
			e.Ops.SetPassword(server.Alias, password)
			a.tried, a.sent = server.Probe, e.Now
			a.password.SetText("")
		}
	}
	if a.useKey.Clicked(gtx) {
		e.Nav.SetTab(model.KindServer, "Access")
	}
	return common.OnCard(e.Th, func(gtx layout.Context) layout.Dimensions {
		return a.layoutForm(gtx, e, label)
	})(gtx)
}

func (a *authView) layoutForm(gtx layout.Context, e *env.Env, label string) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return cappedField(gtx, func(gtx layout.Context) layout.Dimensions {
				a.password.Secret = true
				a.password.Label, a.password.Placeholder, a.password.Help, a.password.Error = label, i18n.T("Password"), i18n.T("Saved in your keyring, never on a command line."), ""
				return a.password.Layout(gtx, e.Th)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					signGTX := gtx
					if strings.TrimSpace(a.password.Text()) == "" && !a.signIn.Busy {
						signGTX = gtx.Disabled()
					}
					a.signIn.Kind, a.signIn.Icon, a.signIn.Label = kit.PlaqueGold, icons.Key, i18n.T("Sign in")
					if a.signIn.Busy {
						a.signIn.Label = i18n.T("Signing in")
					}
					return a.signIn.Layout(signGTX, e.Th)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					a.useKey.Kind, a.useKey.Icon, a.useKey.Label = kit.PlaqueTonal, icons.VpnKey, i18n.T("Use a key instead")
					return a.useKey.Layout(gtx, e.Th)
				}),
			)
		}),
	)
}

func (a *authView) layoutWithoutKeyring(gtx layout.Context, e *env.Env) layout.Dimensions {
	if a.useKey.Clicked(gtx) {
		e.Nav.SetTab(model.KindServer, "Access")
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
		layout.Rigid(kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg2, i18n.T("Saving a password needs secret-tool from libsecret."))),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					a.useKey.Kind, a.useKey.Icon, a.useKey.Label = kit.PlaqueTonal, icons.VpnKey, i18n.T("Use a key instead")
					return a.useKey.Layout(gtx, e.Th)
				}),
			)
		}),
	)
}

package container

import (
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// environmentTab lists what a container was given, with what looks like a
// secret covered until it is asked for.
type environmentTab struct {
	asked string
	rows  common.Group
	vars  []variable
}

type variable struct {
	copy, eye kit.IconPlaque
	open      bool
}

func (t *environmentTab) Layout(gtx layout.Context, e *env.Env, name string, c *store.Container) layout.Dimensions {
	th := e.Th
	if t.asked != c.ID {
		t.asked = c.ID
		e.Ops.RevealContainerEnv(name)
	}
	if c.EnvCount == 0 {
		return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, i18n.T("It sets no environment variables."))
	}
	if len(c.Env) == 0 {
		return kit.Skeleton{Active: true, Rows: min(c.EnvCount, 6)}.Layout(gtx, th)
	}
	if len(t.vars) < len(c.Env) {
		t.vars = make([]variable, len(c.Env))
	}
	rows := make([]common.Row, len(c.Env))
	for i, line := range c.Env {
		key, value, _ := strings.Cut(line, "=")
		v, secret := &t.vars[i], secretVariable(key, value)
		if v.copy.Clicked(gtx) {
			e.Nav.Copy(key, value)
		}
		if v.eye.Clicked(gtx) {
			v.open = !v.open
		}
		shown := value
		switch {
		case value == "":
			shown = i18n.T("Empty")
		case secret && !v.open:
			shown = "••••••••"
		}
		rows[i] = common.Row{Title: key, Detail: shown, Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !secret {
						return layout.Dimensions{}
					}
					v.eye.Small, v.eye.Kind, v.eye.Icon, v.eye.Description = true, kit.PlaqueQuiet, icons.Visibility, i18n.Tf("Show %s", key)
					if v.open {
						v.eye.Icon, v.eye.Description = icons.VisibilityOff, i18n.Tf("Hide %s", key)
					}
					return v.eye.Layout(gtx, th)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					v.copy.Small, v.copy.Kind, v.copy.Icon, v.copy.Description = true, kit.PlaqueQuiet, icons.ContentCopy, i18n.Tf("Copy %s", key)
					return v.copy.Layout(gtx, th)
				}),
			)
		}}
	}
	return t.rows.Layout(gtx, th, rows...)
}

// secretVariable guesses whether a value should stay covered: by what it is
// called, or because it is an address with a password in it.
func secretVariable(name, value string) bool {
	if value == "" {
		return false
	}
	upper := strings.ToUpper(name)
	for _, word := range []string{"PASS", "SECRET", "TOKEN", "KEY", "CREDENTIAL", "PRIVATE", "AUTH", "PWD", "SALT", "DSN"} {
		if strings.Contains(upper, word) && !strings.HasSuffix(upper, "_FILE") {
			return true
		}
	}
	if _, rest, ok := strings.Cut(value, "://"); ok {
		login, _, at := strings.Cut(rest, "@")
		return at && strings.Contains(login, ":")
	}
	return false
}

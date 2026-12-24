package server

import (
	"net/url"
	"slices"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	appkit "github.com/ryoku-dev/ryoport/ui/kit"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type appsTab struct {
	open []kit.Plaque

	apps                 common.Group
	containers, machines hostedList

	remove    map[string]*kit.IconPlaque
	name, url kit.TextField
	add       kit.Plaque
	err       string
}

func (a *appsTab) Layout(gtx layout.Context, e *env.Env, server *store.Server) layout.Dimensions {
	th := e.Th
	if len(a.open) < len(server.Apps) {
		a.open = append(a.open, make([]kit.Plaque, len(server.Apps)-len(a.open))...)
	}
	if a.remove == nil {
		a.remove = make(map[string]*kit.IconPlaque)
	}
	rows := make([]common.Row, len(server.Apps), len(server.Apps)+1)
	for i, app := range server.Apps {
		if a.open[i].Clicked(gtx) {
			e.Ops.OpenURL(app.URL)
		}
		remove := a.remove[app.Name]
		if remove == nil {
			remove = new(kit.IconPlaque)
			a.remove[app.Name] = remove
		}
		if remove.Clicked(gtx) {
			input := inputOf(server)
			input.Apps = slices.DeleteFunc(input.Apps, func(have remote.App) bool { return have.Name == app.Name && have.URL == app.URL })
			e.Ops.SaveServer(input, server.Alias)
		}
		rows[i] = appRow(e, app, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					a.open[i].Small, a.open[i].Kind, a.open[i].Icon, a.open[i].Label = true, kit.PlaqueTonal, icons.OpenInNew, i18n.T("Open")
					return a.open[i].Layout(gtx, th)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					remove.Small, remove.Kind, remove.Icon, remove.Description = true, kit.PlaqueQuiet, icons.Close, i18n.Tf("Take %s off this list", app.Name)
					return remove.Layout(gtx, th)
				}),
			)
		})
	}
	rows = append(rows, a.addRow(gtx, e, server))
	apps := func(gtx layout.Context) layout.Dimensions {
		return common.Stack(gtx, th.Sp.S2,
			func(gtx layout.Context) layout.Dimensions { return a.apps.Layout(gtx, th, rows...) },
			func(gtx layout.Context) layout.Dimensions {
				if a.err == "" {
					return layout.Dimensions{}
				}
				return kit.Label{Style: th.T.Caption, Color: th.R.Jasper}.Layout(gtx, th, a.err)
			},
		)
	}
	var parts []layout.Widget
	for _, sort := range []struct {
		title string
		kind  model.Kind
		list  *hostedList
	}{{i18n.T("Containers"), model.KindHostedContainer, &a.containers}, {i18n.T("Machines"), model.KindHostedMachine, &a.machines}} {
		if guests := hosted(server, sort.kind); len(guests) > 0 {
			parts = append(parts, common.Section(th, sort.title, func(gtx layout.Context) layout.Dimensions {
				return sort.list.Layout(gtx, e, guests)
			}))
		}
	}
	return common.Stack(gtx, th.Sp.S5, append(parts, common.Section(th, i18n.T("Web apps"), apps))...)
}

// addRow is the line for one more web app.
func (a *appsTab) addRow(gtx layout.Context, e *env.Env, server *store.Server) common.Row {
	th := e.Th
	if submit := consumeDraftSubmit(gtx, &a.name, &a.url); a.add.Clicked(gtx) || submit {
		app, problem := appFrom(a.name.Text(), a.url.Text(), server.Host.Apps)
		if a.err = problem; problem == "" {
			input := inputOf(server)
			input.Apps = append(input.Apps, app)
			e.Ops.SaveServer(input, server.Alias)
			a.name.SetText("")
			a.url.SetText("")
		}
	}
	field := func(f *kit.TextField, example string, width unit.Dp) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(width))
			f.Placeholder = example
			return f.Layout(gtx, th)
		})
	}
	return common.Row{Title: i18n.T("Add a web app"), Detail: i18n.T("Ryoport checks that it answers."), Wide: true, Control: func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
			field(&a.name, i18n.T("Photos"), 90), field(&a.url, "https://…", 140),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				a.add.Small, a.add.Kind, a.add.Label = true, kit.PlaqueTonal, i18n.T("Add")
				return a.add.Layout(gtx, th)
			}),
		)
	}}
}

// appFrom reads a web app's name and address. An address without a scheme is
// taken as https, one without a name is called by its host.
func appFrom(name, address string, have []remote.App) (remote.App, string) {
	name, address = strings.TrimSpace(name), strings.TrimSpace(address)
	if address != "" && !strings.Contains(address, "://") {
		address = "https://" + address
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return remote.App{}, i18n.T("Write the address as in the browser, such as https://photos.example.org.")
	}
	if name == "" {
		name = parsed.Hostname()
	}
	if slices.ContainsFunc(have, func(app remote.App) bool { return app.Name == name }) {
		return remote.App{}, i18n.Tf("There is a web app called %s already.", name)
	}
	return remote.App{Name: name, URL: address}, ""
}

func appRow(e *env.Env, app remote.AppCheck, action layout.Widget) common.Row {
	detail := ""
	if app.Ms > 0 {
		detail = format.Latency(int(app.Ms))
	}
	return stateRow(e, app.Name, app.State, detail, action)
}

// stateRow is something a server runs, its state and the action on it.
func stateRow(e *env.Env, name, state, detail string, action layout.Widget) common.Row {
	tone, word := appkit.Tone(serviceStatusTone(state)), common.Word(state)
	control := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S4)}.Layout(gtx,
			layout.Rigid(kit.Claim(e.Th, tone, word)),
			layout.Rigid(action),
		)
	}
	return common.Row{Title: name, Detail: detail, Control: control, Wide: true}
}

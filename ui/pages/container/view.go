// Package container draws the page of one container and the page of a compose
// project, which shows its services as one.
package container

import (
	"slices"
	"strconv"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
	"github.com/ryoku-dev/ryoport/ui/pages/fleet"
)

const (
	tabOverview    = "Overview"
	tabServices    = "Services"
	tabLogs        = "Logs"
	tabEnvironment = "Environment"
	tabStorage     = "Storage"
)

var (
	containerTabs = []string{tabOverview, tabLogs, tabEnvironment, tabStorage}
	projectTabs   = []string{tabServices, tabLogs}
)

// View is the page of the container or project open in e.Nav.
type View struct {
	header common.Header
	tabs   kit.Tabs
	body   appkit.List
	reveal reveal
	bar    acts.Bar

	overview    overviewTab
	logs        logsTab
	environment environmentTab
	storage     storageTab
	services    fleet.Table

	// shown is what is on screen; another one, or one recreated under the
	// same name, starts with a fresh log.
	shown     string
	lastFrame uint64
	hasFrame  bool
}

func New() *View {
	return &View{services: fleet.Table{Page: store.PageContainers, Embedded: true}}
}

func (v *View) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if v.hasFrame && e.Frame != v.lastFrame && e.Frame != v.lastFrame+1 {
		v.logs.leave()
	}
	v.lastFrame, v.hasFrame = e.Frame, true
	id := e.Nav.Selected
	if id.Kind() == model.KindProject {
		return v.layoutProject(gtx, e, id)
	}
	resource, ok := e.Snap.Resource(id)
	c := e.Snap.Containers[id.Key()]
	if !ok || c == nil {
		v.show("")
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	v.show(string(id) + "@" + c.ID)
	header := common.HeaderContent{
		Tone:    resource.State.Tone(),
		Mark:    common.Mark(e, resource, 32, e.Th.R.Fg),
		Name:    resource.Name,
		Outline: -1,
		Proof:   []common.Span{{Text: proofSentence(c, resource.State, e.Now)}},
		Note:    c.Error,
	}
	if tab := e.Nav.Tab(id.Kind()); (tab == "" || tab == tabOverview) && v.overview.stage.Fits(gtx) {
		scene := v.overview.scene(gtx, e, resource, c)
		if c.State == "running" {
			// its log under its load, as on the page of one on a server
			scene.Foot = func(gtx layout.Context) layout.Dimensions {
				return v.logs.Layout(gtx, e, v.shown, []source{{name: id.Key(), c: c}})
			}
			scene.FootHigh = gtx.Metric.PxToDp(gtx.Constraints.Max.Y+e.Under) * 60 / 100
		} else {
			v.logs.leave()
		}
		return v.staged(gtx, e, id, header, scene)
	}
	return v.page(gtx, e, id, header, containerTabs, func(gtx layout.Context, tab string) layout.Dimensions {
		switch tab {
		case tabLogs:
			return v.logs.Layout(gtx, e, v.shown, []source{{name: id.Key(), c: c}})
		case tabEnvironment:
			return v.scroll(gtx, e, func(gtx layout.Context) layout.Dimensions { return v.environment.Layout(gtx, e, id.Key(), c) })
		case tabStorage:
			return v.scroll(gtx, e, func(gtx layout.Context) layout.Dimensions { return v.storage.Layout(gtx, e, c) })
		}
		return v.scroll(gtx, e, func(gtx layout.Context) layout.Dimensions { return v.overview.Layout(gtx, e, resource, c) })
	})
}

func (v *View) layoutProject(gtx layout.Context, e *env.Env, id model.ID) layout.Dimensions {
	name := id.Key()
	services := acts.Services(e.Snap, name)
	if len(services) == 0 {
		v.show("")
		return kit.Empty{Icon: icons.Hub, Title: i18n.T("No containers left"), Body: i18n.Tf("Nothing of %s exists now. Start it again from its compose file.", name)}.Layout(gtx, e.Th)
	}
	v.show(string(id))
	var sources []source
	folder := ""
	for _, r := range services {
		c := e.Snap.Containers[r.ID.Key()]
		if c == nil {
			continue
		}
		label := c.Compose.Service
		if label == "" {
			label = r.Name
		}
		sources = append(sources, source{name: r.ID.Key(), label: label, c: c})
		if c.Compose.WorkingDir != "" {
			folder = c.Compose.WorkingDir
		}
	}
	count, tone := fleet.ProjectCount(services)
	header := common.HeaderContent{
		Tone:    tone,
		Mark:    appkit.Icon(e.Th, icons.Hub, 32, e.Th.R.Fg),
		Name:    name,
		Outline: -1,
		Proof:   []common.Span{{Text: i18n.Tf("Compose project. %s.", count)}},
		Note:    folder,
	}
	return v.page(gtx, e, id, header, projectTabs, func(gtx layout.Context, tab string) layout.Dimensions {
		if tab == tabLogs {
			return v.logs.Layout(gtx, e, v.shown, sources)
		}
		th := e.Th
		return layout.Inset{Top: th.Sp.S4, Right: th.Sp.S4, Bottom: th.Sp.S4, Left: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return v.services.Layout(gtx, e, []fleet.Group{{Rows: services}})
		})
	})
}

func (v *View) show(what string) {
	if v.shown != what {
		v.shown = what
		v.logs.leave()
		v.environment = environmentTab{}
		v.body.Position = layout.Position{}
	}
}

// page is the header, the tabs and the chosen tab.
func (v *View) page(gtx layout.Context, e *env.Env, id model.ID, header common.HeaderContent, tabs []string, body func(layout.Context, string) layout.Dimensions) layout.Dimensions {
	header.Acts = func(gtx layout.Context) layout.Dimensions {
		return v.bar.Layout(gtx, e, acts.Late(acts.For(e, id), "browser-"))
	}
	selected := max(0, slices.Index(tabs, e.Nav.Tab(id.Kind())))
	if tabs[selected] != tabLogs {
		v.logs.leave()
	}
	th := e.Th
	v.rise(e, tabs, selected)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.header.Layout(gtx, e, header) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return v.reveal.Layout(gtx, th, v.shown+"#"+strconv.Itoa(selected), func(gtx layout.Context) layout.Dimensions {
				return body(gtx, tabs[selected])
			})
		}),
	)
	v.turn(e, id, tabs)
	return dims
}

// staged is a container's overview on a stage.
func (v *View) staged(gtx layout.Context, e *env.Env, id model.ID, header common.HeaderContent, scene common.Scene) layout.Dimensions {
	header.Acts = func(gtx layout.Context) layout.Dimensions {
		return v.bar.Layout(gtx, e, acts.Late(acts.For(e, id), "browser-"))
	}
	dims := v.overview.stage.Layout(gtx, e, func(gtx layout.Context) layout.Dimensions {
		v.rise(e, containerTabs, 0)
		return v.header.Layout(gtx, e, header)
	}, scene)
	v.turn(e, id, containerTabs)
	return dims
}

// rise puts the tabs where the plate rises beside the header.
func (v *View) rise(e *env.Env, tabs []string, selected int) {
	if e.Sheet == nil {
		e.Sheet = new(env.Sheet)
	}
	e.Sheet.Rise = func(gtx layout.Context) layout.Dimensions {
		v.tabs.Labels, v.tabs.Selected = common.Words(tabs), selected
		return v.tabs.Layout(gtx, e.Th)
	}
}

// turn follows a press on a tab.
func (v *View) turn(e *env.Env, id model.ID, tabs []string) {
	if tab, changed := v.tabs.Changed(); changed && tab >= 0 && tab < len(tabs) {
		e.Nav.SetTab(id.Kind(), tabs[tab])
		v.body.Position = layout.Position{}
	}
}

func (v *View) scroll(gtx layout.Context, e *env.Env, body layout.Widget) layout.Dimensions {
	th := e.Th
	v.body.ScrollPages(gtx, e.Nav.TakeScroll())
	return v.body.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.UniformInset(th.Sp.S4).Layout(gtx, body)
	})
}

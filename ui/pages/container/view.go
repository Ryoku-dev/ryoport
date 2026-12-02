// Package container draws a Docker container's work pane and the Containers
// section overview shown when nothing is selected.
package container

import (
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

var containerTabs = [...]string{"Overview", "Logs", "Storage"}

const (
	tabOverview = iota
	tabLogs
	tabStorage
)

// View is the work pane of the container selected in e.Nav.Selected.
type View struct {
	header common.Header
	tabs   kit.Tabs
	body   appkit.List
	reveal reveal

	acts     acts
	overview overviewTab
	logs     logsTab
	storage  storageTab

	// shown is the container on screen; a new one, or one recreated under
	// the same name, starts with closed menus and a fresh log.
	shown     string
	lastFrame uint64
	hasFrame  bool
}

func New() *View { return &View{} }

func (v *View) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Snap == nil || e.Nav == nil || e.Ops == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	// A pane that was off screen comes back without the menus it left open.
	if v.hasFrame && e.Frame != v.lastFrame && e.Frame != v.lastFrame+1 {
		v.acts.close()
		v.logs.leave()
	}
	v.lastFrame, v.hasFrame = e.Frame, true
	resource, ok := e.Snap.Resource(e.Nav.Selected)
	var c *store.Container
	if ok && resource.Kind == model.KindContainer {
		c = e.Snap.Containers[resource.ID.Key()]
	}
	if c == nil {
		v.shown = ""
		v.acts.close()
		v.logs.leave()
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	if shown := string(resource.ID) + "@" + c.ID; v.shown != shown {
		v.shown = shown
		v.acts.close()
		v.logs.leave()
		v.body.Position = layout.Position{}
	}
	v.acts.update(gtx, e, resource, c)

	selected := v.selectedTab(e)
	if selected != tabLogs {
		v.logs.leave()
	}
	header := func(gtx layout.Context) layout.Dimensions {
		return v.header.Layout(gtx, e, common.HeaderContent{
			Tone:    resource.State.Tone(),
			Mark:    common.Mark(e, resource, unit.Dp(44), e.Th.R.Fg),
			Name:    resource.Name,
			Outline: -1,
			Proof:   []common.Span{{Text: proofSentence(c, resource.State, e.Now)}},
			Note:    c.Error,
			Acts: func(gtx layout.Context) layout.Dimensions {
				return stack(gtx, e.Th.Sp.S4,
					func(gtx layout.Context) layout.Dimensions { return identityLine(gtx, e, c) },
					func(gtx layout.Context) layout.Dimensions { return v.acts.layout(gtx, e, resource, c) },
				)
			},
		})
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(header),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: e.Th.Sp.S2, Right: e.Th.Sp.S5, Left: e.Th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				v.tabs.Labels, v.tabs.Selected = containerTabs[:], selected
				return v.tabs.Layout(gtx, e.Th)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			key := v.shown + "#" + strconv.Itoa(selected)
			if selected == tabLogs {
				return v.reveal.Layout(gtx, e.Th, key, func(gtx layout.Context) layout.Dimensions {
					return v.logs.Layout(gtx, e, resource.ID.Key(), c)
				})
			}
			return v.body.Layout(gtx, e.Th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return layout.Inset{Top: e.Th.Sp.S4, Right: e.Th.Sp.S5, Bottom: e.Th.Sp.S5, Left: e.Th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return v.reveal.Layout(gtx, e.Th, key, func(gtx layout.Context) layout.Dimensions {
						if selected == tabStorage {
							return v.storage.Layout(gtx, e, c)
						}
						return v.overview.Layout(gtx, e, resource, c)
					})
				})
			})
		}),
	)
	if tab, changed := v.tabs.Changed(); changed && tab >= 0 && tab < len(containerTabs) {
		e.Nav.SetTab(model.KindContainer, containerTabs[tab])
		v.body.Position = layout.Position{}
	}
	return dims
}

func (v *View) selectedTab(e *env.Env) int {
	name := e.Nav.Tab(model.KindContainer)
	for i, tab := range containerTabs {
		if name == tab {
			return i
		}
	}
	return tabOverview
}

// identityLine sets the compose project as a mark beside the image, the two
// things that say what this container is.
func identityLine(gtx layout.Context, e *env.Env, c *store.Container) layout.Dimensions {
	th := e.Th
	children := make([]layout.FlexChild, 0, 2)
	if c.Compose.Project != "" {
		children = append(children, layout.Rigid(kit.Marks(th, []kit.Mark{{Text: c.Compose.Project}})))
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return kit.Label{Style: th.T.Mono, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th, c.Image)
	}))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S4)}.Layout(gtx, children...)
}

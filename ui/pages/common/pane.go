package common

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/ui/env"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

type Pane struct {
	Tabs kit.Tabs
	List appkit.List
}

func (p *Pane) Layout(gtx layout.Context, e *env.Env, header layout.Widget, tabs []string, selected int, body layout.Widget) layout.Dimensions {
	th := e.Th
	var row layout.Widget
	if len(tabs) > 0 {
		row = func(gtx layout.Context) layout.Dimensions {
			p.Tabs.Labels, p.Tabs.Selected = Words(tabs), selected
			return p.Tabs.Layout(gtx, th)
		}
	}
	children := make([]layout.FlexChild, 0, 3)
	if header != nil {
		// the tabs stand where the plate rises beside the header, if it has room
		if e.Sheet != nil {
			e.Sheet.Rise, row = row, nil
		}
		children = append(children, layout.Rigid(header))
	}
	if row != nil {
		children = append(children, layout.Rigid(row))
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		if body == nil {
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}
		p.List.ScrollPages(gtx, e.Nav.TakeScroll())
		return p.List.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
			return layout.UniformInset(th.Sp.S4).Layout(gtx, body)
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// Headed is header with the tabs where its plate rises, for a page that lays
// out the rest itself.
func (p *Pane) Headed(e *env.Env, header layout.Widget, tabs []string, selected int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if e.Sheet == nil {
			e.Sheet = new(env.Sheet)
		}
		e.Sheet.Rise = func(gtx layout.Context) layout.Dimensions {
			p.Tabs.Labels, p.Tabs.Selected = Words(tabs), selected
			return p.Tabs.Layout(gtx, e.Th)
		}
		return header(gtx)
	}
}

func (p *Pane) Tab(gtx layout.Context) (int, bool) {
	return p.Tabs.Changed()
}

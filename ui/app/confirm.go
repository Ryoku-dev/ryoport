package app

import (
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// confirmOverlay asks before something is done. Enter answers yes to what is
// safe and to a name typed out; anything else that can't be taken back has the
// keyboard on Cancel.
type confirmOverlay struct {
	dialog         kit.Dialog
	field          kit.TextField
	accept, cancel kit.Plaque
	open           *env.Confirm
	focus          bool
}

func (c *confirmOverlay) Layout(gtx layout.Context, e *env.Env) {
	th := e.Th
	if asked := e.Nav.Confirm; asked != nil && asked != c.open {
		c.open, c.focus, c.dialog.Open = asked, true, true
		c.field.SetText("")
	} else if asked == nil {
		c.dialog.Open = false
	}
	asked := c.open
	if asked == nil {
		return
	}
	submit := false
	c.field.Submit, c.field.SingleLine = true, true
	for {
		got, ok := c.field.Update(gtx)
		if !ok {
			break
		}
		if _, ok := got.(widget.SubmitEvent); ok {
			submit = true
		}
	}
	ready := asked.TypeToConfirm == "" || strings.TrimSpace(c.field.Text()) == asked.TypeToConfirm
	if c.dialog.Open && ready && (c.accept.Clicked(gtx) || submit) {
		c.dialog.Dismiss(gtx)
		e.Nav.Confirm = nil
		if asked.Run != nil {
			asked.Run()
		}
	}
	if c.cancel.Clicked(gtx) {
		c.dialog.Dismiss(gtx)
	}
	take := func(gtx layout.Context, tag any) {
		if c.focus {
			c.focus = false
			gtx.Execute(key.FocusCmd{Tag: tag})
		}
	}
	body := func(gtx layout.Context) layout.Dimensions {
		words := func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Body, Color: th.R.Paint(th.Spec().Paint.DialogText)}.Layout(gtx, th, asked.Body)
		}
		if asked.TypeToConfirm == "" {
			if asked.Body == "" {
				return layout.Dimensions{}
			}
			return words(gtx)
		}
		return common.Stack(gtx, th.Sp.S3, words, func(gtx layout.Context) layout.Dimensions {
			c.field.Label = i18n.Tf("Type %s to confirm", asked.TypeToConfirm)
			dims := c.field.Layout(gtx, th)
			take(gtx, &c.field.Editor)
			return dims
		})
	}
	c.dialog.Layout(gtx, th, asked.Title, body,
		func(gtx layout.Context) layout.Dimensions {
			c.cancel.Kind, c.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
			dims := c.cancel.Layout(gtx, th)
			if !asked.Safe && asked.TypeToConfirm == "" {
				take(gtx, &c.cancel.Clickable)
			}
			return dims
		},
		func(gtx layout.Context) layout.Dimensions {
			if !ready {
				gtx = gtx.Disabled()
			}
			c.accept.Kind, c.accept.Label = kit.PlaqueDanger, asked.Action
			if asked.Safe {
				c.accept.Kind = kit.PlaqueGold
			}
			dims := c.accept.Layout(gtx, th)
			if asked.Safe && asked.TypeToConfirm == "" {
				take(gtx, &c.accept.Clickable)
			}
			return dims
		},
	)
	if !c.dialog.Open && e.Nav.Confirm == asked {
		e.Nav.Confirm = nil
	}
	if c.dialog.Closed() && e.Nav.Confirm == nil {
		c.open = nil
	}
}

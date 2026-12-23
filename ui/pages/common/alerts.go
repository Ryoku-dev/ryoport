package common

import (
	"gioui.org/io/semantic"
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

// Attention is what needs the reader: the alerts, and each server waiting for
// a password that no alert names yet. keep, when set, picks by target.
func Attention(s *store.Snapshot, keep func(model.ID) bool) []model.Alert {
	var out []model.Alert
	named := make(map[model.ID]bool)
	for _, alert := range s.Alerts {
		named[alert.Target] = true
		if keep == nil || keep(alert.Target) {
			out = append(out, alert)
		}
	}
	for _, r := range s.Resources {
		if r.State != model.StateNeedsAuth || named[r.ID] || keep != nil && !keep(r.ID) {
			continue
		}
		out = append(out, model.Alert{ID: "auth:" + string(r.ID), Target: r.ID, Severity: model.SeverityWarn, Title: r.Name + " needs a password", Body: "Sign in to connect.", Fix: model.FixSavePassword})
	}
	return out
}

type alertRow struct {
	open   kit.Click
	button kit.Plaque
}

// Alerts draws alerts as short rows, each with the button that fixes it.
type Alerts struct{ rows map[string]*alertRow }

func (a *Alerts) Layout(gtx layout.Context, e *env.Env, alerts []model.Alert) layout.Dimensions {
	if a.rows == nil {
		a.rows = make(map[string]*alertRow)
	}
	seen := make(map[string]bool, len(alerts))
	children := make([]layout.FlexChild, 0, len(alerts))
	for _, alert := range alerts {
		seen[alert.ID] = true
		row := a.rows[alert.ID]
		if row == nil {
			row = new(alertRow)
			a.rows[alert.ID] = row
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row.layout(gtx, e, alert) }))
	}
	for id := range a.rows {
		if !seen[id] {
			delete(a.rows, id)
		}
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx, children...)
}

func (r *alertRow) layout(gtx layout.Context, e *env.Env, alert model.Alert) layout.Dimensions {
	th := e.Th
	label, icon := FixAction(alert.Fix)
	if label == "" && alert.Target != "" {
		label, icon = "Look", icons.ArrowForward
	}
	if r.open.Clicked(gtx) && alert.Target != "" {
		e.Nav.Select(alert.Target)
	}
	if r.button.Clicked(gtx) {
		if alert.Fix != model.FixNone {
			ApplyFix(e, alert)
		} else {
			e.Nav.Select(alert.Target)
		}
	}
	tone, mark := model.ToneAttention, icons.Warning
	if alert.Severity == model.SeverityBad {
		tone, mark = model.ToneBad, icons.Error
	}
	narrow := gtx.Constraints.Max.X < gtx.Dp(560)
	words := func(gtx layout.Context) layout.Dimensions {
		title := func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Row, Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, alert.Title)
		}
		body := func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Caption, Color: th.R.Fg2, MaxLines: 2}.Layout(gtx, th, alert.Body)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(title), layout.Rigid(body))
	}
	if alert.Target != "" {
		plain := words
		words = func(gtx layout.Context) layout.Dimensions {
			return r.open.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				semantic.LabelOp(alert.Title).Add(gtx.Ops)
				return plain(gtx)
			})
		}
	}
	act := func(gtx layout.Context) layout.Dimensions {
		if label == "" {
			return layout.Dimensions{}
		}
		r.button.Small, r.button.Kind, r.button.Icon, r.button.Label = true, kit.PlaqueTonal, icon, label
		return r.button.Layout(gtx, th)
	}
	return appkit.ToneCard(gtx, th, 0, tone, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S2, Left: th.Sp.S4, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			row := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}
			icon := layout.Rigid(appkit.Icon(th, mark, 20, th.R.Stone(appkit.Tone(tone))))
			if narrow {
				return row.Layout(gtx, icon, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx, layout.Rigid(words), layout.Rigid(act))
				}))
			}
			return row.Layout(gtx, icon, layout.Flexed(1, words), layout.Rigid(act))
		})
	})
}

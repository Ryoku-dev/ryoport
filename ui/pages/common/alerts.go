package common

import (
	"image"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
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
		out = append(out, model.Alert{ID: "auth:" + string(r.ID), Target: r.ID, Severity: model.SeverityWarn, Title: i18n.Tf("%s needs a password", r.Name), Body: i18n.T("Sign in to connect."), Fix: model.FixSavePassword})
	}
	return out
}

type alertRow struct {
	open   kit.Click
	button kit.Plaque
}

// Alerts draws alerts as lines of one card, each with the button that fixes
// it, side by side where two fit.
type Alerts struct {
	rows map[string]*alertRow
	// Plain leaves the card to whoever has the lines on one already.
	Plain bool
}

const (
	alertHeight = unit.Dp(40)
	alertPair   = unit.Dp(960)
)

func (a *Alerts) Layout(gtx layout.Context, e *env.Env, alerts []model.Alert) layout.Dimensions {
	if a.rows == nil {
		a.rows = make(map[string]*alertRow)
	}
	th, across := e.Th, 1
	if len(alerts) > 1 && gtx.Constraints.Max.X >= gtx.Dp(alertPair) {
		across = 2
	}
	seen := make(map[string]bool, len(alerts))
	cells := make([]layout.Widget, len(alerts))
	for i, alert := range alerts {
		seen[alert.ID] = true
		row := a.rows[alert.ID]
		if row == nil {
			row = new(alertRow)
			a.rows[alert.ID] = row
		}
		cells[i] = func(gtx layout.Context) layout.Dimensions { return row.layout(gtx, e, alert) }
	}
	for id := range a.rows {
		if !seen[id] {
			delete(a.rows, id)
		}
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	list := func(gtx layout.Context) layout.Dimensions {
		var lines []layout.FlexChild
		for from := 0; from < len(cells); from += across {
			line := cells[from:min(len(cells), from+across)]
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if from > 0 {
					appkit.Rule(gtx, th, 0)
				}
				parts := make([]layout.FlexChild, across)
				for i := range parts {
					parts[i] = layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if i >= len(line) {
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
						}
						return line[i](gtx)
					})
				}
				return layout.Flex{Gap: gtx.Dp(th.Sp.S4)}.Layout(gtx, parts...)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	}
	if a.Plain {
		return list(gtx)
	}
	return appkit.Card(gtx, th, unit.Dp(th.Spec().Corner.Card), list)
}

func (r *alertRow) layout(gtx layout.Context, e *env.Env, alert model.Alert) layout.Dimensions {
	th := e.Th
	label, icon := FixAction(alert.Fix)
	if label == "" && alert.Target != "" {
		label, icon = i18n.T("Look"), icons.ArrowForward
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
	narrow := gtx.Constraints.Max.X < gtx.Dp(460)
	if !alert.Since.IsZero() {
		if since := format.Ago(alert.Since, e.Now); alert.Body == "" {
			alert.Body = since
		} else {
			// first, as the end is what a narrow row cuts
			alert.Body = strings.ToUpper(since[:1]) + since[1:] + ". " + alert.Body
		}
	}
	words := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		title := func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Row, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th, alert.Title)
		}
		body := func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Caption, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th, alert.Body)
		}
		if alert.Body == "" {
			return title(gtx)
		}
		if narrow {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(title), layout.Rigid(body))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx, layout.Rigid(title), layout.Flexed(1, body))
	}
	if alert.Target != "" {
		plain := words
		words = func(gtx layout.Context) layout.Dimensions {
			return r.open.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				semantic.LabelOp(alert.Title).Add(gtx.Ops)
				pointer.CursorPointer.Add(gtx.Ops)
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
	gtx.Constraints.Min.Y = gtx.Dp(alertHeight)
	return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		// W keeps the row's height as a minimum, which would lift the words
		gtx.Constraints.Min.Y = 0
		return layout.Inset{Left: th.Sp.S3, Right: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
				layout.Rigid(appkit.Icon(th, mark, 18, th.R.Stone(appkit.Tone(tone)))), layout.Flexed(1, words), layout.Rigid(act))
		})
	})
}

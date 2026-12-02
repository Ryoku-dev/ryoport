// Package overview draws the views from above: Home, the full-window
// dashboard, and the Machines and Servers overviews a section's work pane
// shows while nothing in it is open.
package overview

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// pressable is a card or row that is one button: its plane lifts on hover,
// darkens on press and wears the focus ring, so it reads as clickable. The
// washes ease in and out and ask for no frame at rest.
type pressable struct {
	click        kit.Click
	hover, focus anim.Tween
}

// Layout lays body on a card at least minHeight tall and makes it the
// button. trailing, when set, stands at the right outside the button: Gio
// hands a press to every area under it, so an action plaque inside the
// button would also open the row.
func (p *pressable) Layout(gtx layout.Context, th *theme.Theme, cut unit.Dp, label string, tone model.Tone, minHeight int, body, trailing layout.Widget) layout.Dimensions {
	button := func(gtx layout.Context) layout.Dimensions {
		return p.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(label).Add(gtx.Ops)
			dims := body(gtx)
			dims.Size.Y = max(dims.Size.Y, minHeight)
			return dims
		})
	}
	record := op.Record(gtx.Ops)
	var dims layout.Dimensions
	if trailing == nil {
		dims = button(gtx)
	} else {
		dims = layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, button),
			layout.Rigid(trailing),
		)
	}
	call := record.Stop()
	bounds := image.Rectangle{Max: dims.Size}
	corner := gtx.Dp(cut)
	kit.SlabSurface(gtx, th, bounds, corner, th.R.Slab)
	p.hover.Ease = anim.EaseChisel
	if p.click.Hovered() && gtx.Source.Enabled() {
		p.hover.Duration = th.Motion.HoverIn
		p.hover.Set(gtx, 1)
	} else {
		p.hover.Duration = th.Motion.HoverOut
		p.hover.Set(gtx, 0)
	}
	if lift := p.hover.Value(gtx); lift > 0 {
		kit.Fill(gtx, th, bounds, corner, fade(th.R.Hover(), lift))
	}
	if p.click.Pressed() {
		kit.Fill(gtx, th, bounds, corner, th.R.Press())
	}
	call.Add(gtx.Ops)
	kit.ToneMark(gtx, th, bounds, appkit.Tone(tone))
	p.focus.Ease = anim.EaseChisel
	if gtx.Focused(&p.click.Clickable) && gtx.Source.Enabled() {
		p.focus.Duration = th.Motion.FocusIn
		p.focus.Set(gtx, 1)
	} else {
		p.focus.Duration = th.Motion.FocusOut
		p.focus.Set(gtx, 0)
	}
	kit.FocusRingAlpha(gtx, th, bounds, corner, p.focus.Value(gtx))
	return dims
}

func fade(c color.NRGBA, by float32) color.NRGBA {
	c.A = uint8(float32(c.A)*min(max(by, 0), 1) + .5)
	return c
}

// easedChart is an engraved chart whose newest point eases in once from the
// value before it when a sample arrives, then holds still.
type easedChart struct {
	last  time.Time
	from  float64
	tween anim.Tween
	shown []float64
}

func (c *easedChart) Layout(gtx layout.Context, th *theme.Theme, series *model.Series, chart kit.EngravedChart) layout.Dimensions {
	if series == nil || series.Len() < 2 {
		return chart.Layout(gtx, th)
	}
	values := series.Values()
	_, at, _ := series.Last()
	if !at.Equal(c.last) {
		if !c.last.IsZero() && len(c.shown) > 0 {
			c.from = c.shown[len(c.shown)-1]
			c.tween = anim.Tween{Duration: th.Motion.Notch, Ease: anim.EaseChisel}
			c.tween.Set(gtx, 0)
			c.tween.Set(gtx, 1)
		}
		c.last = at
	}
	newest := values[len(values)-1]
	if progress := c.tween.Value(gtx); progress < 1 && c.tween.Duration > 0 {
		values[len(values)-1] = c.from + (newest-c.from)*float64(progress)
	}
	c.shown = values
	chart.Values = values
	return chart.Layout(gtx, th)
}

// section titles a block of a page.
func section(gtx layout.Context, e *env.Env, title string, body layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: e.Th.Sp.S2}.Layout(gtx, kit.Text(e.Th, e.Th.T.Title, e.Th.R.Fg, title))
		}),
		layout.Rigid(body),
	)
}

func quietSlab(gtx layout.Context, e *env.Env, text string) layout.Dimensions {
	return appkit.Card(gtx, e.Th, e.Th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(e.Th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: e.Th.T.Body, Color: e.Th.R.Fg2, MaxLines: 3}.Layout(gtx, e.Th, text)
		})
	})
}

func rowSlab(gtx layout.Context, e *env.Env, tone model.Tone, body layout.Widget) layout.Dimensions {
	dims := appkit.Card(gtx, e.Th, appkit.RowCut(e.Th), func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: e.Th.Sp.S3, Bottom: e.Th.Sp.S3, Left: e.Th.Sp.S4, Right: e.Th.Sp.S3}.Layout(gtx, body)
	})
	kit.ToneMark(gtx, e.Th, image.Rectangle{Max: dims.Size}, appkit.Tone(tone))
	return dims
}

// flatColumn stacks rows with a small gap, each as tall as it needs.
func flatColumn(gtx layout.Context, count int, row func(layout.Context, int) layout.Dimensions) layout.Dimensions {
	y := 0
	width := gtx.Constraints.Min.X
	gap := gtx.Dp(unit.Dp(4))
	for index := range count {
		child := gtx
		child.Constraints.Min.Y = 0
		child.Constraints.Max.Y = max(0, gtx.Constraints.Max.Y-y)
		macro := op.Record(gtx.Ops)
		dims := row(child, index)
		call := macro.Stop()
		offset := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
		y += dims.Size.Y
		if index+1 < count {
			y += gap
		}
		width = max(width, dims.Size.X)
	}
	return layout.Dimensions{Size: gtx.Constraints.Constrain(image.Pt(width, y))}
}

// stack lays widgets top to bottom with gap between those that drew
// something, so a hidden block leaves no double gap.
func stack(gtx layout.Context, gap unit.Dp, widgets ...layout.Widget) layout.Dimensions {
	y := 0
	space := gtx.Dp(gap)
	width := gtx.Constraints.Min.X
	for _, widget := range widgets {
		child := gtx
		child.Constraints.Min.Y = 0
		child.Constraints.Max.Y = max(0, gtx.Constraints.Max.Y-y)
		macro := op.Record(gtx.Ops)
		dims := widget(child)
		call := macro.Stop()
		if dims.Size.Y == 0 {
			continue
		}
		if y > 0 {
			y += space
		}
		offset := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
		y += dims.Size.Y
		width = max(width, dims.Size.X)
	}
	return layout.Dimensions{Size: gtx.Constraints.Constrain(image.Pt(width, y))}
}

// equalRow lays count cells side by side at equal widths.
func equalRow(gtx layout.Context, gap unit.Dp, count int, cell func(gtx layout.Context, index int) layout.Dimensions) layout.Dimensions {
	if count <= 0 {
		return layout.Dimensions{}
	}
	space := gtx.Dp(gap)
	width := max(0, (gtx.Constraints.Max.X-space*(count-1))/count)
	height := 0
	for index := range count {
		child := gtx
		child.Constraints.Min = image.Pt(width, 0)
		child.Constraints.Max.X = width
		offset := op.Offset(image.Pt(index*(width+space), 0)).Push(gtx.Ops)
		dims := cell(child, index)
		offset.Pop()
		height = max(height, dims.Size.Y)
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
}

// columns splits the width into a wide left and a narrow right column.
func columns(gtx layout.Context, e *env.Env, left float32, a, b layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(e.Th.Sp.S5)}.Layout(gtx,
		layout.Flexed(left, a),
		layout.Flexed(1-left, b),
	)
}

func centered(gtx layout.Context, width int, body layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = width
			gtx.Constraints.Max.X = width
			return body(gtx)
		}),
		layout.Flexed(1, layout.Spacer{}.Layout),
	)
}

func drawHairline(gtx layout.Context, c color.NRGBA, width int) {
	height := max(1, gtx.Dp(unit.Dp(1)))
	paint.FillShape(gtx.Ops, c, clip.Rect(image.Rect(0, 0, width, height)).Op())
}

// factLine is one fact with the flake of its tone in front of it.
func factLine(gtx layout.Context, e *env.Env, tone model.Tone, line string) layout.Dimensions {
	return layout.Inset{Top: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: e.Th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.Flake(gtx, e.Th, appkit.Tone(tone), 1, 9)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: e.Th.T.Caption, Color: e.Th.R.Fg2, MaxLines: 3}.Layout(gtx, e.Th, line)
			}),
		)
	})
}

// hostMeter draws how much of something is in use. Meters are not states,
// so they stay in the quiet ink and only turn amber when nearly full.
func hostMeter(gtx layout.Context, e *env.Env, label, value string, used float64) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return figureLine(gtx, e, label, value)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.BladeMeter{Fraction: used, Ink: e.Th.R.Fg2}.Layout(gtx, e.Th)
		}),
	)
}

// figureLine is a name on the left and its figure in mono on the right.
func figureLine(gtx layout.Context, e *env.Env, label, value string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceBetween, Alignment: layout.Baseline, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
		layout.Rigid(kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg, label)),
		layout.Rigid(kit.Text(e.Th, e.Th.T.MonoSm, e.Th.R.Fg2, value)),
	)
}

// diskMeter is the free space on the volume that holds the machines.
func diskMeter(gtx layout.Context, e *env.Env, stats store.HostStats) layout.Dimensions {
	if stats.VMDiskTotal == 0 {
		return layout.Dimensions{}
	}
	used := 1 - ratio(stats.VMDiskFree, stats.VMDiskTotal)
	return hostMeter(gtx, e, "VM disk", bytes(stats.VMDiskFree)+" free of "+bytes(stats.VMDiskTotal), used)
}

func engineLine(snapshot *store.Snapshot) (string, model.Tone) {
	engine := snapshot.Host.Engine
	if engine.Ready {
		version := strings.TrimSpace(engine.Version)
		if version == "" {
			return "Quickemu ready", model.ToneAlive
		}
		if !strings.Contains(strings.ToLower(version), "quickemu") {
			version = "Quickemu " + version
		}
		return version + " ready", model.ToneAlive
	}
	if hint := strings.TrimSpace(snapshot.Host.Setup.Hint); hint != "" {
		return "VM engine not ready. " + hint, model.ToneAttention
	}
	switch {
	case !engine.Quickemu:
		return "Quickemu is missing", model.ToneAttention
	case !engine.QEMU:
		return "QEMU is missing", model.ToneAttention
	case !engine.KVM:
		return "KVM is unavailable", model.ToneAttention
	default:
		return "VM engine not ready", model.ToneAttention
	}
}

func gpuLine(snapshot *store.Snapshot) (string, model.Tone) {
	if snapshot.GPU.Ready {
		return "GPU passthrough ready", model.ToneAlive
	}
	line := "GPU passthrough unavailable"
	if blocker := strings.TrimSpace(snapshot.GPU.Blocker); blocker != "" {
		line += ". " + blocker
	}
	return line, model.ToneIdle
}

// containerEngineLine is the container engine's state, or false when no
// engine is installed and there is nothing to say.
func containerEngineLine(snapshot *store.Snapshot) (string, model.Tone, bool) {
	caps := snapshot.Host.Containers
	if !caps.Installed {
		return "", model.ToneIdle, false
	}
	name := caps.Engine.Label()
	if caps.Reachable {
		if version := strings.TrimSpace(caps.Version); version != "" {
			name += " " + version
		}
		return name + " ready", model.ToneAlive, true
	}
	return name + " not reachable", model.ToneAttention, true
}

// attentionItem is one thing that needs the reader: an alert, or a server
// waiting for a password that no alert names yet.
type attentionItem struct {
	alert model.Alert
	tone  model.Tone
}

func attention(snapshot *store.Snapshot, keep func(model.ID) bool) []attentionItem {
	var items []attentionItem
	for _, alert := range snapshot.Alerts {
		if keep != nil && !keep(alert.Target) {
			continue
		}
		tone := model.ToneAttention
		if alert.Severity == model.SeverityBad {
			tone = model.ToneBad
		}
		items = append(items, attentionItem{alert: alert, tone: tone})
	}
	for _, resource := range snapshot.Resources {
		if resource.State != model.StateNeedsAuth || hasAlertTarget(snapshot.Alerts, resource.ID) || keep != nil && !keep(resource.ID) {
			continue
		}
		items = append(items, attentionItem{
			alert: model.Alert{ID: "auth:" + string(resource.ID), Target: resource.ID, Severity: model.SeverityWarn, Title: resource.Name + " needs a password", Body: "Sign in to connect.", Fix: model.FixSavePassword},
			tone:  resource.State.Tone(),
		})
	}
	return items
}

func hasAlertTarget(alerts []model.Alert, id model.ID) bool {
	for _, alert := range alerts {
		if alert.Target == id {
			return true
		}
	}
	return false
}

// alertPresentation is the plaque beside an alert: its fix, or a way to
// look at what it is about.
func alertPresentation(alert model.Alert) (string, *widget.Icon) {
	if label, icon := common.FixAction(alert.Fix); label != "" {
		return label, icon
	}
	if alert.Target != "" {
		return "Open", icons.OpenInNew
	}
	return "Review", icons.OpenInNew
}

// alertRows draws alerts as rows, each with its fix plaque.
type alertRows struct {
	clicks  map[string]*kit.Click
	buttons map[string]*kit.Plaque
}

func (a *alertRows) handle(gtx layout.Context, e *env.Env, items []attentionItem) {
	for _, item := range items {
		alert := item.alert
		if alert.Target != "" && a.click(alert.ID).Clicked(gtx) {
			e.Nav.Select(alert.Target)
		}
		if a.button(alert.ID).Clicked(gtx) {
			switch {
			case alert.Fix != model.FixNone:
				common.ApplyFix(e, alert)
			case alert.Target != "":
				e.Nav.Select(alert.Target)
			default:
				e.Nav.Go(store.PageActivity)
			}
		}
	}
}

func (a *alertRows) prune(items []attentionItem) {
	for key := range a.clicks {
		found := false
		for _, item := range items {
			found = found || item.alert.ID == key
		}
		if !found {
			delete(a.clicks, key)
			delete(a.buttons, key)
		}
	}
}

func (a *alertRows) click(key string) *kit.Click {
	if a.clicks == nil {
		a.clicks = make(map[string]*kit.Click)
	}
	click := a.clicks[key]
	if click == nil {
		click = new(kit.Click)
		a.clicks[key] = click
	}
	return click
}

func (a *alertRows) button(key string) *kit.Plaque {
	if a.buttons == nil {
		a.buttons = make(map[string]*kit.Plaque)
	}
	button := a.buttons[key]
	if button == nil {
		button = new(kit.Plaque)
		a.buttons[key] = button
	}
	return button
}

func (a *alertRows) Layout(gtx layout.Context, e *env.Env, items []attentionItem) layout.Dimensions {
	return flatColumn(gtx, len(items), func(gtx layout.Context, index int) layout.Dimensions {
		item := items[index]
		alert := item.alert
		click := a.click(alert.ID)
		button := a.button(alert.ID)
		return rowSlab(gtx, e, item.tone, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					body := func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return kit.Label{Style: e.Th.T.Title, Color: e.Th.R.Fg, MaxLines: 2}.Layout(gtx, e.Th, alert.Title)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if alert.Body == "" {
									return layout.Dimensions{}
								}
								return kit.Label{Style: e.Th.T.Caption, Color: e.Th.R.Fg2, MaxLines: 2}.Layout(gtx, e.Th, alert.Body)
							}),
						)
					}
					if alert.Target == "" {
						return body(gtx)
					}
					return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						semantic.Button.Add(gtx.Ops)
						semantic.LabelOp(alert.Title).Add(gtx.Ops)
						return body(gtx)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					label, icon := alertPresentation(alert)
					button.Small = true
					button.Kind = kit.PlaqueGold
					if alert.Fix == model.FixNone {
						button.Kind = kit.PlaqueQuiet
					}
					button.Icon, button.Label = icon, label
					return button.Layout(gtx, e.Th)
				}),
			)
		})
	})
}

func activateResource(e *env.Env, resource model.Resource) {
	if resource.Primary == model.VerbSetPass || resource.Kind == model.KindServer && resource.State == model.StateNeedsAuth {
		e.Nav.AskPassword(resource.ID)
		return
	}
	if e.Ops != nil {
		e.Ops.Primary(resource.ID)
	}
}

// runningNow reports whether a resource is up: a machine or container that
// runs, a server or console that answers.
func runningNow(resource model.Resource) bool {
	switch resource.Kind {
	case model.KindMachine, model.KindPassthrough:
		return resource.State == model.StateRunning
	case model.KindServer:
		return resource.State == model.StateOnline || resource.State == model.StateDegraded
	case model.KindConsole:
		return resource.State == model.StateOnline
	case model.KindContainer:
		return resource.State == model.StateRunning || resource.State == model.StateDegraded
	}
	return false
}

func kindWord(kind model.Kind) string {
	switch kind {
	case model.KindMachine:
		return "Machine"
	case model.KindPassthrough:
		return "Passthrough"
	case model.KindServer:
		return "Server"
	case model.KindConsole:
		return "Console"
	case model.KindContainer:
		return "Container"
	}
	return ""
}

// runningProof is a running row's second line: its kind, its state and the
// figure that proves it, then how long it has been up.
func runningProof(e *env.Env, resource model.Resource) string {
	var text strings.Builder
	appendPart := func(part string) {
		if part == "" {
			return
		}
		if text.Len() > 0 {
			text.WriteString(", ")
		}
		text.WriteString(part)
	}
	appendPart(kindWord(resource.Kind))
	claim, proof := common.StateWords(e, resource)
	if first, size := utf8.DecodeRuneInString(claim); size > 0 {
		appendPart(string(unicode.ToLower(first)) + claim[size:])
	}
	appendPart(proof)
	switch resource.Kind {
	case model.KindMachine:
		if machine := e.Snap.Machines[resource.ID.Key()]; machine != nil && machine.Stats != nil && machine.Stats.UptimeS != nil && *machine.Stats.UptimeS > 0 {
			appendPart("up " + format.Duration(time.Duration(*machine.Stats.UptimeS)*time.Second))
		}
	case model.KindServer:
		if server := e.Snap.Servers[resource.ID.Key()]; server != nil && server.Probe != nil && server.Probe.OK && server.Probe.UptimeS > 0 {
			appendPart("up " + format.Duration(time.Duration(server.Probe.UptimeS)*time.Second))
		}
	}
	return text.String()
}

func elideName(name string, limit int) string {
	if limit < 2 || utf8.RuneCountInString(name) <= limit {
		return name
	}
	runes := []rune(name)
	cut := -1
	for index := min(limit-1, len(runes)-1); index > 0; index-- {
		if unicode.IsSpace(runes[index]) || strings.ContainsRune("-_/.", runes[index]) {
			cut = index
			break
		}
	}
	if cut <= 0 {
		return name
	}
	return strings.TrimRightFunc(string(runes[:cut]), unicode.IsSpace) + "…"
}

func ratio(value, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return min(1, max(0, float64(value)/float64(total)))
}

func bytes(value uint64) string {
	return format.Bytes(int64(min(value, math.MaxInt64)))
}

func countOf(up, total int, singular string) string {
	word := singular
	if total != 1 {
		word += "s"
	}
	return strconv.Itoa(up) + " of " + strconv.Itoa(total) + " " + word
}

func eventTone(level model.EventLevel) model.Tone {
	switch level {
	case model.EventOK:
		return model.ToneAlive
	case model.EventWarn:
		return model.ToneAttention
	case model.EventError:
		return model.ToneBad
	}
	return model.ToneIdle
}

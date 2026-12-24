// Package activity is what Ryoport did and saw: what it is at now, and
// everything before that by day.
package activity

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"
	"github.com/ryoku-dev/ryoport/internal/store"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
	"github.com/ryoku-dev/ryoport/ui/pages/fleet"
)

type eventGroup struct {
	Label  string
	Events []model.Event
}

// line is a row of the history: a day, or an event under one.
type line struct {
	day         string
	event       model.Event
	first, last bool
}

// View is the Activity page.
type View struct {
	kinds  kit.Filters
	kind   int
	list   appkit.RowList
	rows   map[model.Event]*appkit.Press
	cancel map[string]*kit.Plaque
	clear  kit.Plaque
	needs  appkit.List
	alerts common.Alerts
}

func New() *View {
	return &View{rows: make(map[model.Event]*appkit.Press), cancel: make(map[string]*kit.Plaque)}
}

func (v *View) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	side := th.Sp.S5
	if gtx.Constraints.Max.X < gtx.Dp(560) {
		side = th.Sp.S3
	}
	found := matching(e.Snap.Events, e.Nav.Words())
	rows := env.Sift(e.Nav, i18n.T("the history"), func(words string) []model.Event { return ofKind(matching(e.Snap.Events, words), v.kind) })
	if e.Nav.Palette && e.Nav.Found.Shown == 0 {
		found = e.Snap.Events
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutHead(gtx, e) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S4, Right: side, Left: side}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				past := func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutJobs(gtx, e) }),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutKinds(gtx, e, found) }),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return v.layoutHistory(gtx, e, rows) }),
					)
				}
				open := fleet.Attention(e)
				if gtx.Constraints.Max.X < gtx.Dp(besideNow) || len(open) == 0 {
					return past(gtx)
				}
				return layout.Flex{Gap: gtx.Dp(th.Sp.S5)}.Layout(gtx,
					layout.Flexed(1, past),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return v.layoutNeeds(gtx, e, open) }),
				)
			})
		}),
	)
}

// besideNow is the room in which what is wrong now stands beside what was.
const besideNow = unit.Dp(1000)

// layoutNeeds is what is still wrong, whatever has scrolled away since.
func (v *View) layoutNeeds(gtx layout.Context, e *env.Env, open []model.Alert) layout.Dimensions {
	th := e.Th
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			// it stands on the line of the filters beside it
			return layout.Inset{Top: th.Sp.S1, Bottom: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Baseline, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
					layout.Rigid(kit.Text(th, th.T.Title, th.R.Fg, i18n.T("Still needs you"))),
					layout.Rigid(kit.Text(th, th.T.Body, th.R.Amber, strconv.Itoa(len(open)))))
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return v.needs.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions { return v.alerts.Layout(gtx, e, open) })
		}),
	)
}

func (v *View) layoutHead(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	title := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Baseline, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
			layout.Rigid(kit.Text(th, th.T.Section, th.R.Fg, i18n.T("Activity"))),
			layout.Rigid(kit.Text(th, th.T.Body, th.R.Fg2, weekSentence(e.Snap.Events, e.Now))),
		)
	}
	return common.Top(gtx, e, title, nil, nil)
}

// layoutJobs is what Ryoport is at now, each with a way to stop it.
func (v *View) layoutJobs(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	var cards []layout.Widget
	for _, job := range e.Snap.Jobs {
		if job.State != model.JobRunning {
			continue
		}
		button := v.cancel[job.ID]
		if button == nil {
			button = new(kit.Plaque)
			v.cancel[job.ID] = button
		}
		if button.Clicked(gtx) && job.Cancelable {
			e.Ops.Cancel(job.ID)
		}
		cards = append(cards, common.OnCard(th, func(gtx layout.Context) layout.Dimensions {
			return common.Stack(gtx, th.Sp.S2,
				func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
						layout.Rigid(kit.Text(th, th.T.Row, th.R.Fg, job.Title)),
						layout.Flexed(1, kit.Text(th, th.T.Caption, th.R.Fg2, jobDetails(job, e.Now))),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !job.Cancelable {
								return layout.Dimensions{}
							}
							button.Small, button.Kind, button.Icon, button.Label = true, kit.PlaqueTonal, icons.Cancel, i18n.T("Cancel")
							return button.Layout(gtx, th)
						}),
					)
				},
				func(gtx layout.Context) layout.Dimensions {
					return kit.BladeProgress{Fraction: job.Progress, Active: true}.Layout(gtx, th)
				},
			)
		}))
	}
	for id := range v.cancel {
		if !slices.ContainsFunc(e.Snap.Jobs, func(job model.Job) bool { return job.ID == id }) {
			delete(v.cancel, id)
		}
	}
	return common.Stack(gtx, th.Sp.S2, cards...)
}

var kinds = []struct {
	label  string
	admits func(model.EventLevel) bool
}{
	{i18n.T("All"), func(model.EventLevel) bool { return true }},
	{i18n.T("Problems"), func(l model.EventLevel) bool { return l == model.EventWarn || l == model.EventError }},
}

func ofKind(events []model.Event, kind int) []model.Event {
	return slices.DeleteFunc(slices.Clone(events), func(event model.Event) bool { return !kinds[kind].admits(event.Level) })
}

func (v *View) layoutKinds(gtx layout.Context, e *env.Env, found []model.Event) layout.Dimensions {
	v.kinds.Labels, v.kinds.Counts = make([]string, len(kinds)), make([]int, len(kinds))
	for i, kind := range kinds {
		v.kinds.Labels[i], v.kinds.Counts[i] = kind.label, len(ofKind(found, i))
	}
	v.kinds.Selected = v.kind
	dims := v.kinds.Layout(gtx, e.Th)
	if i, ok := v.kinds.Changed(); ok {
		v.kind = i
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func (v *View) layoutHistory(gtx layout.Context, e *env.Env, rows []model.Event) layout.Dimensions {
	th := e.Th
	if len(e.Snap.Events) == 0 {
		return kit.Empty{Icon: icons.History, Title: i18n.T("Nothing has happened yet"), Body: i18n.T("What Ryoport does and what it notices is listed here.")}.Layout(gtx, th)
	}
	groups := groupEvents(rows, e.Now)
	if len(groups) == 0 {
		if v.clear.Clicked(gtx) {
			v.kind = 0
			e.Nav.Query = ""
			gtx.Execute(op.InvalidateCmd{})
		}
		v.clear.Small, v.clear.Kind, v.clear.Icon, v.clear.Label = true, kit.PlaqueTonal, icons.Close, i18n.T("Show everything")
		return kit.Empty{Icon: icons.Search, Title: i18n.T("Nothing matches"), Body: i18n.T("Try another word."), Actions: []*kit.Plaque{&v.clear}}.Layout(gtx, th)
	}
	var lines []line
	for _, group := range groups {
		lines = append(lines, line{day: group.Label})
		for i, event := range group.Events {
			lines = append(lines, line{event: event, first: i == 0, last: i == len(group.Events)-1})
		}
	}
	v.list.Grouped, v.list.Dense, v.list.Clear = true, true, true
	return appkit.Sheet(gtx, th,
		func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} },
		func(gtx layout.Context) layout.Dimensions {
			dims := v.list.Layout(gtx, th, len(lines), -1, func(gtx layout.Context, i int) layout.Dimensions {
				if lines[i].day != "" {
					if i > 0 {
						appkit.Rule(gtx, th, 0)
					}
					return layout.Inset{Top: th.Sp.S3, Bottom: th.Sp.S1, Left: th.Sp.S4}.Layout(gtx, kit.Text(th, th.T.Group, th.R.Fg2, lines[i].day))
				}
				return v.layoutEvent(gtx, e, lines[i])
			})
			dims.Size.Y = min(dims.Size.Y, v.list.Height())
			return dims
		},
	)
}

// layoutEvent is one thing that happened. A press opens what it happened to,
// while that is still there.
func (v *View) layoutEvent(gtx layout.Context, e *env.Env, l line) layout.Dimensions {
	th, event := e.Th, l.event
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S2, Left: th.Sp.S4, Right: th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			narrow := gtx.Constraints.Max.X < gtx.Dp(620)
			words := kit.Text(th, th.T.Body, th.R.Fg, event.Text)
			detail := func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Caption, Color: th.R.Fg2, MaxLines: 2}.Layout(gtx, th, event.Detail)
			}
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
				layout.Rigid(kit.Text(th, th.T.Mono, th.R.Fg3, event.At.In(e.Now.Location()).Format("15:04"))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Flake(gtx, th, appkit.Tone(eventTone(event.Level)), 1, 9)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					switch {
					case event.Detail == "":
						return words(gtx)
					case narrow:
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(words), layout.Rigid(detail))
					}
					return layout.Flex{Alignment: layout.Baseline, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx, layout.Rigid(words), layout.Flexed(1, detail))
				}),
			)
		})
	}
	if _, ok := e.Snap.Resource(event.Target); !ok {
		return body(gtx)
	}
	press := v.rows[event]
	if press == nil {
		press = new(appkit.Press)
		v.rows[event] = press
	}
	if press.Clicked(gtx) {
		gtx.Execute(key.FocusCmd{})
		e.Nav.Select(event.Target)
	}
	return press.Row(gtx, th, event.Text, l.first, l.last, false, body)
}

// matching are the events that hold every word of query.
func matching(events []model.Event, query string) []model.Event {
	words := strings.Fields(strings.ToLower(query))
	return slices.DeleteFunc(slices.Clone(events), func(event model.Event) bool {
		text := strings.ToLower(event.Text + " " + event.Detail + " " + event.Target.Key())
		return slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(text, word) })
	})
}

func groupEvents(events []model.Event, now time.Time) []eventGroup {
	ordered := slices.Clone(events)
	slices.SortStableFunc(ordered, func(a, b model.Event) int { return b.At.Compare(a.At) })
	var groups []eventGroup
	for _, event := range ordered {
		label := dayLabel(event.At, now)
		if len(groups) == 0 || groups[len(groups)-1].Label != label {
			groups = append(groups, eventGroup{Label: label})
		}
		group := &groups[len(groups)-1]
		group.Events = append(group.Events, event)
	}
	return groups
}

func dayLabel(at, now time.Time) string {
	at = at.In(now.Location())
	// whole days in UTC, so a change of clocks doesn't shorten one
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
	switch days := int(today.Sub(day) / (24 * time.Hour)); {
	case days == 0:
		return i18n.T("Today")
	case days == 1:
		return i18n.T("Yesterday")
	case days > 1 && days < 7:
		return day.Weekday().String()
	}
	return day.Format("2 January 2006")
}

// weekSentence counts the last seven days, today included.
func weekSentence(events []model.Event, now time.Time) string {
	since := time.Date(now.Year(), now.Month(), now.Day()-6, 0, 0, 0, 0, now.Location())
	total, failed := 0, 0
	for _, event := range events {
		if event.At.Before(since) {
			continue
		}
		total++
		if event.Level == model.EventError {
			failed++
		}
	}
	text := i18n.Tf("%s this week", strconv.Itoa(total))
	if failed > 0 {
		text += i18n.Tf(", %s failed", strconv.Itoa(failed))
	}
	return text
}

// eventTone colours what went wrong. What went well has no colour: green
// beside "Stopped" reads as if it ran.
func eventTone(level model.EventLevel) model.Tone {
	switch level {
	case model.EventWarn:
		return model.ToneAttention
	case model.EventError:
		return model.ToneBad
	}
	return model.ToneIdle
}

func jobDetails(job model.Job, now time.Time) string {
	var parts []string
	if job.Phase != "" {
		parts = append(parts, store.PhaseWords(job.Phase))
	}
	switch {
	case job.Total > 0:
		progress := format.Progress(job.Done, job.Total)
		if job.Rate > 0 {
			progress += i18n.Tf(" at %s", format.Rate(job.Rate))
		}
		parts = append(parts, progress)
		if left := job.Total - job.Done; left > 0 && job.Rate > 0 {
			parts = append(parts, format.Left(time.Duration(float64(left)/job.Rate*float64(time.Second))))
		}
	case job.Progress >= 0:
		parts = append(parts, format.Percent(job.Progress))
	case !job.Started.IsZero():
		parts = append(parts, format.Duration(now.Sub(job.Started)))
	}
	return strings.Join(parts, ", ")
}

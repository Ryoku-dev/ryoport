package container

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

const (
	logInterval = 2 * time.Second
	// logTail is how much of a log is read first; each step back reads
	// logStep times as much, up to what the engine client allows.
	logTail = 300
	logStep = 4
	logMost = 5000
)

// source is a container whose log is read; label names it where the logs of
// several stand together.
type source struct {
	name, label string
	c           *store.Container
}

// logEntry is a line of the log on screen.
type logEntry struct {
	docker.LogLine
	label string
	level level
}

type logsTab struct {
	list   appkit.List
	search kit.Search
	chips  kit.Filters
	chip   int
	follow kit.Plaque
	copy   kit.Plaque
	newest kit.Plaque
	older  kit.Plaque
	clicks []kit.Click
	// last is the line copied last; Shift copies from there on.
	last int

	// find is what the search says where the text is no log.
	find string

	// polled is what this tab reads, empty while the tab is off screen, so
	// coming back reads at once.
	polled string
	// read is whose log was shown last. Another one starts unfiltered.
	read  string
	asked time.Time
	tail  int

	// lines are what the search and the filter leave of the snapshot in made.
	lines         []logEntry
	all           int
	bad, warnings int
	timed         bool
	// dated is set when some of it is from another day.
	dated bool
	made  string
}

// leave forgets the polling once the tab is off screen.
func (l *logsTab) leave() { l.polled = "" }

// due reports whether to read the log now: once as the tab opens, then every
// logInterval while something runs, and never while the window is hidden.
func (l *logsTab) due(key string, running, visible bool, now time.Time) bool {
	if !visible {
		return false
	}
	return l.polled != key || running && now.Sub(l.asked) >= logInterval
}

func (l *logsTab) poll(gtx layout.Context, e *env.Env, key string, sources []source) {
	running := slices.ContainsFunc(sources, func(s source) bool { return s.c.State == "running" })
	if l.due(key, running, e.Visible, e.Now) {
		if l.polled != key {
			l.list.Position, l.tail = layout.Position{}, logTail
			if l.read != key {
				l.read, l.chip, l.last = key, 0, 0
				l.search.SetText("")
			}
		}
		first := l.polled != key
		l.polled, l.asked = key, e.Now
		for _, s := range sources {
			// what has stopped writes nothing more, so it is read once
			if first || s.c.State == "running" {
				e.Ops.RefreshContainerLogs(s.name, l.tail)
			}
		}
	}
	if e.Visible && running {
		gtx.Execute(op.InvalidateCmd{At: l.asked.Add(logInterval)})
	}
}

// gather merges the sources by time and keeps what is looked for.
func (l *logsTab) gather(sources []source) {
	needle := strings.ToLower(strings.TrimSpace(l.search.Text()))
	stamp := needle + "|" + strconv.Itoa(l.chip) + "|" + l.polled
	for _, s := range sources {
		stamp += "|" + strconv.Itoa(len(s.c.Logs)) + "@" + s.c.LogsAt.String()
	}
	if stamp == l.made {
		return
	}
	l.made, l.lines, l.all, l.bad, l.warnings, l.timed, l.dated = stamp, nil, 0, 0, 0, false, false
	for _, s := range sources {
		for _, line := range s.c.Logs {
			if needle != "" && !strings.Contains(strings.ToLower(line.Text), needle) {
				continue
			}
			entry := logEntry{LogLine: line, label: s.label, level: levelOf(line.Text)}
			l.all++
			l.timed = l.timed || !line.Time.IsZero()
			l.dated = l.dated || !line.Time.IsZero() && !s.c.LogsAt.IsZero() && line.Time.Local().YearDay() != s.c.LogsAt.Local().YearDay()
			switch entry.level {
			case levelError:
				l.bad++
			case levelWarning:
				l.warnings++
			}
			if l.chip == 1 && entry.level != levelError || l.chip == 2 && entry.level != levelWarning {
				continue
			}
			l.lines = append(l.lines, entry)
		}
	}
	if len(sources) > 1 {
		slices.SortStableFunc(l.lines, func(a, b logEntry) int { return a.Time.Compare(b.Time) })
	}
	if len(l.clicks) < len(l.lines) {
		l.clicks = append(l.clicks, make([]kit.Click, len(l.lines)-len(l.clicks))...)
	}
}

func (l *logsTab) Layout(gtx layout.Context, e *env.Env, key string, sources []source) layout.Dimensions {
	l.poll(gtx, e, key, sources)
	return l.layout(gtx, e, sources)
}

func (l *logsTab) layout(gtx layout.Context, e *env.Env, sources []source) layout.Dimensions {
	l.gather(sources)
	th := e.Th
	if l.copy.Clicked(gtx) {
		e.Nav.Copy(lineCount(len(l.lines)), logText(l.lines))
	}
	if l.follow.Clicked(gtx) {
		e.Ops.OpenContainerLogs(sources[0].name)
	}
	if l.older.Clicked(gtx) {
		l.tail = min(logMost, l.tail*logStep)
		l.asked = e.Now
		for _, s := range sources {
			e.Ops.RefreshContainerLogs(s.name, l.tail)
		}
	}
	return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return l.layoutTools(gtx, e, len(sources) == 1 && sources[0].name != "")
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return l.layoutWell(gtx, e, sources) }),
		)
	})
}

func (l *logsTab) layoutTools(gtx layout.Context, e *env.Env, single bool) layout.Dimensions {
	th := e.Th
	if e.Nav.TakeFocusSearch() {
		l.search.Focus(gtx)
	}
	for {
		if _, ok := l.search.Update(gtx); !ok {
			break
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	search := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(300))
		l.search.Placeholder = cmp.Or(l.find, i18n.T("Find in the log"))
		return appkit.Search(gtx, th, &l.search)
	}
	chips := func(gtx layout.Context) layout.Dimensions {
		l.chips.Labels, l.chips.Counts, l.chips.Selected = []string{i18n.T("Everything"), i18n.T("Errors"), i18n.T("Warnings")}, []int{l.all, l.bad, l.warnings}, l.chip
		dims := l.chips.Layout(gtx, th)
		if i, ok := l.chips.Changed(); ok {
			l.chip = i
			gtx.Execute(op.InvalidateCmd{})
		}
		return dims
	}
	copyAll := func(gtx layout.Context) layout.Dimensions {
		if len(l.lines) == 0 {
			gtx = gtx.Disabled()
		}
		l.copy.Small, l.copy.Kind, l.copy.Icon, l.copy.Label = true, kit.PlaqueTonal, icons.ContentCopy, i18n.T("Copy these")
		return l.copy.Layout(gtx, th)
	}
	follow := func(gtx layout.Context) layout.Dimensions {
		if !single {
			return layout.Dimensions{}
		}
		l.follow.Small, l.follow.Kind, l.follow.Icon, l.follow.Label = true, kit.PlaqueTonal, icons.Terminal, i18n.T("Follow")
		return l.follow.Layout(gtx, th)
	}
	if l.find != "" {
		return common.Acts(gtx, th.Sp.S3, search, copyAll)
	}
	return common.Acts(gtx, th.Sp.S3, search, chips, copyAll, follow)
}

// layoutWell is the log itself, sunk into the page like a terminal.
func (l *logsTab) layoutWell(gtx layout.Context, e *env.Env, sources []source) layout.Dimensions {
	th, size := e.Th, gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	appkit.Well(gtx, th, bounds)
	gtx.Constraints = layout.Exact(size)
	if len(l.lines) == 0 {
		read := slices.ContainsFunc(sources, func(s source) bool { return !s.c.LogsAt.IsZero() })
		switch {
		case !read:
			return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.Skeleton{Active: true, Rows: 6}.Layout(gtx, th)
			})
		case l.all == 0 && l.search.Text() == "":
			return kit.Empty{Icon: icons.Description, Title: i18n.T("Nothing in the log"), Body: i18n.T("It has written no output yet.")}.Layout(gtx, th)
		}
		return kit.Empty{Icon: icons.Search, Title: i18n.T("No line matches"), Body: i18n.Tf("Only the newest %s lines of each log are searched. Clear the filter and read older ones to look further back.", strconv.Itoa(l.tail))}.Layout(gtx, th)
	}
	layout.UniformInset(th.Sp.S1).Layout(gtx, func(gtx layout.Context) layout.Dimensions { return l.layoutLines(gtx, e, sources) })
	if l.list.Position.BeforeEnd && l.list.ScrollToEnd {
		if l.newest.Clicked(gtx) {
			l.list.Position = layout.Position{}
			gtx.Execute(op.InvalidateCmd{})
		}
		layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l.newest.Small, l.newest.Kind, l.newest.Icon, l.newest.Label = true, kit.PlaqueGold, icons.ArrowDownward, i18n.T("Newest")
				return l.newest.Layout(gtx, th)
			})
		})
	}
	return layout.Dimensions{Size: size}
}

// layoutLines keeps a log that fills the pane pinned to its newest line, so
// new lines push the old ones up and the view stays put once you scroll back.
// A short log starts at the top instead of hanging at the foot of the pane.
func (l *logsTab) layoutLines(gtx layout.Context, e *env.Env, sources []source) layout.Dimensions {
	th := e.Th
	l.list.ScrollPages(gtx, e.Nav.TakeScroll())
	more := 0
	if l.tail < logMost && slices.ContainsFunc(sources, func(s source) bool { return len(s.c.Logs) >= l.tail }) {
		more = 1
	}
	named := len(sources) > 1
	draw := func() (layout.Dimensions, op.CallOp) {
		macro := op.Record(gtx.Ops)
		dims := l.list.Layout(gtx, th, len(l.lines)+more, func(gtx layout.Context, i int) layout.Dimensions {
			if i < more {
				return layout.UniformInset(th.Sp.S2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l.older.Small, l.older.Kind, l.older.Icon, l.older.Label = true, kit.PlaqueQuiet, icons.ArrowUpward, i18n.T("Read older lines")
					return l.older.Layout(gtx, th)
				})
			}
			return l.line(gtx, e, i-more, named)
		})
		return dims, macro.Stop()
	}
	dims, call := draw()
	if overflows := l.list.Position.Length > dims.Size.Y; overflows != l.list.ScrollToEnd {
		l.list.ScrollToEnd = overflows
		l.list.Position = layout.Position{}
		dims, call = draw()
	}
	call.Add(gtx.Ops)
	return dims
}

// line is one line; a click copies it, and with Shift all from the last one
// clicked to it.
func (l *logsTab) line(gtx layout.Context, e *env.Env, i int, named bool) layout.Dimensions {
	th, entry, click := e.Th, l.lines[i], &l.clicks[i]
	for {
		press, ok := click.Update(gtx)
		if !ok {
			break
		}
		if from := min(l.last, i); press.Modifiers.Contain(key.ModShift) && l.last < len(l.lines) {
			lines := l.lines[from : max(l.last, i)+1]
			e.Nav.Copy(lineCount(len(lines)), logText(lines))
		} else {
			e.Nav.Copy(i18n.T("the line"), entry.Text)
		}
		l.last = i
		gtx.Execute(key.FocusCmd{})
	}
	ink := th.R.Fg
	switch {
	case entry.level == levelError:
		ink = th.R.Stone(palette.Failed)
	case entry.level == levelWarning:
		ink = th.R.Amber
	case entry.Stderr:
		ink = th.R.Fg2
	}
	stamp, clock, wide := "", "15:04:05", unit.Dp(66)
	if l.dated {
		clock, wide = "2 Jan 15:04:05", 112
	}
	if !entry.Time.IsZero() {
		stamp = entry.Time.Local().Format(clock)
	}
	macro := op.Record(gtx.Ops)
	dims := click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(i18n.T("Copy the line")).Add(gtx.Ops)
		return layout.Inset{Top: 2, Bottom: 2, Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			cell := func(width unit.Dp, ink color.NRGBA, text string) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(width), gtx.Dp(width)
					return kit.Label{Style: th.T.MonoSm, Color: ink, MaxLines: 1}.Layout(gtx, th, text)
				})
			}
			var parts []layout.FlexChild
			if l.timed {
				parts = append(parts, cell(wide, th.R.Fg3, stamp))
			}
			if named {
				parts = append(parts, cell(96, th.R.GoldInk, entry.label))
			}
			parts = append(parts, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.MonoSm, Color: ink}.Layout(gtx, th, entry.Text)
			}))
			return layout.Flex{Alignment: layout.Start, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx, parts...)
		})
	})
	call := macro.Stop()
	if click.Hovered() {
		kit.FillPart(gtx, th, image.Rectangle{Max: dims.Size}, th.Spec().Corner.Badge, th.R.Field)
	}
	call.Add(gtx.Ops)
	return dims
}

func logText(lines []logEntry) string {
	var text strings.Builder
	for _, line := range lines {
		if !line.Time.IsZero() {
			text.WriteString(line.Time.Local().Format(time.RFC3339))
			text.WriteByte(' ')
		}
		if line.label != "" {
			text.WriteString(line.label + " ")
		}
		text.WriteString(line.Text)
		text.WriteByte('\n')
	}
	return text.String()
}

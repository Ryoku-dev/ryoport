package container

import (
	"image"
	"io"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

const (
	logInterval = 2 * time.Second
	logTail     = 200
)

type logsTab struct {
	list   appkit.List
	follow kit.Plaque
	copy   kit.Plaque

	// polled is the container whose log this tab reads, empty while the tab
	// is off screen, so coming back reads at once.
	polled string
	asked  time.Time
}

// leave forgets the polling once the tab is off screen.
func (l *logsTab) leave() { l.polled = "" }

// due reports whether to read the log now: once as the tab opens, then
// every logInterval while the container runs, and never while the window
// is hidden.
func (l *logsTab) due(key string, running, visible bool, now time.Time) bool {
	if !visible {
		return false
	}
	if l.polled != key {
		return true
	}
	return running && now.Sub(l.asked) >= logInterval
}

func (l *logsTab) poll(gtx layout.Context, e *env.Env, name string, c *store.Container) {
	running := c.State == "running"
	if l.due(c.ID, running, e.Visible, e.Now) {
		if l.polled != c.ID {
			l.list.Position = layout.Position{}
		}
		l.polled, l.asked = c.ID, e.Now
		e.Ops.RefreshContainerLogs(name, logTail)
	}
	if e.Visible && running {
		gtx.Execute(op.InvalidateCmd{At: l.asked.Add(logInterval)})
	}
}

func (l *logsTab) Layout(gtx layout.Context, e *env.Env, name string, c *store.Container) layout.Dimensions {
	l.poll(gtx, e, name, c)
	th := e.Th
	if l.follow.Clicked(gtx) {
		e.Ops.OpenContainerLogs(name)
	}
	if l.copy.Clicked(gtx) && len(c.Logs) > 0 {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(logText(c.Logs)))})
		if e.Placards != nil {
			e.Placards.Push(e.Now, "Copied "+countWord(len(c.Logs), "line", "lines")+" of "+name+"'s log", "")
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S4, Right: th.Sp.S5, Bottom: th.Sp.S3, Left: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				proof := func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.Caption, Color: th.R.Fg2, MaxLines: 2}.Layout(gtx, th, logProof(c, e.Now))
				}
				copyAll := func(gtx layout.Context) layout.Dimensions {
					if len(c.Logs) == 0 {
						gtx = gtx.Disabled()
					}
					l.copy.Kind, l.copy.Icon, l.copy.Label = kit.PlaqueQuiet, icons.ContentCopy, "Copy all"
					return l.copy.Layout(gtx, th)
				}
				follow := func(gtx layout.Context) layout.Dimensions {
					l.follow.Kind, l.follow.Icon, l.follow.Label = kit.PlaqueLine, icons.Terminal, "Follow in terminal"
					return l.follow.Layout(gtx, th)
				}
				if gtx.Constraints.Max.X < gtx.Dp(520) {
					return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
						layout.Rigid(proof),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return common.Acts(gtx, th.Sp.S2, follow, copyAll)
						}),
					)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
					layout.Flexed(1, proof),
					layout.Rigid(copyAll),
					layout.Rigid(follow),
				)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(c.Logs) == 0 {
				if c.LogsAt.IsZero() {
					return layout.Inset{Right: th.Sp.S5, Left: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.Skeleton{Active: true, Rows: 6}.Layout(gtx, th)
					})
				}
				return kit.Empty{Icon: icons.Description, Title: "No output yet.", Body: name + " has written nothing to its log."}.Layout(gtx, th)
			}
			return l.layoutLines(gtx, e, c.Logs)
		}),
	)
}

// layoutLines keeps a log that fills the pane pinned to its newest line, so
// new lines push the old ones up and the view stays put once you scroll back.
// A short log starts at the top instead of hanging at the foot of the pane.
func (l *logsTab) layoutLines(gtx layout.Context, e *env.Env, lines []docker.LogLine) layout.Dimensions {
	th := e.Th
	draw := func() (layout.Dimensions, op.CallOp) {
		macro := op.Record(gtx.Ops)
		dims := l.list.Layout(gtx, th, len(lines), func(gtx layout.Context, index int) layout.Dimensions {
			return layout.Inset{Right: th.Sp.S5, Left: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return logLine(gtx, e, lines[index])
			})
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

func logProof(c *store.Container, now time.Time) string {
	if c.LogsAt.IsZero() {
		return "Reading the log."
	}
	line := "The last " + countWord(len(c.Logs), "line", "lines") + ", read " + format.Ago(c.LogsAt, now)
	if c.State != "running" {
		return line + ". It is not running, so nothing new arrives."
	}
	return line + "."
}

func logLine(gtx layout.Context, e *env.Env, line docker.LogLine) layout.Dimensions {
	th := e.Th
	ink := th.R.Fg
	tone := palette.Idle
	switch {
	case errorLine(line.Text):
		tone = palette.Failed
	case line.Stderr:
		ink = th.R.Fg2
	}
	stamp := ""
	if !line.Time.IsZero() {
		stamp = line.Time.Local().Format("15:04:05")
	}
	return layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				width := gtx.Dp(unit.Dp(64))
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
				return kit.Label{Style: th.T.MonoSm, Color: th.R.Fg3, MaxLines: 1}.Layout(gtx, th, stamp)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if !line.Stderr && tone == palette.Idle {
						size := gtx.Dp(unit.Dp(11))
						return layout.Dimensions{Size: gtx.Constraints.Constrain(image.Pt(size, 1))}
					}
					return kit.Flake(gtx, th, tone, 1, unit.Dp(8))
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Mono, Color: ink}.Layout(gtx, th, line.Text)
			}),
		)
	})
}

func logText(lines []docker.LogLine) string {
	var text strings.Builder
	for _, line := range lines {
		if !line.Time.IsZero() {
			text.WriteString(line.Time.Local().Format(time.RFC3339))
			text.WriteByte(' ')
		}
		text.WriteString(line.Text)
		text.WriteByte('\n')
	}
	return text.String()
}

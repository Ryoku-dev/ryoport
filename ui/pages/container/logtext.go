package container

import (
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
)

// LogText is the log pane for a log that came as text, such as one read on a
// server: the same search, filters and copying as a container's here.
type LogText struct {
	// Find is what its search says, for a text that is no log.
	Find string
	logs logsTab
	from store.Container
}

// Layout shows text, the answer read at. Another key is another log.
func (t *LogText) Layout(gtx layout.Context, e *env.Env, key, text string, at time.Time) layout.Dimensions {
	l := &t.logs
	if l.read != key {
		*t = LogText{Find: t.Find}
		l.read, l.polled, l.tail = key, key, logMost
	}
	l.find = t.Find
	if !t.from.LogsAt.Equal(at) {
		t.from.LogsAt, t.from.Logs = at, logLines(text)
		l.list.Position = layout.Position{}
	}
	return l.layout(gtx, e, []source{{c: &t.from}})
}

// logLines parts text into lines and takes the time off those that begin
// with one.
func logLines(text string) []docker.LogLine {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return nil
	}
	var out []docker.LogLine
	for line := range strings.SplitSeq(text, "\n") {
		entry := docker.LogLine{Text: line}
		stamp, rest, _ := strings.Cut(line, " ")
		if at, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
			entry = docker.LogLine{Time: at, Text: rest}
		}
		out = append(out, entry)
	}
	return out
}

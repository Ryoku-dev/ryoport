package activity

import (
	"fmt"
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
)

func TestGroupEventsByDay(t *testing.T) {
	location := time.FixedZone("test", 2*60*60)
	now := time.Date(2026, time.November, 8, 15, 0, 0, 0, location)
	events := []model.Event{
		{At: time.Date(2026, time.October, 20, 9, 0, 0, 0, location), Text: "old"},
		{At: time.Date(2026, time.November, 7, 23, 0, 0, 0, location), Text: "yesterday"},
		{At: time.Date(2026, time.November, 8, 8, 0, 0, 0, location), Text: "today early"},
		{At: time.Date(2026, time.November, 5, 10, 0, 0, 0, location), Text: "weekday"},
		{At: time.Date(2026, time.November, 8, 14, 0, 0, 0, location), Text: "today late"},
	}

	groups := groupEvents(events, now)
	if len(groups) != 4 {
		t.Fatalf("got %d groups, want 4", len(groups))
	}
	wantLabels := []string{"Today", "Yesterday", "Thursday", "20 October 2026"}
	for index, want := range wantLabels {
		if groups[index].Label != want {
			t.Errorf("group %d label = %q, want %q", index, groups[index].Label, want)
		}
	}
	if got := groups[0].Events[0].Text; got != "today late" {
		t.Errorf("first event = %q, want newest event", got)
	}
}

func TestDayLabelUsesCalendarDaysAcrossDST(t *testing.T) {
	location, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.March, 30, 0, 30, 0, 0, location)
	previous := time.Date(2026, time.March, 29, 23, 30, 0, 0, location)
	if got := dayLabel(previous, now); got != "Yesterday" {
		t.Fatalf("dayLabel = %q, want Yesterday", got)
	}
}

func TestJobTimelineUsesOneClampedHour(t *testing.T) {
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	jobs := []model.Job{
		{ID: "running", Started: now.Add(-30 * time.Minute), State: model.JobRunning},
		{ID: "finished", Started: now.Add(-50 * time.Minute), Finished: now.Add(-20 * time.Minute), State: model.JobDone},
		{ID: "clipped", Started: now.Add(-2 * time.Hour), Finished: now.Add(-10 * time.Minute), State: model.JobDone},
		{ID: "old", Started: now.Add(-2 * time.Hour), Finished: now.Add(-90 * time.Minute), State: model.JobDone},
		{ID: "future", Started: now.Add(time.Minute), State: model.JobRunning},
	}

	spans := jobTimeline(jobs, now)
	if len(spans) != 3 {
		t.Fatalf("got %d spans, want 3", len(spans))
	}
	byID := make(map[string]timelineSpan, len(spans))
	for _, span := range spans {
		byID[span.Job.ID] = span
	}
	assertNear(t, byID["running"].Start, 0.5)
	assertNear(t, byID["running"].End, 1)
	assertNear(t, byID["finished"].Start, 1.0/6.0)
	assertNear(t, byID["finished"].End, 2.0/3.0)
	assertNear(t, byID["clipped"].Start, 0)
	assertNear(t, byID["clipped"].End, 5.0/6.0)
}

func assertNear(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("got %.12f, want %.12f", got, want)
	}
}

func TestExpandedSetsSideColumnBesideHistory(t *testing.T) {
	now := time.Date(2026, time.November, 8, 15, 0, 0, 0, time.UTC)
	snapshot := &store.Snapshot{
		Rev:       1,
		Resources: []model.Resource{{ID: "machine:debian", Kind: model.KindMachine, Name: "debian", State: model.StateRunning}},
		Jobs:      []model.Job{{ID: "install", Target: "machine:debian", Title: "Installing debian", State: model.JobRunning, Cancelable: true, Started: now.Add(-10 * time.Minute), Progress: .4}},
		Alerts:    []model.Alert{{ID: "gpu", Severity: model.SeverityWarn, Title: "GPU passthrough needs attention", Body: "Reboot to finish.", Fix: model.FixOpenHubGPU}},
	}
	for index := range 40 {
		snapshot.Events = append(snapshot.Events, model.Event{
			At: now.Add(-time.Duration(index) * 90 * time.Minute), Target: "machine:debian", Level: model.EventOK,
			Text: fmt.Sprintf("Event %d", index), Detail: "after 12 s",
		})
	}
	th := theme.New(palette.FromPalette(palette.Load(palette.Dark), palette.Look{}))
	e := &env.Env{Th: th, Snap: snapshot, Nav: &env.Nav{Page: store.PageActivity}, Now: now, Class: env.Expanded, Visible: true}

	for _, width := range []int{1280, 1900} {
		view := New()
		var router input.Router
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(width, 1600)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now, Source: router.Source()}
		view.Layout(gtx, e)
		router.Frame(&ops)

		var history, side []image.Rectangle
		for _, node := range router.AppendSemantics(nil) {
			desc := node.Desc
			if desc.Class != semantic.Button || desc.Bounds.Empty() {
				continue
			}
			if desc.Bounds.Min.X < 0 || desc.Bounds.Max.X > width {
				t.Errorf("%d dp: %q at %v leaves the page", width, desc.Label, desc.Bounds)
			}
			switch {
			case strings.HasPrefix(desc.Label, "Event "):
				history = append(history, desc.Bounds)
			case desc.Label == "Cancel" || desc.Label == "Open GPU settings":
				side = append(side, desc.Bounds)
			}
		}
		if len(history) == 0 || len(side) != 2 {
			t.Fatalf("%d dp: %d history rows and %d side buttons laid out", width, len(history), len(side))
		}
		top, bottom := history[0].Min.Y, history[0].Max.Y
		for _, row := range history {
			top, bottom = min(top, row.Min.Y), max(bottom, row.Max.Y)
		}
		for _, button := range side {
			if button.Min.Y >= bottom || button.Max.Y <= top {
				t.Errorf("%d dp: side button %v is not beside the history rows %d to %d", width, button, top, bottom)
			}
			for _, row := range history {
				if button.Overlaps(row) || button.Min.X < row.Max.X {
					t.Errorf("%d dp: side button %v overlaps or precedes history row %v", width, button, row)
				}
			}
		}
	}
}

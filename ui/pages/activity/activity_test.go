package activity

import (
	"testing"
	"time"

	"github.com/ryoku-dev/ryoport/internal/model"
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

func TestMatchingAndWeek(t *testing.T) {
	now := time.Date(2026, time.November, 8, 15, 0, 0, 0, time.UTC)
	events := []model.Event{
		{At: now, Text: "Started debian", Target: "machine:debian", Level: model.EventOK},
		{At: now.Add(-time.Hour), Text: "Sign-in failed", Detail: "Permission denied", Target: "server:mika", Level: model.EventError},
		{At: now.AddDate(0, 0, -9), Text: "Stopped debian", Target: "machine:debian"},
	}
	for query, want := range map[string]int{"": 3, "DEBIAN": 2, "mika denied": 1, "debian denied": 0} {
		if got := len(matching(events, query)); got != want {
			t.Errorf("%q finds %d, want %d", query, got, want)
		}
	}
	if got := weekSentence(events, now); got != "2 this week, 1 failed" {
		t.Errorf("weekSentence() = %q", got)
	}
}

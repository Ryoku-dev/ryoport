package activity

import (
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ryoku-dev/ryoport/internal/model"
)

// summaryDays is how far back the summary band looks: today and the 14
// calendar days before it, so the chart's middle tick falls on 7 days ago.
const summaryDays = 14

// outcome counts events in a window by level.
type outcome struct {
	OK, Info, Warn, Failed int
}

func (o outcome) total() int { return o.OK + o.Info + o.Warn + o.Failed }

// activeResource is one resource with how many events it had.
type activeResource struct {
	ID    model.ID
	Count int
}

// dayStart is the start of the calendar day back days before now, in now's
// location, so a day across a DST change still starts at midnight.
func dayStart(now time.Time, back int) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day()-back, 0, 0, 0, 0, now.Location())
}

// dailyCounts is how many events each calendar day had, oldest first, from
// days ago to today: days+1 values.
func dailyCounts(events []model.Event, now time.Time, days int) []float64 {
	counts := make([]float64, days+1)
	starts := make([]time.Time, days+2)
	for index := range starts {
		starts[index] = dayStart(now, days-index)
	}
	for _, event := range events {
		at := event.At
		if at.Before(starts[0]) || !at.Before(starts[days+1]) {
			continue
		}
		day := sort.Search(days+1, func(i int) bool { return at.Before(starts[i+1]) })
		counts[day]++
	}
	return counts
}

// outcomes counts the events from since on by level; a level Ryoport does
// not know counts as info.
func outcomes(events []model.Event, since time.Time) outcome {
	var counts outcome
	for _, event := range events {
		if event.At.Before(since) {
			continue
		}
		switch event.Level {
		case model.EventOK:
			counts.OK++
		case model.EventWarn:
			counts.Warn++
		case model.EventError:
			counts.Failed++
		default:
			counts.Info++
		}
	}
	return counts
}

// mostActive ranks resources by their events from since on, busiest first,
// and keeps at most limit.
func mostActive(events []model.Event, since time.Time, limit int) []activeResource {
	counts := make(map[model.ID]int)
	for _, event := range events {
		if event.Target != "" && !event.At.Before(since) {
			counts[event.Target]++
		}
	}
	ranked := make([]activeResource, 0, len(counts))
	for id, count := range counts {
		ranked = append(ranked, activeResource{ID: id, Count: count})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].Count != ranked[j].Count {
			return ranked[i].Count > ranked[j].Count
		}
		return ranked[i].ID < ranked[j].ID
	})
	return ranked[:min(limit, len(ranked))]
}

// proofSentence backs the page title with counts: the events of the last 7
// calendar days, how many failed and how many things need the reader.
func proofSentence(events []model.Event, needs int, now time.Time) string {
	week := outcomes(events, dayStart(now, 6))
	var text strings.Builder
	if week.total() == 0 {
		text.WriteString("Nothing happened this week.")
		if needs > 0 {
			text.WriteString(" " + plural(needs, "thing needs", "things need") + " you.")
		}
		return text.String()
	}
	text.WriteString(plural(week.total(), "event", "events") + " in the last 7 days")
	if week.Failed > 0 {
		text.WriteString(", " + strconv.Itoa(week.Failed) + " failed")
	}
	if needs > 0 {
		word := " need you"
		if needs == 1 {
			word = " needs you"
		}
		text.WriteString(", " + strconv.Itoa(needs) + word)
	}
	text.WriteString(".")
	return text.String()
}

func plural(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return strconv.Itoa(count) + " " + many
}

// namesSubject reports whether an event's text opens with the resource's
// name, as in "windows-11 is running": the resource is the sentence's
// subject, so a chip with its name would only repeat it.
func namesSubject(text, name string) bool {
	if name == "" || !strings.HasPrefix(text, name) {
		return false
	}
	after, _ := utf8.DecodeRuneInString(text[len(name):])
	return len(text) == len(name) || !unicode.IsLetter(after) && !unicode.IsDigit(after) && after != '-' && after != '_'
}

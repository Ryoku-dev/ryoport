package palette

import (
	"slices"
	"testing"
)

func TestRank(t *testing.T) {
	items := []rankItem{
		{Label: "win11", Terms: "machine, 8 cores"},
		{Label: "Clone: win11", Terms: "machine, 8 cores"},
		{Label: "Start: win11", Terms: "machine, 8 cores"},
		{Label: "shop-worker-1", Terms: "container shop"},
		{Label: "Stop: shop-worker-1", Terms: "container shop"},
		{Label: "Check everything again", Terms: "refresh reload"},
	}
	for _, test := range []struct {
		query string
		want  []int
	}{
		{"", []int{0, 1, 2, 3, 4, 5}},
		// a word that names an act finds that act and nothing that only holds
		// its letters somewhere
		{"clone", []int{1}},
		{"start win", []int{2}},
		{"win11", []int{0, 1, 2}},
		{"stop worker", []int{4}},
		{"wrkr", []int{3, 4}},
		{"refresh", []int{5}},
		{"clone shop", nil},
	} {
		if got := rank(test.query, items); !slices.Equal(got, test.want) {
			t.Errorf("rank(%q) = %v, want %v", test.query, got, test.want)
		}
	}
}

func TestRankKeepsWhatCannotBeTakenBackLast(t *testing.T) {
	items := []rankItem{
		{Label: "Delete with its disk: gaming", Grave: true},
		{Label: "web", Terms: "server disk"},
		{Label: "Remove: web", Grave: true},
		{Label: "Connect: web", Terms: "ssh", Main: true},
	}
	for query, want := range map[string]int{"disk": 1, "delete gaming": 0, "ssh web": 3, "remove web": 2} {
		if got := rank(query, items); len(got) == 0 || got[0] != want {
			t.Errorf("rank(%q) = %v, want %d first", query, got, want)
		}
	}
}

// A name finds the thing before what can be done to its like.
func TestRankPutsThingsBeforeTheirActs(t *testing.T) {
	items := []rankItem{
		{Label: "Open: immich-redis", Main: true},
		{Label: "Log: immich-redis"},
		{Label: "immich-redis", Terms: "container", Thing: true},
		{Label: "a-very-long-name-of-an-immich-server", Terms: "container", Thing: true},
		{Label: "blog", Terms: "container", Thing: true},
	}
	for query, want := range map[string][]int{"immich": {2, 3}, "redis": {2}, "log": {1}, "log redis": {1}} {
		if got := rank(query, items); len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
			t.Errorf("rank(%q) = %v, want %v first", query, got, want)
		}
	}
}

// What is open comes first when no name is typed, and the name still wins.
func TestRankPrefersWhatIsOpen(t *testing.T) {
	items := []rankItem{
		{Label: "Take a snapshot: arch"},
		{Label: "Take a snapshot: a-much-longer-name", Here: true},
		{Label: "Delete with its disk: a-much-longer-name", Grave: true, Here: true},
		{Label: "disk-image", Terms: "container"},
	}
	for query, want := range map[string]int{"snapshot": 1, "snapshot arch": 0, "disk": 3} {
		if got := rank(query, items); len(got) == 0 || got[0] != want {
			t.Errorf("rank(%q) = %v, want %d first", query, got, want)
		}
	}
}

// The list on screen is what the reader looks at, so what it shows for the
// words is first. An act that is asked for by name still wins, and what only
// happened once is last.
func TestRankPutsThePageFirst(t *testing.T) {
	items := []rankItem{
		{Label: "db", Terms: "container", Thing: true},
		{Label: "db-primary", Terms: "server", Thing: true, Page: true},
		{Label: "Restart: db-primary", Terms: "server"},
		{Label: "db-primary is 93% full", Past: true},
		{Label: "nginx:1.27", Terms: "image", Kept: true},
		{Label: "web", Terms: "container nginx:1.27", Thing: true, Page: true},
		{Label: "Logs: nginx on web-1", Terms: "service"},
	}
	for query, want := range map[string][]int{"db": {1, 0}, "restart db": {2}, "nginx": {5, 6, 4}, "": {1, 5}, "93%": {3}, "logs": {6}, "nginx:1.27": {4, 5}} {
		if got := rank(query, items); len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
			t.Errorf("rank(%q) = %v, want %v first", query, got, want)
		}
	}
}

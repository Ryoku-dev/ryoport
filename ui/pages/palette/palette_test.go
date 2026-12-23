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

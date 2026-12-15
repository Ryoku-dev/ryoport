package fleet

import (
	"reflect"
	"testing"

	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
)

func TestQueryMatches(t *testing.T) {
	resource := model.Resource{
		Name:   "Mika-Server",
		Detail: "root@203.0.113.70:2222",
		Tags:   []string{"Production", "edge"},
	}
	tests := []struct {
		name  string
		query string
		want  bool
	}{
		{name: "empty", query: "", want: true},
		{name: "name ignores case", query: "mIkA", want: true},
		{name: "facts ignore case", query: "ROOT@203", want: true},
		{name: "tag ignores case", query: "DUCT", want: true},
		{name: "overlapping prefix", query: "server", want: true},
		{name: "missing", query: "console", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := queryMatches(resource, foldedRunes(test.query)); got != test.want {
				t.Fatalf("queryMatches(%q) = %v, want %v", test.query, got, test.want)
			}
		})
	}

	overlap := model.Resource{Name: "ababac"}
	if !queryMatches(overlap, foldedRunes("abac")) {
		t.Fatal("queryMatches did not resume at an overlapping prefix")
	}
}

func TestFilterResources(t *testing.T) {
	resources := []model.Resource{
		{ID: "machine:ubuntu", Kind: model.KindMachine, Name: "Ubuntu", Detail: "4 cores", Tags: []string{"work"}},
		{ID: "passthrough:gpu", Kind: model.KindPassthrough, Name: "win11-gpu", Detail: "Looking Glass"},
		{ID: "server:ally", Kind: model.KindServer, Name: "ally", Detail: "root@host", Tags: []string{"production"}},
		{ID: "console:router", Kind: model.KindConsole, Name: "router", Detail: "/dev/ttyUSB0"},
		{ID: "container:shop-web-1", Kind: model.KindContainer, Name: "shop-web-1", Detail: "nginx:1.27", Group: "shop"},
	}
	tests := []struct {
		name  string
		page  store.Page
		show  serverShow
		query string
		want  []model.ID
	}{
		{name: "machines include passthrough", page: store.PageMachines, want: []model.ID{"machine:ubuntu", "passthrough:gpu"}},
		{name: "servers include consoles", page: store.PageServers, want: []model.ID{"server:ally", "console:router"}},
		{name: "servers narrowed to SSH", page: store.PageServers, show: showSSH, want: []model.ID{"server:ally"}},
		{name: "servers narrowed to consoles", page: store.PageServers, show: showConsoles, want: []model.ID{"console:router"}},
		{name: "server facts query", page: store.PageServers, query: "ROOT@H", want: []model.ID{"server:ally"}},
		{name: "containers by project", page: store.PageContainers, query: "SHOP", want: []model.ID{"container:shop-web-1"}},
		{name: "query never leaks across sections", page: store.PageMachines, query: "production", want: nil},
		{name: "Home lists nothing", page: store.PageHome, want: nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := resourceIDs(filterResources(resources, test.page, test.show, test.query))
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("filterResources() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestGroupByProjectKeepsAStackTogether(t *testing.T) {
	groups := groupByProject([]model.Resource{
		{ID: "container:shop-worker", State: model.StateError, Group: "shop"},
		{ID: "container:shop-db", State: model.StateStopped, Group: "shop"},
		{ID: "container:shop-web", State: model.StateRunning, Group: "shop"},
		{ID: "container:redis", State: model.StateRunning},
		{ID: "container:blog-web", State: model.StateRunning, Group: "blog", Pinned: true},
	})
	var titles []string
	var ids [][]model.ID
	for _, group := range groups {
		titles = append(titles, group.Title)
		ids = append(ids, resourceIDs(group.Resources))
	}
	if want := []string{"Needs you", "Pinned", "shop", "Not in a project"}; !reflect.DeepEqual(titles, want) {
		t.Fatalf("titles = %v, want %v", titles, want)
	}
	want := [][]model.ID{{"container:shop-worker"}, {"container:blog-web"}, {"container:shop-web", "container:shop-db"}, {"container:redis"}}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("groups = %v, want %v", ids, want)
	}
}

func TestSectionSentence(t *testing.T) {
	snapshot := &store.Snapshot{Resources: []model.Resource{
		{Kind: model.KindMachine, State: model.StateRunning},
		{Kind: model.KindMachine, State: model.StateRunning},
		{Kind: model.KindPassthrough, State: model.StateError},
		{Kind: model.KindServer, State: model.StateOnline},
		{Kind: model.KindServer, State: model.StateOffline},
	}}
	text := func(page store.Page) (string, string) {
		spans, attention := sectionSentence(page, snapshot)
		var whole, amber string
		for i, span := range spans {
			whole += span.Text
			if i == attention {
				amber = span.Text
			}
		}
		return whole, amber
	}
	if whole, amber := text(store.PageMachines); whole != "2 running, 1 needs you." || amber != "1 needs you" {
		t.Fatalf("machines = %q, amber %q", whole, amber)
	}
	if whole, amber := text(store.PageServers); whole != "1 answering, 1 offline." || amber != "" {
		t.Fatalf("servers = %q, amber %q", whole, amber)
	}
}

func TestGroupResources(t *testing.T) {
	resources := []model.Resource{
		{ID: "machine:stopped", State: model.StateStopped},
		{ID: "machine:running", State: model.StateRunning},
		{ID: "server:failed", State: model.StateError},
		{ID: "machine:creating", State: model.StateCreating},
		{ID: "machine:pinned-running", State: model.StateRunning, Pinned: true},
	}
	tests := []struct {
		name      string
		resources []model.Resource
		wantKinds []groupKind
		wantIDs   [][]model.ID
	}{
		{
			name:      "fixed group order",
			resources: resources,
			wantKinds: []groupKind{groupNeeds, groupPinned, groupRunning, groupBecoming, groupStopped},
			wantIDs: [][]model.ID{
				{"server:failed"},
				{"machine:pinned-running"},
				{"machine:running"},
				{"machine:creating"},
				{"machine:stopped"},
			},
		},
		{
			name:      "empty groups hidden",
			resources: resources[1:2],
			wantKinds: []groupKind{groupRunning},
			wantIDs:   [][]model.ID{{"machine:running"}},
		},
		{name: "empty fleet", wantKinds: []groupKind{}, wantIDs: [][]model.ID{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			groups := groupResources(test.resources)
			gotKinds := make([]groupKind, len(groups))
			gotIDs := make([][]model.ID, len(groups))
			for i, group := range groups {
				gotKinds[i] = group.Kind
				gotIDs[i] = resourceIDs(group.Resources)
			}
			if !reflect.DeepEqual(gotKinds, test.wantKinds) {
				t.Fatalf("group kinds = %v, want %v", gotKinds, test.wantKinds)
			}
			if !reflect.DeepEqual(gotIDs, test.wantIDs) {
				t.Fatalf("group resources = %v, want %v", gotIDs, test.wantIDs)
			}
		})
	}
}

func TestPinnedNeedsYouStaysAheadOfPinnedStopped(t *testing.T) {
	groups := groupResources([]model.Resource{
		{ID: "server:auth", State: model.StateNeedsAuth, Pinned: true},
		{ID: "console:stopped", State: model.StateStopped, Pinned: true},
	})
	gotKinds := make([]groupKind, len(groups))
	gotIDs := make([][]model.ID, len(groups))
	for i, group := range groups {
		gotKinds[i] = group.Kind
		gotIDs[i] = resourceIDs(group.Resources)
	}
	if want := []groupKind{groupNeeds, groupPinned}; !reflect.DeepEqual(gotKinds, want) {
		t.Fatalf("group kinds = %v, want %v", gotKinds, want)
	}
	if want := [][]model.ID{{"server:auth"}, {"console:stopped"}}; !reflect.DeepEqual(gotIDs, want) {
		t.Fatalf("group resources = %v, want %v", gotIDs, want)
	}
}

func TestMoveSelection(t *testing.T) {
	resources := []model.Resource{{ID: "machine:a"}, {ID: "server:b"}, {ID: "console:c"}}
	tests := []struct {
		name    string
		rows    []model.Resource
		current model.ID
		delta   int
		want    model.ID
	}{
		{name: "down from none starts first", rows: resources, delta: 1, want: "machine:a"},
		{name: "up from none starts last", rows: resources, delta: -1, want: "console:c"},
		{name: "down", rows: resources, current: "machine:a", delta: 1, want: "server:b"},
		{name: "up", rows: resources, current: "console:c", delta: -1, want: "server:b"},
		{name: "top clamps", rows: resources, current: "machine:a", delta: -1, want: "machine:a"},
		{name: "bottom clamps", rows: resources, current: "console:c", delta: 1, want: "console:c"},
		{name: "missing current starts first", rows: resources, current: "server:gone", delta: 1, want: "machine:a"},
		{name: "empty", current: "server:b", delta: 1, want: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := moveSelection(test.rows, test.current, test.delta); got != test.want {
				t.Fatalf("moveSelection() = %q, want %q", got, test.want)
			}
		})
	}
}

func resourceIDs(resources []model.Resource) []model.ID {
	if len(resources) == 0 {
		return nil
	}
	ids := make([]model.ID, len(resources))
	for i := range resources {
		ids[i] = resources[i].ID
	}
	return ids
}

// A group's rows join one another and a header starts a new run, so in Material each group of
// the list is one segmented run.
func TestJoinsFollowTheGroups(t *testing.T) {
	head, row := listEntry{kind: entryHeader}, listEntry{kind: entryResource}
	entries := []listEntry{head, row, row, row, head, row}
	want := map[int][2]bool{1: {false, true}, 2: {true, true}, 3: {true, false}, 5: {false, false}}
	for i, w := range want {
		if above, below := joins(entries, i); above != w[0] || below != w[1] {
			t.Errorf("entry %d joins above %v below %v, want %v %v", i, above, below, w[0], w[1])
		}
	}
}

package fleet

import (
	"image"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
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

func TestRowsOf(t *testing.T) {
	resources := []model.Resource{
		{ID: "machine:ubuntu", Kind: model.KindMachine, Name: "Ubuntu", Tags: []string{"work"}},
		{ID: "passthrough:gpu", Kind: model.KindPassthrough, Name: "win11-gpu"},
		{ID: "server:ally", Kind: model.KindServer, Name: "ally", Detail: "root@host", Tags: []string{"production"}},
		{ID: "console:router", Kind: model.KindConsole, Name: "router"},
		{ID: "container:shop-web-1", Kind: model.KindContainer, Name: "shop-web-1", Group: "shop"},
	}
	for _, test := range []struct {
		name  string
		page  store.Page
		query string
		want  []model.ID
	}{
		{"machines include passthrough", store.PageMachines, "", []model.ID{"machine:ubuntu", "passthrough:gpu"}},
		{"servers include consoles", store.PageServers, "", []model.ID{"server:ally", "console:router"}},
		{"by address", store.PageServers, "ROOT@H", []model.ID{"server:ally"}},
		{"by project", store.PageContainers, "SHOP", []model.ID{"container:shop-web-1"}},
		{"never across sections", store.PageMachines, "production", nil},
		{"Home lists nothing", store.PageHome, "", nil},
	} {
		if got := ids(rowsOf(resources, test.page, test.query)); !slices.Equal(got, test.want) {
			t.Errorf("%s: rowsOf() = %v, want %v", test.name, got, test.want)
		}
	}
}

func titlesAndIDs(groups []Group) (titles []string, all [][]model.ID) {
	for _, g := range groups {
		titles = append(titles, g.Title)
		all = append(all, ids(g.Rows))
	}
	return titles, all
}

// A stack stays together, in the same order, whatever each of its containers
// does: a row that jumps away while it restarts cannot be clicked.
func TestContainersKeepTheirPlace(t *testing.T) {
	rows := []model.Resource{
		{ID: "container:shop-worker", Name: "shop-worker", Kind: model.KindContainer, State: model.StateRunning, Group: "shop"},
		{ID: "container:shop-db", Name: "shop-db", Kind: model.KindContainer, State: model.StateStopped, Group: "shop"},
		{ID: "container:redis", Name: "redis", Kind: model.KindContainer, State: model.StateRunning},
		{ID: "container:blog-web", Name: "blog-web", Kind: model.KindContainer, State: model.StateRunning, Group: "blog", Pinned: true},
	}
	before := groupRows(store.PageContainers, rows)
	titles, all := titlesAndIDs(before)
	if want := []string{"Pinned", "shop", "Not in a project"}; !slices.Equal(titles, want) {
		t.Fatalf("titles = %v, want %v", titles, want)
	}
	if want := []model.ID{"container:shop-db", "container:shop-worker"}; !slices.Equal(all[1], want) || before[1].Project != "shop" {
		t.Fatalf("shop = %v (project %q), want %v", all[1], before[1].Project, want)
	}
	rows[0].State = model.StateError
	if _, after := titlesAndIDs(groupRows(store.PageContainers, rows)); !reflect.DeepEqual(after, all) {
		t.Fatalf("rows moved from %v to %v when a container failed", all, after)
	}
}

func TestMachinesAndServersGroups(t *testing.T) {
	titles, _ := titlesAndIDs(groupRows(store.PageMachines, []model.Resource{
		{ID: "machine:a", State: model.StateStopped, Kind: model.KindMachine}, {ID: "machine:b", State: model.StateRunning, Kind: model.KindMachine},
	}))
	if want := []string{"Running", "Stopped"}; !slices.Equal(titles, want) {
		t.Errorf("machines = %v, want %v", titles, want)
	}
	titles, _ = titlesAndIDs(groupRows(store.PageServers, []model.Resource{
		{ID: "console:r", Kind: model.KindConsole}, {ID: "server:z", Kind: model.KindServer}, {ID: "server:y", Kind: model.KindServer, Group: "Work"},
	}))
	if want := []string{"Work", "No group", "Consoles"}; !slices.Equal(titles, want) {
		t.Errorf("servers = %v, want %v", titles, want)
	}
}

func TestSortRowsPutsUnknownLast(t *testing.T) {
	load := map[model.ID]float64{"server:a": .2, "server:c": .9}
	by := column{of: func(_ *env.Env, r model.Resource) cell {
		if v, ok := load[r.ID]; ok {
			return share(v)
		}
		return cell{meter: -1}
	}}
	rows := []model.Resource{{ID: "server:a", Name: "a"}, {ID: "server:b", Name: "b"}, {ID: "server:c", Name: "c"}}
	if got, want := ids(sortRows(nil, rows, by, true)), []model.ID{"server:c", "server:a", "server:b"}; !slices.Equal(got, want) {
		t.Errorf("most first = %v, want %v", got, want)
	}
	if got, want := ids(sortRows(nil, rows, by, false)), []model.ID{"server:a", "server:c", "server:b"}; !slices.Equal(got, want) {
		t.Errorf("least first = %v, want %v", got, want)
	}
}

func TestSectionSentence(t *testing.T) {
	snapshot := &store.Snapshot{Resources: []model.Resource{
		{Kind: model.KindMachine, State: model.StateRunning}, {Kind: model.KindMachine, State: model.StateStopped},
		{Kind: model.KindPassthrough, State: model.StateError},
		{Kind: model.KindServer, State: model.StateOnline}, {Kind: model.KindServer, State: model.StateOnline},
		{Kind: model.KindConsole, State: model.StateOffline},
	}}
	for page, want := range map[store.Page]string{
		store.PageMachines: "1 of 3 running, 1 needs you",
		store.PageServers:  "2 of 2 up",
	} {
		how := sectionSentence(page, snapshot)
		if got := how.text + how.alarm; got != want {
			t.Errorf("%s = %q, want %q", page, got, want)
		}
	}
}

func ids(resources []model.Resource) []model.ID {
	var out []model.ID
	for _, r := range resources {
		out = append(out, r.ID)
	}
	return out
}

func TestProjectCountNamesWhatIsWrong(t *testing.T) {
	row := func(state model.State) model.Resource {
		return model.Resource{Kind: model.KindContainer, State: state}
	}
	rows := []model.Resource{row(model.StateRunning), row(model.StateDegraded), row(model.StateError)}
	if got, tone := ProjectCount(rows); got != "2 of 3 running, 1 unhealthy, 1 failed" || tone != model.ToneAttention {
		t.Errorf("got %q, %v", got, tone)
	}
	if got, tone := ProjectCount(append(rows, row(model.StateStopping))); got != "Stopping" || tone != model.ToneBusy {
		t.Errorf("got %q, %v while one stops", got, tone)
	}
}

func TestHeldKeepsTilesUnderThePointer(t *testing.T) {
	rows := func(names ...model.ID) (out []model.Resource) {
		for _, name := range names {
			out = append(out, model.Resource{ID: name})
		}
		return out
	}
	names := func(rows []model.Resource) (out string) {
		for _, r := range rows {
			out += string(r.ID)
		}
		return out
	}
	if got := names(held(rows("b", "a", "c"), []model.ID{"a", "b", "c"})); got != "abc" {
		t.Errorf("one that started moved to %q", got)
	}
	if got := names(held(rows("b", "a", "d"), []model.ID{"a", "b", "c"})); got != "bad" {
		t.Errorf("a new one is not where it belongs: %q", got)
	}
}

type quietOps struct{ store.Ops }

func (quietOps) RefreshStorage() {}

func TestChoiceAndFilterEndWithTheirList(t *testing.T) {
	e := homeFixture()
	e.Nav.Page = store.PageContainers
	e.Snap.Host.Containers.Reachable = true
	e.Snap.Loaded = map[store.Source]bool{sectionSource(store.PageContainers): true}
	e.Ops = quietOps{}
	view, router := New(store.PageContainers), new(input.Router)
	draw := func(what func(layout.Context, *env.Env) layout.Dimensions) {
		var ops op.Ops
		what(layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(1200, 800)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: e.Now, Source: router.Source()}, e)
		router.Frame(&ops)
	}
	choose := func() { e.Nav.Marked = map[model.ID]bool{"container:web": true} }
	choose()
	draw(view.Layout)
	if len(e.Nav.Marked) != 1 {
		t.Fatal("the choice is gone while its container shows")
	}
	e.Nav.SetTab(env.EngineTab, shelfImages)
	draw(view.Layout)
	if len(e.Nav.Marked) != 0 {
		t.Fatal("a container stays chosen on the Images tab")
	}
	e.Nav.SetTab(env.EngineTab, "")
	choose()
	e.Snap.Resources = e.Snap.Resources[1:]
	draw(view.Layout)
	if len(e.Nav.Marked) != 0 {
		t.Fatal("a removed container stays chosen")
	}
	view.chip = 3
	e.Nav.Open(env.Draft{Kind: env.DraftContainer})
	draw(view.Beside)
	if view.chip != 0 {
		t.Fatal("the list beside a new container shows only problems")
	}
}

// Containers stand taller only while every stack still fits the page.
func TestBlocksGrowOnlyWhileAllFit(t *testing.T) {
	of := func(sizes ...int) []Group {
		var out []Group
		for _, n := range sizes {
			out = append(out, Group{Rows: make([]model.Resource, n)})
		}
		return out
	}
	for _, c := range []struct {
		sizes        []int
		across       int
		room, expect unit.Dp
	}{
		{[]int{4, 4, 3, 2, 4}, 5, 600, blockMost},
		{[]int{5, 1}, 5, 600, (600-64)/unit.Dp(5) - 4},
		{[]int{12, 1}, 5, 600, blockLeast},
		{[]int{4, 4}, 1, 600, blockLeast},
		{nil, 5, 600, blockLeast},
	} {
		if got := blockFor(of(c.sizes...), c.across, c.room); got != c.expect {
			t.Errorf("%v across %d in %v: %v, not %v", c.sizes, c.across, c.room, got, c.expect)
		}
	}
}

// A pinned row leaves its group's title but not the group.
func TestGroupFilterKeepsPinnedRows(t *testing.T) {
	server := func(name, group string, pinned bool) model.Resource {
		return model.Resource{ID: model.NewID(model.KindServer, name), Kind: model.KindServer, Name: name, Group: group, Pinned: pinned}
	}
	e := &env.Env{Nav: new(env.Nav), Snap: &store.Snapshot{Resources: []model.Resource{server("web", "Production", true), server("db", "Production", false), server("nas", "Home", false), server("pi", "", false)}}}
	v := New(store.PageServers)
	if got := groupsOf(v.page, e.Snap.Resources); !slices.Equal(got, []string{"Home", "Production"}) {
		t.Fatal(got)
	}
	for _, act := range v.groupActs([]string{"Home", "Production"}) {
		if act.Label == "Production" {
			act.Run()
		}
	}
	if got := v.found(e, ""); len(got) != 2 {
		t.Fatalf("Production shows %d of its 2 servers", len(got))
	}
	e.Snap.Resources = e.Snap.Resources[2:]
	if got := v.found(e, ""); len(got) != 2 || v.group != "" {
		t.Fatalf("a group that is gone still narrows the list: %d, %q", len(got), v.group)
	}
}

// A press in the middle of a container opens it: what appears under the
// pointer there once stopped it instead. What stands over it goes with the
// pointer, also when the page was left meanwhile.
func TestNothingAppearsUnderAPressOnAContainer(t *testing.T) {
	e := homeFixture()
	e.Nav.Page = store.PageContainers
	e.Snap.Host.Containers.Reachable = true
	e.Snap.Loaded = map[store.Source]bool{sectionSource(store.PageContainers): true}
	e.Snap.Containers = map[string]*store.Container{"job0": {Container: docker.Container{Name: "job0", State: "running"}}}
	for i := range 9 { // many, so that each has one line
		name := "job" + strconv.Itoa(i)
		e.Snap.Resources = append(e.Snap.Resources, model.Resource{ID: model.NewID(model.KindContainer, name), Kind: model.KindContainer, Name: name, State: model.StateRunning, Group: "shop"})
	}
	e.Ops = quietOps{}
	view, router := New(store.PageContainers), new(input.Router)
	draw := func() (job image.Rectangle, over []image.Rectangle) {
		var ops op.Ops
		e.Frame++
		e.Now = e.Now.Add(2 * time.Second)
		view.Layout(layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(860, 700)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: e.Now, Source: router.Source()}, e)
		router.Frame(&ops)
		for _, node := range router.AppendSemantics(nil) {
			switch {
			case node.Desc.Label == "job0, Running":
				job = node.Desc.Bounds
			case node.Desc.Class == semantic.Button && node.Desc.Bounds != job && node.Desc.Bounds.In(job):
				over = append(over, node.Desc.Bounds)
			}
		}
		return job, over
	}
	draw()
	job, _ := draw()
	middle := job.Min.Add(job.Size().Div(2))
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(middle.X), float32(middle.Y))})
	draw()
	draw()
	_, over := draw()
	if len(over) == 0 {
		t.Fatal("nothing shows over the container under the pointer")
	}
	for _, button := range over {
		if middle.In(button) {
			t.Errorf("a button at %v lies on the middle of %v", button, job)
		}
	}
	e.Frame += 5 // another page
	router = new(input.Router)
	draw()
	draw()
	if _, over := draw(); len(over) != 0 {
		t.Errorf("%d buttons stay over a container the pointer has left", len(over))
	}
}

// What is opened from elsewhere is in the list beside it, whatever the list
// was narrowed to; what the filter let in may change and stay.
func TestOpeningWhatAFilterHidesDropsIt(t *testing.T) {
	e := &env.Env{Nav: &env.Nav{Page: store.PageContainers}, Snap: &store.Snapshot{Resources: []model.Resource{
		{ID: "container-on:web-1/docker/caddy", Kind: model.KindHostedContainer, Name: "caddy", Host: "web-1", State: model.StateRunning},
		{ID: "container-on:nas/docker/paperless", Kind: model.KindHostedContainer, Name: "paperless", Host: "nas", State: model.StateRunning},
	}}}
	v := New(store.PageContainers)
	v.group, v.chip = "On web-1", 1
	e.Nav.Selected = "container-on:web-1/docker/caddy"
	v.follow(e)
	e.Snap.Resources[0].State = model.StateStopped
	if v.follow(e); v.group != "On web-1" || v.chip != 1 {
		t.Fatalf("the filter went to %q, %d while the same thing was open", v.group, v.chip)
	}
	e.Nav.Selected = "container-on:nas/docker/paperless"
	if v.follow(e); v.group != "" || v.chip != 0 {
		t.Fatalf("still narrowed to %q, %d beside a container it hides", v.group, v.chip)
	}
	if v.kept == nil || v.kept.group != "On web-1" || v.kept.chip != 1 {
		t.Errorf("kept %+v for the way back", v.kept)
	}
}

func TestServersComeBeforeProjectsAmongGroups(t *testing.T) {
	got := groupsOf(store.PageContainers, []model.Resource{
		{Kind: model.KindContainer, Group: "immich"}, {Kind: model.KindContainer, Group: "shop"},
		{Kind: model.KindHostedContainer, Host: "web-1"}, {Kind: model.KindHostedContainer, Host: "nas"},
	})
	if want := []string{here, "On nas", "On web-1", "immich", "shop"}; !slices.Equal(got, want) {
		t.Errorf("groups %q, want %q", got, want)
	}
}

func TestBandAtFindsTheLine(t *testing.T) {
	bands := []band{{count: 4, across: 3}, {from: 4, count: 7, across: 5}}
	for line, want := range [][2]int{{0, 0}, {0, 1}, {4, 0}, {4, 1}} {
		if b, at := bandAt(bands, line); b.from != want[0] || at != want[1] {
			t.Errorf("line %d is line %d of the band from %d, want %v", line, at, b.from, want)
		}
	}
}

func TestRowsStayInTheirGroupUnderThePointer(t *testing.T) {
	a := model.Resource{ID: "machine:a", Kind: model.KindMachine, Name: "a", State: model.StateRunning}
	b := model.Resource{ID: "machine:b", Kind: model.KindMachine, Name: "b", State: model.StateStopped}
	table := &Table{Page: store.PageMachines, Embedded: true}
	table.fill(nil, groupRows(store.PageMachines, []model.Resource{a, b}))
	b.State = model.StateRunning
	got := stay(groupRows(store.PageMachines, []model.Resource{a, b}), table.entries)
	if len(got) != 2 || len(got[1].Rows) != 1 || got[1].Rows[0].ID != b.ID || got[1].Rows[0].State != model.StateRunning {
		t.Errorf("a machine that started went elsewhere: %+v", got)
	}
	if got = stay(groupRows(store.PageMachines, []model.Resource{a}), table.entries); len(got) != 1 {
		t.Errorf("a machine that is gone is still held: %+v", got)
	}
}

// Starting a machine takes its Start button away, and the next one's was then
// under the pointer: a second click started that too.
func TestARowStaysUnderTheClickThatStartsIt(t *testing.T) {
	e := homeFixture()
	e.Nav.Page, e.Ops = store.PageMachines, quietOps{}
	list := []model.Resource{
		{ID: "machine:a", Kind: model.KindMachine, Name: "a", State: model.StateRunning},
		{ID: "machine:b", Kind: model.KindMachine, Name: "b", State: model.StateStopped},
		{ID: "machine:c", Kind: model.KindMachine, Name: "c", State: model.StateStopped},
	}
	e.Snap.Resources = list
	e.Snap.Machines = map[string]*store.Machine{"a": {}, "b": {}, "c": {}}
	e.Snap.Host.Engine.Ready = true
	table, router := &Table{Page: store.PageMachines, Embedded: true}, new(input.Router)
	draw := func() (starts []image.Rectangle) {
		var ops op.Ops
		e.Frame++
		e.Now = e.Now.Add(time.Second)
		table.Layout(layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(1200, 700)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: e.Now, Source: router.Source()}, e, groupRows(store.PageMachines, list))
		router.Frame(&ops)
		for _, node := range router.AppendSemantics(nil) {
			if node.Desc.Class == semantic.Button && node.Desc.Description == "Start" {
				starts = append(starts, node.Desc.Bounds)
			}
		}
		return starts
	}
	draw()
	starts := draw()
	if len(starts) != 2 {
		t.Fatalf("%d Start buttons for two machines that are off", len(starts))
	}
	on := starts[0].Min.Add(starts[0].Size().Div(2))
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(on.X), float32(on.Y))})
	draw()
	draw()
	for _, state := range []model.State{model.StateStarting, model.StateRunning} {
		list[1].State = state
		for range 6 {
			for _, start := range draw() {
				if on.In(start) {
					t.Fatalf("another machine's Start is under the pointer once it is %v", state)
				}
			}
		}
		if table.entries[3].r.ID != "machine:b" && table.entries[4].r.ID != "machine:b" {
			t.Errorf("the row left the pointer once %v", state)
		}
	}
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(5, 690)})
	for range 5 {
		draw()
	}
	if table.entries[2].r.ID != "machine:b" {
		t.Error("the row stays after the pointer went")
	}
}

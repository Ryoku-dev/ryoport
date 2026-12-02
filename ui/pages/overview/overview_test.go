package overview

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
)

func TestFleetProofUsesSnapshotCounts(t *testing.T) {
	snapshot := &store.Snapshot{
		Resources: []model.Resource{
			{Kind: model.KindServer, State: model.StateOnline},
			{Kind: model.KindServer, State: model.StateOffline},
			{Kind: model.KindMachine, State: model.StateRunning},
			{Kind: model.KindMachine, State: model.StateStopped},
			{Kind: model.KindConsole, State: model.StateOnline},
			{Kind: model.KindContainer, State: model.StateRunning},
			{Kind: model.KindContainer, State: model.StateStopped},
		},
	}
	got := fleetProof(snapshot)
	want := "1 of 2 servers up, 1 machine stopped, 1 of 1 console reachable, 1 of 2 containers running."
	if got != want {
		t.Fatalf("fleetProof() = %q, want %q", got, want)
	}
}

func TestElideNameStopsAtWordBoundary(t *testing.T) {
	if got := elideName("production server in west rack", 20); got != "production server…" {
		t.Fatalf("elideName() = %q", got)
	}
	if got := elideName("production-eu-west-backup", 18); got != "production-eu…" {
		t.Fatalf("elideName() at hyphen = %q", got)
	}
	const unbroken = "averylongunbrokenmachinename"
	if got := elideName(unbroken, 12); got != unbroken {
		t.Fatalf("unbroken name lost meaning: %q", got)
	}
}

func TestRunningNowIncludesReachableResources(t *testing.T) {
	tests := []struct {
		resource model.Resource
		want     bool
	}{
		{model.Resource{Kind: model.KindMachine, State: model.StateRunning}, true},
		{model.Resource{Kind: model.KindPassthrough, State: model.StateRunning}, true},
		{model.Resource{Kind: model.KindServer, State: model.StateDegraded}, true},
		{model.Resource{Kind: model.KindConsole, State: model.StateOnline}, true},
		{model.Resource{Kind: model.KindContainer, State: model.StateRunning}, true},
		{model.Resource{Kind: model.KindContainer, State: model.StatePaused}, false},
		{model.Resource{Kind: model.KindMachine, State: model.StateStopped}, false},
		{model.Resource{Kind: model.KindServer, State: model.StateNeedsAuth}, false},
	}
	for _, test := range tests {
		if got := runningNow(test.resource); got != test.want {
			t.Fatalf("runningNow(%s, %s) = %v, want %v", test.resource.Kind, test.resource.State, got, test.want)
		}
	}
}

func TestSumSeriesLinesUpAtNow(t *testing.T) {
	at := time.Unix(100, 0)
	long, short := model.NewSeries(8), model.NewSeries(8)
	for i, v := range []float64{.1, .2, .3} {
		long.Push(v, at.Add(time.Duration(i)*time.Second))
	}
	short.Push(.5, at)
	short.Push(.5, at.Add(time.Second))
	sum, peak := sumSeries([]*model.Series{long, short})
	if len(sum) != 3 || sum[0] != .1 || sum[2] != .8 || peak != .8 {
		t.Fatalf("sumSeries() = %v, peak %v", sum, peak)
	}
}

// homeFixture is a fleet with something in every block of Home.
func homeFixture() (*env.Env, *env.Nav) {
	at := time.Unix(1_700_000_000, 0)
	cpu := model.NewSeries(10)
	for i := range 5 {
		cpu.Push(float64(i)/10, at.Add(time.Duration(i)*time.Second))
	}
	web := model.NewID(model.KindContainer, "web")
	snapshot := &store.Snapshot{
		Rev:  1,
		Host: store.Host{Containers: docker.Caps{Installed: true, Reachable: true}},
		Resources: []model.Resource{
			{ID: "machine:debian", Kind: model.KindMachine, Name: "debian", State: model.StateRunning, Primary: model.VerbOpen, Pinned: true},
			{ID: "machine:arch", Kind: model.KindMachine, Name: "arch", State: model.StateStopped, Primary: model.VerbStart},
			{ID: "server:ally", Kind: model.KindServer, Name: "ally", State: model.StateOnline, Primary: model.VerbConnect},
			{ID: "server:mika", Kind: model.KindServer, Name: "mika", State: model.StateNeedsAuth, Primary: model.VerbSetPass},
			{ID: web, Kind: model.KindContainer, Name: "web", State: model.StateRunning, Primary: model.VerbConnect, Group: "shop"},
		},
		Metrics: map[model.ID]map[model.Metric]*model.Series{web: {model.MetricCPU: cpu}, "machine:debian": {model.MetricCPU: cpu}},
		Alerts:  []model.Alert{{ID: "engine", Severity: model.SeverityWarn, Title: "KVM is unavailable", Fix: model.FixEnableKVM}},
		Events:  []model.Event{{Text: "Started debian", Target: "machine:debian", At: at, Level: model.EventOK}},
		HostStats: store.HostStats{CPUFraction: .2, CPUValid: true, Cores: 8, MemoryUsed: 4 << 30, MemoryTotal: 16 << 30,
			VMDiskFree: 100 << 30, VMDiskTotal: 500 << 30, SampledAt: at, CPUHistory: cpu, MemoryHistory: cpu},
	}
	nav := &env.Nav{Page: store.PageHome}
	th := theme.New(palette.FromPalette(palette.Load(palette.Dark), palette.Look{}))
	return &env.Env{Th: th, Snap: snapshot, Nav: nav, Now: at.Add(time.Minute), Visible: true}, nav
}

// frame lays Home out width dp wide at one pixel per dp and hands the
// result to the router.
func frame(router *input.Router, home *Home, e *env.Env, width int) {
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Constraints: layout.Exact(image.Pt(width, 2400)),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Now:         e.Now,
		Source:      router.Source(),
	}
	home.Layout(gtx, e)
	router.Frame(&ops)
}

// buttons are the laid out buttons; AppendSemantics lists every node once.
func buttons(router *input.Router) []input.SemanticDesc {
	var found []input.SemanticDesc
	for _, node := range router.AppendSemantics(nil) {
		if node.Desc.Class == semantic.Button && !node.Desc.Bounds.Empty() {
			found = append(found, node.Desc)
		}
	}
	return found
}

func TestHomeLaysOutWithoutOverlap(t *testing.T) {
	for _, width := range []int{640, 900, 1400} {
		e, _ := homeFixture()
		home := NewHome()
		var router input.Router
		frame(&router, home, e, width)
		found := buttons(&router)
		if len(found) < 6 {
			t.Fatalf("%d dp: only %d buttons laid out", width, len(found))
		}
		for i, a := range found {
			if a.Bounds.Min.X < 0 || a.Bounds.Max.X > width {
				t.Errorf("%d dp: %q at %v leaves the window", width, a.Label, a.Bounds)
			}
			for _, b := range found[i+1:] {
				if a.Bounds.Overlaps(b.Bounds) {
					t.Errorf("%d dp: %q %v overlaps %q %v", width, a.Label, a.Bounds, b.Label, b.Bounds)
				}
			}
		}
	}
}

func click(router *input.Router, home *Home, e *env.Env, width int, label string) bool {
	for _, button := range buttons(router) {
		if button.Label != label {
			continue
		}
		center := button.Bounds.Min.Add(button.Bounds.Max).Div(2)
		at := f32.Pt(float32(center.X), float32(center.Y))
		router.Queue(
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at},
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
		)
		frame(router, home, e, width)
		return true
	}
	return false
}

func TestHomeTilesAndRowsLandInTheirSection(t *testing.T) {
	e, nav := homeFixture()
	home := NewHome()
	var router input.Router
	frame(&router, home, e, 1400)

	if !click(&router, home, e, 1400, "Servers") {
		t.Fatal("no Servers tile to click")
	}
	if nav.Page != store.PageServers || nav.Selected != "" {
		t.Fatalf("the Servers tile went to %s with %q open", nav.Page, nav.Selected)
	}

	nav.Go(store.PageHome)
	frame(&router, home, e, 1400)
	if !click(&router, home, e, 1400, "web") {
		t.Fatal("no running row for web")
	}
	if nav.Page != store.PageContainers || nav.Selected != "container:web" {
		t.Fatalf("the web row went to %s with %q open", nav.Page, nav.Selected)
	}
}

func TestHomeSaysAllGoodOnlyWhenNothingNeedsYou(t *testing.T) {
	e, _ := homeFixture()
	if items := attention(e.Snap, nil); len(items) != 2 {
		t.Fatalf("attention() = %d items, want the alert and the server waiting for a password", len(items))
	}
	e.Snap.Alerts = nil
	e.Snap.Resources = e.Snap.Resources[:3]
	if items := attention(e.Snap, nil); len(items) != 0 {
		t.Fatalf("attention() = %v, want none", items)
	}
}

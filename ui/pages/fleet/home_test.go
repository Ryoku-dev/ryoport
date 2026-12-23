package fleet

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
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
)

func homeFixture() *env.Env {
	at := time.Unix(1_700_000_000, 0)
	snapshot := &store.Snapshot{
		Rev: 1,
		Resources: []model.Resource{
			{ID: "container:web", Kind: model.KindContainer, Name: "web", State: model.StateRunning, Group: "shop"},
			{ID: "machine:debian", Kind: model.KindMachine, Name: "debian", State: model.StateRunning, Pinned: true},
			{ID: "machine:arch", Kind: model.KindMachine, Name: "arch", State: model.StateStopped},
			{ID: "server:mika", Kind: model.KindServer, Name: "mika", State: model.StateNeedsAuth},
			{ID: "server:dune", Kind: model.KindServer, Name: "dune", State: model.StateOffline},
			{ID: "server:ally", Kind: model.KindServer, Name: "ally", State: model.StateOnline},
		},
		Alerts: []model.Alert{{ID: "kvm-unavailable", Severity: model.SeverityWarn, Title: "KVM is unavailable", Fix: model.FixEnableKVM}},
		Events: []model.Event{{Text: "Started debian", Target: "machine:debian", At: at, Level: model.EventOK}},
	}
	th := theme.New(palette.FromPalette(palette.Load(palette.Dark), palette.Look{}))
	return &env.Env{Th: th, Snap: snapshot, Nav: &env.Nav{Page: store.PageHome}, Now: at.Add(time.Minute), Visible: true}
}

func homeFrame(router *input.Router, home *Home, e *env.Env, width int) []input.SemanticDesc {
	var ops op.Ops
	home.Layout(layout.Context{
		Ops: &ops, Constraints: layout.Exact(image.Pt(width, 1000)),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: e.Now, Source: router.Source(),
	}, e)
	router.Frame(&ops)
	var found []input.SemanticDesc
	for _, node := range router.AppendSemantics(nil) {
		if node.Desc.Class == semantic.Button && !node.Desc.Bounds.Empty() {
			found = append(found, node.Desc)
		}
	}
	return found
}

func TestHomeListsAllThatNeedsYouAndOpensARow(t *testing.T) {
	for _, width := range []int{480, 900, 1400} {
		e := homeFixture()
		if needs := homeAttention(e); len(needs) != 3 {
			t.Fatalf("%d things need you, want the engine, mika and dune", len(needs))
		}
		home, router := NewHome(), new(input.Router)
		homeFrame(router, home, e, width)
		var at image.Point
		for _, button := range homeFrame(router, home, e, width) {
			if button.Bounds.Min.X < 0 || button.Bounds.Max.X > width {
				t.Errorf("%d dp: %q at %v leaves the window", width, button.Label, button.Bounds)
			}
			if button.Label == "web, Running" {
				at = button.Bounds.Min.Add(image.Pt(60, 10))
			}
		}
		if at == (image.Point{}) {
			t.Fatalf("%d dp: no row for web", width)
		}
		spot := f32.Pt(float32(at.X), float32(at.Y))
		router.Queue(
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: spot},
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: spot},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: spot},
		)
		homeFrame(router, home, e, width)
		if e.Nav.Page != store.PageContainers || e.Nav.Selected != "container:web" {
			t.Fatalf("%d dp: the web row went to %s with %q open", width, e.Nav.Page, e.Nav.Selected)
		}
	}
}

func TestHomeGroups(t *testing.T) {
	want := map[string][]model.ID{
		"Pinned": {"machine:debian"}, "Servers": {"server:ally"}, "Containers": {"container:web"},
		"Not running": {"machine:arch", "server:dune", "server:mika"},
	}
	groups := homeGroups(homeFixture().Snap.Resources)
	if len(groups) != len(want) {
		t.Fatalf("%d groups, want %d", len(groups), len(want))
	}
	for _, g := range groups {
		got := ids(g.Rows)
		if len(got) != len(want[g.Title]) {
			t.Fatalf("%s = %v", g.Title, got)
		}
		for i := range got {
			if got[i] != want[g.Title][i] {
				t.Errorf("%s = %v, want %v", g.Title, got, want[g.Title])
			}
		}
	}
}

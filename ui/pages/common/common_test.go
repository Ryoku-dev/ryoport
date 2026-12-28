package common

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/qmp"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
)

func TestStateWords(t *testing.T) {
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	cpu := 12.4
	uptime := int64(3*time.Hour/time.Second + 12*time.Minute/time.Second)
	tests := []struct {
		name      string
		resource  model.Resource
		snapshot  *store.Snapshot
		wantClaim string
		wantProof string
	}{
		{
			name:      "online server",
			resource:  model.Resource{ID: model.NewID(model.KindServer, "ally"), Kind: model.KindServer, State: model.StateOnline},
			snapshot:  &store.Snapshot{Servers: map[string]*store.Server{"ally": {Reach: &remote.Reach{Up: true, SSHUp: true, RTTMs: 23}}}},
			wantClaim: "Online",
			wantProof: "23 ms",
		},
		{
			name:      "server needs attention",
			resource:  model.Resource{ID: model.NewID(model.KindServer, "mika"), Kind: model.KindServer, State: model.StateNeedsAuth, Updated: now.Add(-2 * time.Minute)},
			snapshot:  &store.Snapshot{Servers: map[string]*store.Server{"mika": {}}},
			wantClaim: "Needs password",
		},
		{
			name:      "running machine CPU",
			resource:  model.Resource{ID: model.NewID(model.KindMachine, "ubuntu"), Kind: model.KindMachine, State: model.StateRunning},
			snapshot:  &store.Snapshot{Machines: map[string]*store.Machine{"ubuntu": {Stats: &qmp.Stats{HostCPUPct: &cpu}}}},
			wantClaim: "Running",
			wantProof: "12%",
		},
		{
			name:      "running machine uptime",
			resource:  model.Resource{ID: model.NewID(model.KindMachine, "fedora"), Kind: model.KindMachine, State: model.StateRunning},
			snapshot:  &store.Snapshot{Machines: map[string]*store.Machine{"fedora": {Stats: &qmp.Stats{UptimeS: &uptime}}}},
			wantClaim: "Running",
			wantProof: "3 h 12 min",
		},
		{
			name:      "stopped machine",
			resource:  model.Resource{ID: model.NewID(model.KindMachine, "windows"), Kind: model.KindMachine, State: model.StateStopped, Updated: now.Add(-2 * time.Hour)},
			snapshot:  &store.Snapshot{},
			wantClaim: "Stopped",
			wantProof: "",
		},
		{
			name:      "machine job",
			resource:  model.Resource{ID: model.NewID(model.KindMachine, "debian"), Kind: model.KindMachine, State: model.StateCreating},
			snapshot:  &store.Snapshot{Jobs: []model.Job{{Target: model.NewID(model.KindMachine, "debian"), State: model.JobRunning, Progress: 0.25, Done: 60, Total: 240, Rate: 1}}},
			wantClaim: "Creating 25%",
			wantProof: "1 B/s",
		},
		{
			name:      "ready console",
			resource:  model.Resource{ID: model.NewID(model.KindConsole, "router"), Kind: model.KindConsole, State: model.StateOnline},
			snapshot:  &store.Snapshot{},
			wantClaim: "Ready",
		},
		{
			name:      "stopped passthrough",
			resource:  model.Resource{ID: model.NewID(model.KindPassthrough, "gpu"), Kind: model.KindPassthrough, State: model.StateStopped},
			snapshot:  &store.Snapshot{},
			wantClaim: "Stopped",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotClaim, gotProof := StateWords(&env.Env{Snap: test.snapshot, Now: now}, test.resource)
			if gotClaim != test.wantClaim || gotProof != test.wantProof {
				t.Fatalf("StateWords() = (%q, %q), want (%q, %q)", gotClaim, gotProof, test.wantClaim, test.wantProof)
			}
		})
	}
}

func TestBecomingWords(t *testing.T) {
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	id := model.NewID(model.KindMachine, "fedora")
	const gib = int64(1024 * 1024 * 1024)
	resource := model.Resource{ID: id, Kind: model.KindMachine, State: model.StateCreating, Detail: "Downloading"}
	snapshot := &store.Snapshot{Jobs: []model.Job{{
		Target:   id,
		State:    model.JobRunning,
		Progress: 0.62,
		Done:     14 * gib / 10,
		Total:    23 * gib / 10,
		Rate:     12 * 1024 * 1024,
		Started:  now.Add(-5 * time.Minute),
	}}}

	facts, claim, proof, progress, indeterminate, ok := BecomingWords(&env.Env{Snap: snapshot, Now: now}, resource)
	if !ok {
		t.Fatal("BecomingWords() did not find the running job")
	}
	if claim != "Creating 62%" {
		t.Fatalf("claim = %q, want %q", claim, "Creating 62%")
	}
	if facts != "1.4 of 2.3 GB, about 3 min left" {
		t.Fatalf("facts = %q, want %q", facts, "1.4 of 2.3 GB, about 3 min left")
	}
	if proof != "12 MB/s" {
		t.Fatalf("proof = %q, want %q", proof, "12 MB/s")
	}
	if progress != 0.62 || indeterminate {
		t.Fatalf("progress = %v, indeterminate = %v", progress, indeterminate)
	}
}

func TestFit(t *testing.T) {
	th := theme.New(palette.FromPalette(palette.Load(palette.Dark), palette.Look{}))
	words := "Der Arbeitsspeicher des wichtigsten Rechners"
	style := th.T.Body
	draw := func(w layout.Widget, room int) layout.Dimensions {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(room, 1<<20)}, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
		return w(gtx)
	}
	whole := draw(kit.Text(th, style, th.R.Fg2, words), 1<<20)
	wide := whole.Size.X
	if wide == 0 {
		t.Fatal("the words measured nothing at all")
	}
	if got := draw(Fit(th, style, th.R.Fg2, words), wide+40); got != whole {
		t.Errorf("words with room drew %v, want the full size %v", got, whole)
	}
	for _, less := range []int{2, 5, 10} {
		room := wide - wide*less/100
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(room, 1<<20)}, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
		// what the words take with all the room there is, so a cut line can't pass
		need := TextWidth(gtx, th, FitStyle(gtx, th, style, words), words)
		if got := draw(Fit(th, style, th.R.Fg2, words), room).Size.X; need > room || got != need {
			t.Errorf("%d%% too wide: drew %d of %d in %d", less, got, need, room)
		}
	}
	if got, cut := draw(Fit(th, style, th.R.Fg2, words), wide/3), draw(kit.Text(th, style, th.R.Fg2, words), wide/3); got != cut {
		t.Errorf("words three times too wide drew %v, want kit.Text cut as %v", got, cut)
	}
}

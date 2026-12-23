package common

import (
	"testing"
	"time"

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

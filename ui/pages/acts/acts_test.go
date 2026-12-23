package acts

import (
	"testing"
	"time"

	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/internal/vm"
	"github.com/ryoku-dev/ryoport/ui/env"
)

type stops struct {
	store.Ops
	stopped []string
}

func (s *stops) Stop(name string, force bool) { s.stopped = append(s.stopped, name) }

func TestStopAllAsksThenStopsWhatRuns(t *testing.T) {
	machine := func(name string, state model.State) model.Resource {
		return model.Resource{ID: model.NewID(model.KindMachine, name), Kind: model.KindMachine, Name: name, State: state}
	}
	ops := &stops{}
	e := &env.Env{Ops: ops, Nav: &env.Nav{}, Snap: &store.Snapshot{Resources: []model.Resource{
		machine("one", model.StateRunning), machine("two", model.StateStopped), machine("three", model.StateRunning),
	}}}
	act, ok := StopAll(e, model.KindMachine)
	if !ok {
		t.Fatal("two machines run, and there is no act that stops them")
	}
	act.Run()
	if len(ops.stopped) != 0 || e.Nav.Confirm == nil {
		t.Fatalf("stopped %v without asking", ops.stopped)
	}
	e.Nav.Confirm.Run()
	if len(ops.stopped) != 2 || ops.stopped[0] != "one" || ops.stopped[1] != "three" {
		t.Fatalf("stopped %v", ops.stopped)
	}
	if _, ok := StopAll(e, model.KindContainer); ok {
		t.Fatal("offers to stop containers where none run")
	}
}

func TestGoingBackMeansTheNewestSnapshotOfTheReader(t *testing.T) {
	r := model.Resource{ID: model.NewID(model.KindMachine, "one"), Kind: model.KindMachine, Name: "one", State: model.StateStopped}
	m := &store.Machine{Detail: vm.Detail{Snapshots: []vm.Snapshot{{Name: "sealed"}, {Name: "new"}, {Name: "old"}}}}
	e := &env.Env{Nav: &env.Nav{}, Snap: &store.Snapshot{Resources: []model.Resource{r}, Machines: map[string]*store.Machine{"one": m}}}
	act, ok := Find(For(e, r.ID), "rollback")
	if !ok {
		t.Fatal("no way back to a snapshot")
	}
	act.Run()
	if e.Nav.Confirm == nil || e.Nav.Confirm.Title != "Go back to new?" {
		t.Fatalf("asked %+v", e.Nav.Confirm)
	}
	m.Snapshots = m.Snapshots[:1]
	if _, ok := Find(For(e, r.ID), "rollback"); ok {
		t.Fatal("the clean copy counts as a snapshot")
	}
}

func TestLateMovesOneActBehindTheRest(t *testing.T) {
	list := []env.Act{{ID: "terminal"}, {ID: "browser-8080"}, {ID: "browser-8443"}, {ID: "stop"}}
	order := func(list []env.Act) (ids string) {
		for _, act := range list {
			ids += act.ID + " "
		}
		return ids
	}
	if got := order(Late(list, "browser-")); got != "terminal browser-8443 stop browser-8080 " {
		t.Fatal(got)
	}
	if got := order(list); got != "terminal browser-8080 browser-8443 stop " {
		t.Fatal("changed the list it was given:", got)
	}
}

type hostedActions struct {
	store.Ops
	did []string
}

func (h *hostedActions) HostedAction(id model.ID, action string) {
	h.did = append(h.did, action+" "+string(id))
}

func TestStoppingWhatAServerRunsAsksOnce(t *testing.T) {
	up := &remote.Reach{Up: true, SSHUp: true}
	snap := &store.Snapshot{Servers: map[string]*store.Server{"nas": {Host: remote.Host{Alias: "nas"}, Reach: up, Probe: &remote.Probe{OK: true, Guests: []remote.Hosted{
		{Engine: remote.Docker, Name: "a", State: "running"}, {Engine: remote.Docker, Name: "b", State: "running"},
	}}}}}
	snap.Resources = store.HostedResources(snap)
	ops := &hostedActions{}
	e := &env.Env{Ops: ops, Nav: &env.Nav{}, Snap: snap}
	one, _ := Find(For(e, "container-on:nas/docker/a"), "stop")
	if one.Run(); len(ops.did) != 0 || e.Nav.Confirm == nil || e.Nav.Confirm.Title != "Stop a on nas?" {
		t.Fatalf("a button stopped %v, asked %+v", ops.did, e.Nav.Confirm)
	}
	e.Nav.Confirm.Run()
	both, _ := Find(Bulk(e, []model.ID{"container-on:nas/docker/a", "container-on:nas/docker/b"}), "stop")
	e.Nav.Confirm = nil
	if both.Run(); len(ops.did) != 1 || e.Nav.Confirm == nil {
		t.Fatalf("the bar for two stopped %v, asked %+v", ops.did, e.Nav.Confirm)
	}
	if e.Nav.Confirm.Run(); len(ops.did) != 3 {
		t.Fatalf("did %v, want one and then both", ops.did)
	}
}

func TestListedSaysWhereOnce(t *testing.T) {
	for want, names := range map[string][]string{
		"a and b on nas":        {"a on nas", "b on nas"},
		"a on nas and b on web": {"a on nas", "b on web"},
		"a on nas and b":        {"a on nas", "b"},
		"a on nas":              {"a on nas"},
	} {
		if got := listed(names); got != want {
			t.Errorf("listed(%q) = %q, want %q", names, got, want)
		}
	}
}

func TestEngineUptime(t *testing.T) {
	for status, want := range map[string]time.Duration{
		"Up 3 days": 72 * time.Hour, "Up About an hour": time.Hour, "Up 2 weeks": 14 * 24 * time.Hour, "Up About a minute": time.Minute,
		"Up Less than a second": 0, "Exited (1) 4 hours ago": 0, "": 0, "Up": 0, "Up About": 0,
	} {
		if got := engineUptime(status); got != want {
			t.Errorf("engineUptime(%q) = %v, want %v", status, got, want)
		}
	}
}

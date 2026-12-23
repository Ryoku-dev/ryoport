package acts

import (
	"testing"

	"github.com/ryoku-dev/ryoport/internal/model"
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

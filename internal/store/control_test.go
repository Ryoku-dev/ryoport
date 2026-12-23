package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/vm"
)

func TestWhoDrivesAMachineIsShownAndKept(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "box"), 0o700); err != nil {
		t.Fatal(err)
	}
	for file, words := range map[string]string{"box.conf": "disk_img=\"box/disk.qcow2\"\n", "box/box.pid": fmt.Sprint(os.Getpid())} {
		if err := os.WriteFile(filepath.Join(root, file), []byte(words), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	machines := &vm.Manager{Root: root}
	open := func() *Store {
		s := New(Options{VM: machines})
		s.machines["box"] = &Machine{Detail: vm.Detail{Machine: vm.Machine{Name: "box", Running: true, Installed: true}}}
		return s
	}
	s := open()
	if err := machines.AskPerson("box", "Codex", "Enter the password"); err != nil {
		t.Fatal(err)
	}
	s.refreshControl()
	s.refreshControl()
	snap := s.Snapshot()
	if got := snap.Machines["box"].Control; got.Agent != "Codex" || len(snap.Events) != 1 || snap.Events[0].Text != "Codex took control of box" {
		t.Fatalf("%+v, %+v", got, snap.Events)
	}
	if len(snap.Alerts) != 1 || snap.Alerts[0].Fix != model.FixTakeControl || snap.Alerts[0].Body != "Enter the password" {
		t.Fatalf("%+v", snap.Alerts)
	}
	// a Ryoport that opens later has the event in its history already
	later := open()
	later.events = s.events
	later.refreshControl()
	if got := later.Snapshot().Events; len(got) != 1 {
		t.Errorf("told again: %+v", got)
	}

	if _, err := machines.ChangeControl("box", func(c *control.State) { c.Take(time.Now()) }); err != nil {
		t.Fatal(err)
	}
	if machines.Allow("box", "Codex", "Pressed A") == nil {
		t.Fatal("it was let through")
	}
	s.refreshControl()
	if got := s.Snapshot(); len(got.Alerts) != 1 || got.Alerts[0].Fix != model.FixGiveBack || got.Events[0].Text != "You took control of box" {
		t.Errorf("%+v, %+v", got.Alerts, got.Events)
	}
	if err := machines.GiveBack("box"); err != nil {
		t.Fatal(err)
	}
	s.refreshControl()
	if got := s.Snapshot(); len(got.Alerts) != 0 || got.Events[0].Text != "You gave box back to Codex" {
		t.Errorf("%+v, %+v", got.Alerts, got.Events)
	}
}

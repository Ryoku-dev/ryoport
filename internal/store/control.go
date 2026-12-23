package store

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/model"
)

// refreshControl reads who drives each running machine.
func (s *Store) refreshControl() {
	s.mu.Lock()
	var names []string
	for name, machine := range s.machines {
		if machine.Running || machine.Control.Holder != control.Nobody {
			names = append(names, name)
		}
	}
	s.mu.Unlock()
	changed := false
	for _, name := range names {
		state, err := s.o.VM.Control(name)
		if err != nil {
			continue
		}
		s.mu.Lock()
		if machine := s.machines[name]; machine != nil && !reflect.DeepEqual(machine.Control, state) {
			s.noteControlLocked(name, machine.Control, state)
			next := *machine
			next.Control = state
			s.machines[name], changed = &next, true
		}
		s.mu.Unlock()
	}
	if !changed {
		return
	}
	s.mu.Lock()
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
	s.signalPollers()
}

// noteControlLocked puts a change of who drives a machine in the history,
// once, also when Ryoport was closed while it happened.
func (s *Store) noteControlLocked(name string, was, now control.State) {
	text := ""
	switch {
	case now.Holder == control.Person && was.Holder != control.Person:
		text = "You took control of " + name
	case now.Holder == control.Agent && was.Holder == control.Person:
		text = "You gave " + name + " back to " + now.Agent
	case now.Holder == control.Agent && (was.Holder != control.Agent || was.Agent != now.Agent):
		text = now.Agent + " took control of " + name
	case now.Holder == control.Nobody && was.Holder == control.Person && was.PID == now.PID:
		text = "You gave back control of " + name
	default:
		return
	}
	id := model.NewID(model.KindMachine, name)
	if slices.ContainsFunc(s.events, func(e model.Event) bool {
		return e.Target == id && e.Text == text && !e.At.Before(now.Since.Truncate(time.Second))
	}) {
		return
	}
	s.recordLocked(model.EventInfo, text, id, "")
}

// watchLoop keeps the screen on the open page live while someone drives the
// machine: that is what the page is open for then.
func (s *Store) watchLoop() {
	for {
		wake := s.pollWake()
		s.mu.Lock()
		focus, battery, ctx := s.focus, s.host.OnBattery, s.ctx
		name, every := "", interval(pollWatched, focus, true, battery)
		if focus.Selected.Kind() == model.KindMachine {
			if machine := s.machines[focus.Selected.Key()]; machine != nil && machine.Running && machine.Control.Holder != control.Nobody {
				name = focus.Selected.Key()
			}
		}
		s.mu.Unlock()
		if name == "" || every == 0 {
			select {
			case <-ctx.Done():
				return
			case <-wake:
				continue
			}
		}
		s.refreshControl()
		s.refreshScreen(name)
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// TakeControl gives the person control, and opens the machine for them.
func (s *Store) TakeControl(name string) {
	s.changeControl(name, "take control of "+name, func() error {
		_, err := s.o.VM.ChangeControl(name, func(c *control.State) { c.Take(s.o.Now()) })
		return err
	}, func() error { return s.o.VM.OpenViewer(name) })
}

// GiveControlBack lets the agent go on.
func (s *Store) GiveControlBack(name string) {
	s.changeControl(name, "give back "+name, func() error { return s.o.VM.GiveBack(name) }, nil)
}

// changeControl does not wait for what else runs on the machine, which can
// take minutes. The page and the history say who has control, so it adds no
// notice of its own.
func (s *Store) changeControl(name, failure string, change, then func() error) {
	go func() {
		id := model.NewID(model.KindMachine, name)
		if err := change(); err != nil {
			s.finishAction(model.EventError, "Couldn't "+failure, id, err)
			return
		}
		s.refreshControl()
		if then == nil {
			return
		}
		if err := then(); err != nil && s.currentContext().Err() != context.Canceled {
			s.finishAction(model.EventError, "You have control, but "+name+" did not open", id, err)
		}
	}()
}

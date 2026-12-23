// Package control says who drives a running machine: an agent, or the person
// at this computer. It is one small file beside the machine, so the window,
// the commands and the guard all read the same answer.
package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"golang.org/x/sys/unix"
)

// Holder is who drives a machine.
type Holder string

const (
	Nobody Holder = ""
	Agent  Holder = "agent"
	Person Holder = "person"
)

// quiet is how long an agent that does nothing still counts as driving. It
// thinks, builds and waits between two keys.
const quiet = 10 * time.Minute

// stepsKept is how many of the last things an agent did are remembered.
const stepsKept = 12

// Step is one thing an agent did, and how often in a row.
type Step struct {
	At    time.Time `json:"at"`
	What  string    `json:"what"`
	Count int       `json:"count,omitempty"`
}

// State is who drives one run of a machine.
type State struct {
	// PID is the QEMU this is about: a machine that started anew has no driver.
	PID    int       `json:"pid"`
	Holder Holder    `json:"holder"`
	Agent  string    `json:"agent,omitempty"`
	Since  time.Time `json:"since,omitzero"`
	Last   time.Time `json:"last,omitzero"`
	// Refused is when an agent last tried while the person had control.
	Refused time.Time `json:"refused,omitzero"`
	// Ask is what the agent wants the person to do.
	Ask string `json:"ask,omitempty"`
	// Viewer is the process of the window the machine was last opened in.
	Viewer int `json:"viewer,omitempty"`
	// Shell is set while an agent has an SSH connection open to it.
	Shell bool   `json:"shell,omitempty"`
	Steps []Step `json:"steps,omitempty"`
}

// Read is the state in file for the QEMU of that pid. An agent that went quiet
// drives no more; a person does until they give it back.
func Read(file string, pid int, now time.Time) State {
	data, err := os.ReadFile(file)
	var s State
	if err != nil || pid == 0 || json.Unmarshal(data, &s) != nil || s.PID != pid {
		return State{PID: pid}
	}
	if s.Holder == Agent && !s.Shell && now.Sub(s.Last) > quiet {
		return State{PID: pid}
	}
	return s
}

// Change changes the state in file, one caller at a time.
func Change(file string, pid int, now time.Time, change func(*State)) (State, error) {
	if pid == 0 {
		return State{}, errors.New("the machine is not running")
	}
	lock, err := os.OpenFile(file+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return State{}, err
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX); err != nil {
		return State{}, err
	}
	s := Read(file, pid, now)
	change(&s)
	data, err := json.Marshal(s)
	if err != nil {
		return s, err
	}
	if err := os.WriteFile(file+".new", data, 0o600); err != nil {
		return s, err
	}
	return s, os.Rename(file+".new", file)
}

// Did notes that agent does what, and gives it control unless the person has
// it. It reports whether it may.
func (s *State) Did(agent, what string, now time.Time) bool {
	if s.Holder == Person {
		s.Agent, s.Refused = agent, now
		return false
	}
	if s.Holder != Agent || s.Agent != agent {
		s.Holder, s.Since = Agent, now
	}
	s.Agent, s.Last, s.Ask = agent, now, "" // it goes on without the help it asked for
	if n := len(s.Steps); n > 0 && s.Steps[n-1].What == what {
		last := s.Steps[n-1]
		s.Steps = append(slices.Clone(s.Steps[:n-1]), Step{At: now, What: what, Count: max(1, last.Count) + 1})
		return true
	}
	s.Steps = append(slices.Clone(s.Steps[max(0, len(s.Steps)-stepsKept+1):]), Step{At: now, What: what})
	return true
}

// Take gives the person control.
func (s *State) Take(now time.Time) {
	s.Holder, s.Since, s.Ask, s.Refused = Person, now, "", time.Time{}
}

// GiveBack gives control back to the agent that had it, or to nobody.
func (s *State) GiveBack(now time.Time) {
	s.Holder, s.Since, s.Last, s.Refused, s.Ask = Nobody, now, now, time.Time{}, ""
	if s.Agent != "" {
		s.Holder = Agent
	}
}

// Refusal is what an agent is told while the person has control.
func Refusal(machine string) error {
	return fmt.Errorf("the person at this computer has control of %[1]s now, so this was not done. "+
		"Wait with 'ryovm control %[1]s wait', then look at its screen again before you go on: they may have changed it", machine)
}

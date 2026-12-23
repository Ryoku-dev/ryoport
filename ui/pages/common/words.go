package common

import (
	"math"
	"strconv"
	"time"

	"gioui.org/widget"

	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

func StateWords(e *env.Env, r model.Resource) (claim, proof string) {
	if e == nil || e.Snap == nil {
		return r.State.Label(), ""
	}
	s := e.Snap
	switch r.Kind {
	case model.KindServer:
		server := s.Servers[r.ID.Key()]
		switch r.State {
		case model.StateOnline:
			if server != nil && server.Reach != nil {
				return "Online", format.Latency(server.Reach.RTTMs)
			}
			return "Online", ""
		case model.StateNeedsAuth:
			return "Needs password", ""
		case model.StateDegraded:
			failed := 0
			if server != nil && server.Probe != nil {
				failed = server.Probe.FailedUnits
			}
			proof := ""
			if server != nil && server.Reach != nil {
				proof = format.Latency(server.Reach.RTTMs)
			}
			if failed == 1 {
				return "1 failed unit", proof
			}
			return strconv.Itoa(failed) + " failed units", proof
		case model.StateConnecting:
			return r.State.Label(), ""
		default:
			if server != nil && !server.DownSince.IsZero() {
				return "No answer", format.Duration(e.Now.Sub(server.DownSince))
			}
			return "No answer", ""
		}
	case model.KindMachine:
		if _, claim, proof, _, _, ok := BecomingWords(e, r); ok {
			return claim, proof
		}
		switch r.State {
		case model.StateRunning:
			machine := s.Machines[r.ID.Key()]
			if machine != nil && machine.Stats != nil {
				if machine.Stats.HostCPUPct != nil {
					return "Running", wholePercent(*machine.Stats.HostCPUPct)
				}
				if machine.Stats.UptimeS != nil {
					return "Running", format.Duration(time.Duration(*machine.Stats.UptimeS) * time.Second)
				}
			}
			return "Running", ""
		case model.StateStopped:
			return "Stopped", ""
		case model.StateAbsent:
			return "Not installed", ""
		default:
			return r.State.Label(), ""
		}
	case model.KindConsole:
		if r.State == model.StateOnline {
			return "Ready", ""
		}
		return "No answer", ""
	case model.KindPassthrough:
		if r.State == model.StateRunning {
			return "Running", ""
		}
		return "Stopped", ""
	case model.KindContainer:
		return containerWords(s.Containers[r.ID.Key()], s.Series(r.ID, model.MetricCPU), r.State)
	default:
		return r.State.Label(), ""
	}
}

// containerWords is a container's claim and its proof: its share of this
// computer's CPU while it runs, as its work pane and chart show it, and the
// exit code it stopped with when it failed.
func containerWords(c *store.Container, cpu *model.Series, state model.State) (claim, proof string) {
	switch state {
	case model.StateRunning:
		if cpu != nil {
			if share, _, ok := cpu.Last(); ok {
				return "Running", wholePercent(share * 100)
			}
		}
		return "Running", ""
	case model.StateDegraded:
		return "Unhealthy", ""
	case model.StateError:
		if c != nil && c.State != "dead" {
			return "Failed", "exit " + strconv.Itoa(c.ExitCode)
		}
		return "Failed", ""
	}
	return state.Label(), ""
}

// BecomingWords returns the live row copy and progress for a machine job.
// Indeterminate is true only when the job has no byte total.
func BecomingWords(e *env.Env, r model.Resource) (facts, claim, proof string, progress float64, indeterminate, ok bool) {
	progress = -1
	if e == nil || e.Snap == nil || r.Kind != model.KindMachine {
		return "", "", "", progress, false, false
	}
	job, ok := e.Snap.JobFor(r.ID)
	if !ok {
		return "", "", "", progress, false, false
	}

	claim = r.State.Label()
	indeterminate = job.Total <= 0
	if !indeterminate {
		progress = job.Progress
		if progress < 0 && job.Total > 0 {
			progress = float64(job.Done) / float64(job.Total)
		}
		if progress >= 0 {
			claim += " " + format.Percent(progress)
		}
	} else if job.Progress >= 0 {
		claim += " " + format.Percent(job.Progress)
	}

	if job.Total > 0 {
		facts = format.Progress(job.Done, job.Total)
		if left := jobTimeLeft(job, e.Now); left != "" {
			facts += ", " + left
		}
	} else if job.Phase != "" {
		facts = job.Phase
	} else {
		facts = r.Detail
	}
	if job.Rate > 0 {
		proof = format.Rate(job.Rate)
	}
	return facts, claim, proof, progress, indeterminate, true
}

func jobTimeLeft(job model.Job, now time.Time) string {
	var left time.Duration
	if job.Progress > 0 && job.Progress < 1 && !job.Started.IsZero() && now.After(job.Started) {
		left = time.Duration(float64(now.Sub(job.Started)) * (1 - job.Progress) / job.Progress)
	} else if job.Rate > 0 && job.Total > job.Done {
		left = time.Duration(float64(time.Second) * float64(job.Total-job.Done) / job.Rate)
	}
	if left <= 0 {
		return ""
	}
	return format.Left(left)
}

func wholePercent(value float64) string {
	if math.IsNaN(value) || value < 0 {
		value = 0
	}
	return strconv.Itoa(int(math.Round(value))) + "%"
}

func PrimaryLabel(r model.Resource) (label string, icon *widget.Icon) {
	switch r.Primary {
	case model.VerbConnect:
		if r.Kind == model.KindContainer {
			return "Terminal", icons.Terminal
		}
		return "Connect", icons.Terminal
	case model.VerbStart:
		return "Start", icons.PlayArrow
	case model.VerbOpen:
		return "Open", icons.OpenInNew
	case model.VerbSetPass:
		return "Enter password", icons.Key
	case model.VerbStop:
		return "Stop", icons.Stop
	default:
		return "", nil
	}
}

func FleetSentence(s *store.Snapshot) (spans []Span, attention int) {
	if s == nil || len(s.Resources) == 0 {
		return []Span{{Text: "Nothing here yet."}}, -1
	}
	running := 0
	for _, r := range s.Resources {
		switch r.Kind {
		case model.KindMachine, model.KindPassthrough:
			if r.State == model.StateRunning {
				running++
			}
		case model.KindContainer:
			if r.State == model.StateRunning || r.State == model.StateDegraded {
				running++
			}
		case model.KindServer, model.KindConsole:
			if r.State == model.StateOnline || r.State == model.StateDegraded {
				running++
			}
		}
	}
	name := attentionName(s)
	if name == "" && running == len(s.Resources) {
		return []Span{{Text: "Everything is up."}}, -1
	}
	if running == 0 {
		spans = append(spans, Span{Text: "Nothing is running."})
	} else {
		spans = append(spans, Span{Text: countWord(running) + " running."})
	}
	if name == "" {
		return spans, -1
	}
	spans[0].Text += " "
	attention = len(spans)
	spans = append(spans, Span{Text: name}, Span{Text: " needs you."})
	return spans, attention
}

func attentionName(s *store.Snapshot) string {
	for _, alert := range s.Alerts {
		if alert.Target == "" {
			continue
		}
		if resource, ok := s.Resource(alert.Target); ok && resource.Name != "" {
			return resource.Name
		}
	}
	for _, r := range s.Resources {
		if r.State == model.StateNeedsAuth || r.State.Tone() == model.ToneBad {
			return r.Name
		}
	}
	return ""
}

func countWord(n int) string {
	words := [...]string{"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve"}
	if n > 0 && n < len(words) {
		return words[n]
	}
	return strconv.Itoa(n)
}

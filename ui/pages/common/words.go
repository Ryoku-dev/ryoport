package common

import (
	"cmp"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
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
				return i18n.T("Online"), format.Latency(server.Reach.RTTMs)
			}
			return i18n.T("Online"), ""
		case model.StateNeedsAuth:
			return i18n.T("Needs password"), ""
		case model.StateDegraded:
			if server == nil {
				return r.State.Label(), ""
			}
			if server.Reach != nil {
				proof = format.Latency(server.Reach.RTTMs)
			}
			return cmp.Or(store.ServerClaim(server), r.State.Label()), proof
		case model.StateConnecting:
			return r.State.Label(), ""
		default:
			if server != nil && !server.DownSince.IsZero() {
				return i18n.T("No answer"), format.Duration(e.Now.Sub(server.DownSince))
			}
			return i18n.T("No answer"), ""
		}
	case model.KindMachine:
		if _, claim, proof, _, _, ok := BecomingWords(e, r); ok {
			return claim, proof
		}
		switch r.State {
		case model.StateRunning:
			machine := s.Machines[r.ID.Key()]
			if machine != nil && machine.Control.Holder == control.Agent {
				if machine.Control.Ask != "" {
					return i18n.Tf("%s needs you", machine.Control.Agent), ""
				}
				return i18n.Tf("%s has control", machine.Control.Agent), ""
			} else if machine != nil && machine.Control.Holder == control.Person {
				return i18n.T("You have control"), ""
			}
			if machine != nil && machine.Stats != nil {
				if machine.Stats.HostCPUPct != nil {
					return i18n.T("Running"), wholePercent(*machine.Stats.HostCPUPct)
				}
				if machine.Stats.UptimeS != nil {
					return i18n.T("Running"), format.Duration(time.Duration(*machine.Stats.UptimeS) * time.Second)
				}
			}
			return i18n.T("Running"), ""
		case model.StateStopped:
			return i18n.T("Stopped"), ""
		case model.StateAbsent:
			return i18n.T("Not installed"), ""
		default:
			return r.State.Label(), ""
		}
	case model.KindConsole:
		if r.State == model.StateOnline {
			return i18n.T("Ready"), ""
		}
		return i18n.T("No answer"), ""
	case model.KindPassthrough:
		if r.State == model.StateRunning {
			return i18n.T("Running"), ""
		}
		return i18n.T("Stopped"), ""
	case model.KindContainer:
		return containerWords(s.Containers[r.ID.Key()], s.Series(r.ID, model.MetricCPU), r.State)
	case model.KindHostedMachine:
		claim, _ := hostedWords(s, r)
		return claim, i18n.Tf("on %s", r.Host)
	case model.KindHostedContainer:
		return hostedWords(s, r)
	default:
		return r.State.Label(), ""
	}
}

// hostedWords is how something on a server is, and since when as far as its
// engine says.
func hostedWords(s *store.Snapshot, r model.Resource) (claim, proof string) {
	h, ok := s.Hosted(r.ID)
	if !ok {
		return r.State.Label(), ""
	}
	claim = r.State.Label()
	if h.State == "unhealthy" {
		claim = i18n.T("Unhealthy")
	}
	return claim, lowerFirst(h.Since())
}

func lowerFirst(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// containerWords is a container's claim and its proof: its share of this
// computer's CPU while it runs, as its work pane and chart show it, and the
// exit code it stopped with when it failed.
func containerWords(c *store.Container, cpu *model.Series, state model.State) (claim, proof string) {
	switch state {
	case model.StateRunning:
		if cpu != nil {
			if share, _, ok := cpu.Last(); ok {
				return i18n.T("Running"), wholePercent(share * 100)
			}
		}
		return i18n.T("Running"), ""
	case model.StateDegraded:
		return i18n.T("Unhealthy"), ""
	case model.StateError:
		if c != nil && c.State != "dead" {
			return i18n.T("Failed"), i18n.Tf("exit %s", strconv.Itoa(c.ExitCode))
		}
		return i18n.T("Failed"), ""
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
		facts = store.PhaseWords(job.Phase)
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

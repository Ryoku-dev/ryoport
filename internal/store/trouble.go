package store

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/model"
)

// diskFull is the share of a server's disk that needs someone.
const diskFull = 90

// Trouble is one thing wrong with a server or with what it runs.
type Trouble struct {
	// Key tells it from the server's others, for as long as it lasts.
	Key string
	// Claim is it beside the server's name, and Title is it on its own.
	Claim, Title, Body string
	// Target is what to look at.
	Target   model.ID
	Severity model.Severity
	Since    time.Time
}

// troublesOf is all that is wrong with server, the worst first, on every page
// alike. One that never answered is left out: it may be a computer that is
// simply off.
func troublesOf(server *Server) []Trouble {
	id, alias, probe := model.NewID(model.KindServer, server.Alias), server.Alias, server.Probe
	if !server.DownSince.IsZero() {
		return []Trouble{{Key: "down", Title: alias + " stopped answering", Body: server.Reach.Error, Target: id, Severity: model.SeverityWarn, Since: server.DownSince}}
	}
	if probe == nil || serverSilent(server) {
		return nil
	}
	if !probe.OK {
		return []Trouble{{Key: "probe", Claim: "Sign-in failed", Title: alias + " answers, but its figures can't be read", Body: sentenceStart(probe.Error), Target: id, Severity: model.SeverityWarn}}
	}
	var out []Trouble
	add := func(key, claim, title, body string) {
		out = append(out, Trouble{Key: key, Claim: claim, Title: title, Body: body, Target: id, Severity: model.SeverityWarn})
	}
	names := strings.Join(probe.FailedNames, ", ")
	switch {
	case probe.FailedUnits == 1 && len(probe.FailedNames) == 1:
		add("units:"+names, names+" failed", alias+" has a failed service", names)
	case probe.FailedUnits == 1:
		add("units", "1 failed unit", alias+" has a failed service", names)
	case probe.FailedUnits > 1:
		add("units:"+names, fmt.Sprintf("%d failed units", probe.FailedUnits), fmt.Sprintf("%s has %d failed services", alias, probe.FailedUnits), names)
	}
	if probe.DiskPct >= diskFull {
		add("disk", fmt.Sprintf("Disk %d%% full", probe.DiskPct), fmt.Sprintf("%s is %d%% full", alias, probe.DiskPct), "Its disk is running out of space.")
	}
	for _, app := range server.Apps {
		if app.State == "down" {
			claim := app.Name + " doesn't answer"
			add("app:"+app.Name, claim, alias+": "+claim, app.URL)
		}
	}
	for _, volume := range probe.Volumes {
		if volume.Failing() {
			claim := "Pool " + volume.Name + " is " + strings.ToLower(volume.Health)
			add("pool:"+volume.Name, claim, alias+": "+claim, "See it with zpool status.")
			out[len(out)-1].Severity = model.SeverityBad
		}
	}
	for _, state := range []string{"failed", "unhealthy"} {
		for _, h := range HostedOn(server) {
			if h.State != state {
				continue
			}
			claim, body, severity, since := h.Name+" failed", h.Why(), model.SeverityBad, h.Ended
			if state == "unhealthy" {
				claim, body, severity = h.Name+" is unhealthy", "It runs, but its own check fails.", model.SeverityWarn
				since = time.Time{}
			} else if !since.IsZero() {
				body = h.how() // when is said beside it
			}
			out = append(out, Trouble{Key: "runs:" + h.Name, Claim: claim, Title: claim + " on " + alias, Body: body, Target: h.ID, Severity: severity, Since: since})
		}
	}
	for _, volume := range probe.Volumes {
		// the whole disk was named already
		if volume.Pct >= diskFull && (volume.Name != "/" || probe.DiskPct < diskFull) {
			claim := fmt.Sprintf("%s is %d%% full", volume.Name, volume.Pct)
			add("volume:"+volume.Name, claim, alias+": "+claim, "It is running out of space.")
		}
	}
	return out
}

func serverSilent(server *Server) bool {
	reach := server.Reach
	return reach == nil || !reach.Up || !reach.SSHUp
}

// ServerClaims says in a few words each what is wrong on a server that
// answers.
func ServerClaims(server *Server) []string {
	var out []string
	for _, what := range troublesOf(server) {
		if what.Claim != "" {
			out = append(out, what.Claim)
		}
	}
	return out
}

// ServerClaim is the worst of them, and how many more there are.
func ServerClaim(server *Server) string {
	claims := ServerClaims(server)
	switch len(claims) {
	case 0:
		return ""
	case 1:
		return claims[0]
	}
	return fmt.Sprintf("%s, %d more", claims[0], len(claims)-1)
}

// Why is how something ended by itself, and when.
func (h Hosted) Why() string {
	why := h.how()
	if _, since, ok := strings.Cut(h.Since(), ") "); ok && since != "" {
		why = sentenceStart(since) + ". " + why
	}
	return why
}

// how is what its engine or its exit code says of the end.
func (h Hosted) how() string { return cmp.Or(h.Error, exitWords(h.Exit, h.OOM)) }

// exitWords is what a container's exit code says of how it ended.
func exitWords(code int, memory bool) string {
	words := fmt.Sprintf("Exited with code %d", code)
	switch {
	case memory:
		return fmt.Sprintf("Ran out of memory, exit code %d", code)
	case code == 125:
		words += ", the engine could not start it"
	case code == 126:
		words += ", its command may not be run"
	case code == 127:
		words += ", its command was not found"
	case code == 134:
		words += ", it gave up by itself"
	case code == 139:
		words += ", it crashed"
	}
	return words
}

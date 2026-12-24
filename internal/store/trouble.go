package store

import (
	"cmp"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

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
		return []Trouble{{Key: "down", Title: i18n.Tf("%s stopped answering", alias), Body: server.Reach.Error, Target: id, Severity: model.SeverityWarn, Since: server.DownSince}}
	}
	if probe == nil || serverSilent(server) {
		return nil
	}
	if !probe.OK {
		return []Trouble{{Key: "probe", Claim: i18n.T("Sign-in failed"), Title: i18n.Tf("%s answers, but its figures can't be read", alias), Body: sentenceStart(probe.Error), Target: id, Severity: model.SeverityWarn}}
	}
	var out []Trouble
	add := func(key, claim, title, body string) {
		out = append(out, Trouble{Key: key, Claim: claim, Title: title, Body: body, Target: id, Severity: model.SeverityWarn})
	}
	names := strings.Join(probe.FailedNames, ", ")
	switch {
	case probe.FailedUnits == 1 && len(probe.FailedNames) == 1:
		add("units:"+names, i18n.Tf("%s failed", names), i18n.Tf("%s has a failed service", alias), names)
	case probe.FailedUnits == 1:
		add("units", i18n.T("1 failed unit"), i18n.Tf("%s has a failed service", alias), names)
	case probe.FailedUnits > 1:
		add("units:"+names, i18n.Tf("%d failed units", probe.FailedUnits), i18n.Tf("%s has %d failed services", alias, probe.FailedUnits), names)
	}
	if probe.DiskPct >= diskFull {
		add("disk", i18n.Tf("Disk %d%% full", probe.DiskPct), i18n.Tf("%s is %d%% full", alias, probe.DiskPct), i18n.T("Its disk is running out of space."))
	}
	for _, app := range server.Apps {
		if app.State == "down" {
			claim := i18n.Tf("%s doesn't answer", app.Name)
			add("app:"+app.Name, claim, alias+": "+claim, app.URL)
		}
	}
	for _, volume := range probe.Volumes {
		if volume.Failing() {
			claim := i18n.Tf("Pool %s is %s", volume.Name, strings.ToLower(volume.Health))
			add("pool:"+volume.Name, claim, alias+": "+claim, i18n.T("See it with zpool status."))
			out[len(out)-1].Severity = model.SeverityBad
		}
	}
	for _, state := range []string{"failed", "unhealthy"} {
		for _, h := range HostedOn(server) {
			if h.State != state {
				continue
			}
			claim, body, severity, since := i18n.Tf("%s failed", h.Name), h.Why(), model.SeverityBad, h.Ended
			if state == "unhealthy" {
				claim, body, severity = i18n.Tf("%s is unhealthy", h.Name), i18n.T("It runs, but its own check fails."), model.SeverityWarn
				since = time.Time{}
			} else if !since.IsZero() {
				body = h.how() // when is said beside it
			}
			out = append(out, Trouble{Key: "runs:" + h.Name, Claim: claim, Title: i18n.Tf("%s on %s", claim, alias), Body: body, Target: h.ID, Severity: severity, Since: since})
		}
	}
	for _, volume := range probe.Volumes {
		// the whole disk was named already
		if volume.Pct >= diskFull && (volume.Name != "/" || probe.DiskPct < diskFull) {
			claim := i18n.Tf("%s is %d%% full", volume.Name, volume.Pct)
			add("volume:"+volume.Name, claim, alias+": "+claim, i18n.T("It is running out of space."))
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
	return i18n.Tf("%s, %d more", claims[0], len(claims)-1)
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
	words := i18n.Tf("Exited with code %d", code)
	switch {
	case memory:
		return i18n.Tf("Ran out of memory, exit code %d", code)
	case code == 125:
		words += i18n.T(", the engine could not start it")
	case code == 126:
		words += i18n.T(", its command may not be run")
	case code == 127:
		words += i18n.T(", its command was not found")
	case code == 134:
		words += i18n.T(", it gave up by itself")
	case code == 139:
		words += i18n.T(", it crashed")
	}
	return words
}

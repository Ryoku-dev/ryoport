package container

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/format"
)

// pendingOf names the change the store is still making, read from the row
// state it shows in place of the engine's while an action runs. A container
// whose own health check is starting is not pending anything.
func pendingOf(c *store.Container, state model.State) model.State {
	switch state {
	case model.StateStarting:
		if c.State == "restarting" || (c.State == "running" && c.Health == "starting") {
			return ""
		}
		return state
	case model.StateStopping:
		if c.State == "removing" {
			return ""
		}
		return state
	}
	return ""
}

// proofSentence is the one sentence under the name that proves the state.
func proofSentence(c *store.Container, state model.State, now time.Time) string {
	if c == nil {
		return ""
	}
	switch pendingOf(c, state) {
	case model.StateStarting:
		if c.State == "running" {
			return i18n.T("Restarting.")
		}
		return i18n.T("Starting.")
	case model.StateStopping:
		return i18n.T("Stopping.")
	}
	switch c.State {
	case "running":
		line := i18n.T("Running")
		if !c.StartedAt.IsZero() && now.After(c.StartedAt) {
			line += i18n.Tf(" for %s", format.Duration(now.Sub(c.StartedAt)))
		}
		switch c.Health {
		case "healthy":
			line += i18n.T(", healthy.")
		case "":
			line += "."
		default:
			line += ". " + store.ContainerProof(c) + "."
		}
		return line + restarted(c.RestartCount)
	case "paused":
		if !c.StartedAt.IsZero() && now.After(c.StartedAt) {
			return i18n.Tf("Paused, started %s.", format.Ago(c.StartedAt, now))
		}
		return i18n.T("Paused.")
	case "restarting":
		return i18n.Tf("Restarting.%s", restarted(c.RestartCount))
	case "exited", "stopped":
		line := store.ContainerProof(c)
		if line == "" {
			line = i18n.T("Stopped")
			if !c.FinishedAt.IsZero() {
				line += " " + format.Ago(c.FinishedAt, now)
			}
			return line + "."
		}
		if !c.FinishedAt.IsZero() {
			line += ", " + format.Ago(c.FinishedAt, now)
		}
		return line + "."
	case "created", "configured":
		if c.Created.IsZero() {
			return i18n.T("Created, never started.")
		}
		return i18n.Tf("Created %s, never started.", format.Ago(c.Created, now))
	case "removing":
		return i18n.T("Being removed.")
	case "dead":
		return store.ContainerProof(c) + "."
	}
	return i18n.Tf("The engine reports it as %s.", c.State)
}

func restarted(count int) string {
	switch {
	case count <= 0:
		return ""
	case count == 1:
		return i18n.T(" Restarted once.")
	}
	return i18n.Tf(" Restarted %s times.", strconv.Itoa(count))
}

// portWords names a port by where to reach it, over what it leads to.
func portWords(port docker.Port) (title, detail string) {
	inside := strconv.Itoa(port.ContainerPort) + "/" + protocolOf(port)
	if !port.Published() {
		return inside, i18n.T("Other containers on its networks reach it")
	}
	detail = i18n.Tf("Leads to %s, from this computer only", inside)
	switch port.HostIP {
	case "", "0.0.0.0", "::":
		detail = i18n.Tf("Leads to %s, open to the network", inside)
	}
	return "localhost:" + strconv.Itoa(port.HostPort), detail
}

func protocolOf(port docker.Port) string {
	if port.Protocol == "" {
		return "tcp"
	}
	return port.Protocol
}

func restartPolicy(c *store.Container) string {
	switch c.RestartPolicy {
	case "", "no":
		return i18n.T("Never restarts on its own")
	case "always":
		return i18n.T("Always restarts")
	case "unless-stopped":
		return i18n.T("Restarts unless you stop it")
	case "on-failure":
		if c.MaxRetries > 0 {
			return i18n.Tf("Restarts on failure, up to %s times", strconv.Itoa(c.MaxRetries))
		}
		return i18n.T("Restarts on failure")
	}
	return c.RestartPolicy
}

func restartsFact(c *store.Container) string {
	count := i18n.T("None so far")
	switch {
	case c.RestartCount == 1:
		count = i18n.T("Once")
	case c.RestartCount > 1:
		count = i18n.Tf("%s times", strconv.Itoa(c.RestartCount))
	}
	return count + ". " + restartPolicy(c) + "."
}

// commandLine joins argv the way a shell would show it, quoting the words
// that hold spaces.
func commandLine(argv []string) string {
	var line strings.Builder
	for i, word := range argv {
		if i > 0 {
			line.WriteByte(' ')
		}
		if word == "" || strings.ContainsAny(word, " \t\"'") {
			line.WriteString(strconv.Quote(word))
			continue
		}
		line.WriteString(word)
	}
	return line.String()
}

func wholePercent(fraction float64) string {
	if math.IsNaN(fraction) || fraction < 0 {
		fraction = 0
	}
	return strconv.Itoa(int(math.Round(fraction*100))) + "%"
}

func lineCount(n int) string {
	if n == 1 {
		return i18n.T("1 line")
	}
	return i18n.Tf("%d lines", n)
}

func ofCores(n int) string {
	if n == 1 {
		return i18n.T("of 1 core")
	}
	return i18n.Tf("of %d cores", n)
}

// level is how bad a log line reads.
type level uint8

const (
	levelPlain level = iota
	levelWarning
	levelError
)

// serverError is a 5xx answer in an access log.
var serverError = regexp.MustCompile(`http/[\d.]+" 5\d\d\b`)

// levelOf reads a line's level from its words, so only those lines take a
// stone; plain stderr output keeps a quiet mark.
func levelOf(text string) level {
	lower := strings.ToLower(text)
	for _, word := range [...]string{"error", "fatal", "panic", "exception", "traceback", "level=err", "[err"} {
		if strings.Contains(lower, word) {
			return levelError
		}
	}
	if serverError.MatchString(lower) {
		return levelError
	}
	if strings.Contains(lower, "warn") {
		return levelWarning
	}
	return levelPlain
}

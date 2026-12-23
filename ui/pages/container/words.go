package container

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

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
			return "Restarting."
		}
		return "Starting."
	case model.StateStopping:
		return "Stopping."
	}
	switch c.State {
	case "running":
		line := "Running"
		if !c.StartedAt.IsZero() && now.After(c.StartedAt) {
			line += " for " + format.Duration(now.Sub(c.StartedAt))
		}
		switch c.Health {
		case "healthy":
			line += ", healthy."
		case "":
			line += "."
		default:
			line += ". " + store.ContainerProof(c) + "."
		}
		return line + restarted(c.RestartCount)
	case "paused":
		if !c.StartedAt.IsZero() && now.After(c.StartedAt) {
			return "Paused, started " + format.Ago(c.StartedAt, now) + "."
		}
		return "Paused."
	case "restarting":
		return "Restarting." + restarted(c.RestartCount)
	case "exited", "stopped":
		line := store.ContainerProof(c)
		if line == "" {
			line = "Stopped"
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
			return "Created, never started."
		}
		return "Created " + format.Ago(c.Created, now) + ", never started."
	case "removing":
		return "Being removed."
	case "dead":
		return store.ContainerProof(c) + "."
	}
	return "The engine reports it as " + c.State + "."
}

func restarted(count int) string {
	switch {
	case count <= 0:
		return ""
	case count == 1:
		return " Restarted once."
	}
	return " Restarted " + strconv.Itoa(count) + " times."
}

// portWords names a port by where to reach it, over what it leads to.
func portWords(port docker.Port) (title, detail string) {
	inside := strconv.Itoa(port.ContainerPort) + "/" + protocolOf(port)
	if !port.Published() {
		return inside, "Other containers on its networks reach it"
	}
	detail = "Leads to " + inside + ", from this computer only"
	switch port.HostIP {
	case "", "0.0.0.0", "::":
		detail = "Leads to " + inside + ", open to the network"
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
		return "Never restarts on its own"
	case "always":
		return "Always restarts"
	case "unless-stopped":
		return "Restarts unless you stop it"
	case "on-failure":
		if c.MaxRetries > 0 {
			return "Restarts on failure, up to " + strconv.Itoa(c.MaxRetries) + " times"
		}
		return "Restarts on failure"
	}
	return c.RestartPolicy
}

func restartsFact(c *store.Container) string {
	count := "None so far"
	switch {
	case c.RestartCount == 1:
		count = "Once"
	case c.RestartCount > 1:
		count = strconv.Itoa(c.RestartCount) + " times"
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

// chartTop is the top of a share chart: a little above the peak, never below
// 5%, so an idle container draws a flat line near the floor instead of noise
// stretched to the full height.
func chartTop(fractions []float64) float64 {
	peak := 0.0
	for _, value := range fractions {
		peak = max(peak, value)
	}
	return min(1, max(0.05, peak*1.25))
}

func countWord(n int, singular, plural string) string {
	if n == 1 {
		return "1 " + singular
	}
	return strconv.Itoa(n) + " " + plural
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

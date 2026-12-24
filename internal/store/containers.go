package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/launch"
	"github.com/ryoku-dev/ryoport/internal/model"
)

// Container is one container as the window shows it: the inspect answer,
// the latest stats sample and, once asked for, the last lines of its log.
// CPU and memory history live in Snapshot.Metrics under the container's ID.
type Container struct {
	docker.Container
	Stats *docker.Stats
	// CPUPercent is the docker command's figure, 100 for one full core. It
	// needs two samples, so it is valid from the second one on.
	CPUPercent float64
	CPUValid   bool
	Logs       []docker.LogLine
	LogsAt     time.Time
	// Env holds NAME=value lines once RevealContainerEnv was asked for them.
	Env []string
	// logTail is how many lines the first read asked for.
	logTail int
}

const (
	// containerShell prefers bash and falls back to the sh every image has.
	containerShell = "command -v bash >/dev/null 2>&1 && exec bash || exec sh"
	// containerTerminalClass keeps terminals opened into containers under
	// the class of every other shell Ryoport opens.
	containerTerminalClass = "dev.ryoku.ryoport_ssh"
	containerEventDelay    = 250 * time.Millisecond
	containerMaxBackoff    = 10 * time.Minute
	containerEventsRetry   = time.Minute
	containerStopTimeout   = 10 * time.Second
	containerFixTimeout    = 5 * time.Minute
	containerLogTail       = 200
	// containerLogKeep bounds the lines a watched log holds in memory.
	containerLogKeep = 5000
)

var containerNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// containersOnScreen reports whether Home or the Containers section shows
// container rows, which is when their row figures are worth reading.
func containersOnScreen(focus Focus) bool {
	return focus.Visible && (focus.Page == PageHome || focus.Page == PageContainers)
}

// detectContainers looks for an engine again and publishes what it found.
func (s *Store) detectContainers(ctx context.Context) *docker.Client {
	caps, client := s.o.Containers(ctx)
	s.mu.Lock()
	changed := caps != s.host.Containers || (client == nil) != (s.containerClient == nil)
	s.host.Containers = caps
	s.containerClient = client
	if client == nil && len(s.containers) > 0 {
		s.dropContainersLocked(s.containers)
		s.containers = make(map[string]*Container)
		s.containerKeys = make(map[string]string)
		changed = true
	}
	if client == nil {
		changed = s.markSourceSuccessLocked(SourceContainers) || changed
	}
	if changed {
		s.publishLocked()
	}
	s.mu.Unlock()
	if changed {
		s.o.Invalidate()
		s.signalPollers()
	}
	return client
}

// refreshContainers reads the list and inspects only what changed since the
// last read, or what an event named. It reports whether an engine answered.
func (s *Store) refreshContainers() bool {
	s.containerRefresh.Lock()
	defer s.containerRefresh.Unlock()
	ctx := s.currentContext()
	s.mu.Lock()
	client := s.containerClient
	s.mu.Unlock()
	if client == nil {
		if client = s.detectContainers(ctx); client == nil {
			return false
		}
	}
	list, err := client.List(ctx)
	if err != nil && docker.ProblemOf(err) != docker.ProblemNone {
		if client = s.detectContainers(ctx); client == nil {
			return false
		}
		list, err = client.List(ctx)
	}
	if err != nil {
		s.setSourceError(SourceContainers, err)
		return docker.ProblemOf(err) == docker.ProblemNone
	}

	s.mu.Lock()
	current, keys, dirty := s.containers, s.containerKeys, s.containerDirty
	s.containerDirty = make(map[string]bool)
	s.mu.Unlock()
	nextKeys := make(map[string]string, len(list))
	keep := make([]string, 0, len(list))
	inspected := make(map[string]docker.Container)
	for _, item := range list {
		key := summaryKey(item)
		if current[item.Name] != nil && keys[item.Name] == key && !dirty[item.Name] {
			keep = append(keep, item.Name)
			nextKeys[item.Name] = key
			continue
		}
		detail, inspectErr := client.Inspect(ctx, item.Name)
		switch {
		case docker.NotFound(inspectErr):
			continue
		case inspectErr != nil:
			// Shown from the list for now; no key, so the next read inspects again.
			detail = docker.Container{ID: item.ID, Name: item.Name, Image: item.Image, State: item.State}
		default:
			nextKeys[item.Name] = key
		}
		inspected[item.Name] = detail
	}
	s.applyContainers(keep, inspected, nextKeys)
	return true
}

// summaryKey changes whenever the list entry says something an inspect
// would show differently. The status text's durations tick every minute, so
// only its bracketed parts count: the exit code and the health.
func summaryKey(item docker.Summary) string {
	var key strings.Builder
	key.WriteString(item.ID)
	key.WriteByte('|')
	key.WriteString(item.State)
	status := item.Status
	for {
		open := strings.IndexByte(status, '(')
		if open < 0 {
			break
		}
		end := strings.IndexByte(status[open:], ')')
		if end < 0 {
			break
		}
		key.WriteString(status[open : open+end+1])
		status = status[open+end+1:]
	}
	return key.String()
}

func (s *Store) applyContainers(keep []string, inspected map[string]docker.Container, keys map[string]string) {
	s.mu.Lock()
	next := make(map[string]*Container, len(keep)+len(inspected))
	for _, name := range keep {
		if entry := s.containers[name]; entry != nil {
			next[name] = entry
		}
	}
	for name, detail := range inspected {
		entry := &Container{Container: detail}
		if old := s.containers[name]; old != nil && old.ID == detail.ID {
			entry.Logs, entry.LogsAt, entry.logTail, entry.Env = old.Logs, old.LogsAt, old.logTail, old.Env
			if detail.State == "running" {
				entry.Stats, entry.CPUPercent, entry.CPUValid = old.Stats, old.CPUPercent, old.CPUValid
			}
			if reflect.DeepEqual(old, entry) {
				entry = old
			}
		}
		if detail.State != "running" {
			delete(s.containerPrev, name)
		}
		next[name] = entry
	}
	changed := len(next) != len(s.containers)
	gone := make(map[string]*Container)
	for name, entry := range s.containers {
		if next[name] == nil {
			gone[name] = entry
		}
		if next[name] != entry {
			changed = true
		}
	}
	s.dropContainersLocked(gone)
	s.containers = next
	s.containerKeys = keys
	changed = s.markSourceSuccessLocked(SourceContainers) || changed
	if changed {
		s.publishLocked()
	}
	s.mu.Unlock()
	if changed {
		s.o.Invalidate()
		s.signalPollers()
	}
}

// dropContainersLocked forgets the samples of containers that are gone, so a
// later container with the same name starts its charts from nothing.
func (s *Store) dropContainersLocked(gone map[string]*Container) {
	var metrics map[model.ID]map[model.Metric]*model.Series
	for name := range gone {
		id := model.NewID(model.KindContainer, name)
		if _, ok := s.metrics[id]; ok {
			// Published snapshots share the metrics map, so it is copied
			// once before the first delete.
			if metrics == nil {
				metrics = cloneMap(s.metrics)
			}
			delete(metrics, id)
		}
		delete(s.counters, id)
		delete(s.containerPrev, name)
		delete(s.containerDirty, name)
	}
	if metrics != nil {
		s.metrics = metrics
	}
}

func (s *Store) containerListLoop() {
	var last time.Time
	var backoff time.Duration
	wasFocused := false
	for {
		s.mu.Lock()
		focus, battery, ctx := s.focus, s.host.OnBattery, s.ctx
		reachable := s.containerClient != nil
		s.mu.Unlock()
		// Coming back to the window is when someone has just started the
		// engine or joined the group, so look again at once.
		if focus.Focused && !wasFocused && !reachable {
			last, backoff = time.Time{}, 0
		}
		wasFocused = focus.Focused
		cadence := interval(pollContainerList, focus, false, battery)
		if !reachable && backoff > cadence {
			cadence = backoff
		}
		delay := time.Duration(0)
		if !last.IsZero() {
			delay = max(0, cadence-s.o.Now().Sub(last))
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.pollWake():
			timer.Stop()
			continue
		case <-timer.C:
		}
		answered := s.refreshContainers()
		last = s.o.Now()
		if answered {
			backoff = 0
		} else {
			backoff = min(max(backoff, cadence)*2, containerMaxBackoff)
		}
	}
}

// containerEventsLoop keeps the engine's event stream open while the window
// is visible, so the list changes as soon as a container does.
func (s *Store) containerEventsLoop() {
	retry := time.Second
	for {
		s.mu.Lock()
		focus, client, ctx := s.focus, s.containerClient, s.ctx
		s.mu.Unlock()
		if !focus.Visible || client == nil {
			select {
			case <-ctx.Done():
				return
			case <-s.pollWake():
			}
			continue
		}
		stream, err := client.Events(ctx)
		if err == nil {
			retry = time.Second
			stop := make(chan struct{})
			go s.closeEventsWhenUnwatched(stream, client, stop)
			// Anything that happened while nobody listened is read now.
			s.markContainersDirty()
			s.refreshContainers()
			for {
				event, nextErr := stream.Next()
				if nextErr != nil {
					break
				}
				if event.Changes() {
					s.containerEvent(event.Name)
				}
			}
			close(stop)
			_ = stream.Close()
		}
		if ctx.Err() != nil {
			return
		}
		s.mu.Lock()
		watched := s.focus.Visible && s.containerClient == client
		s.mu.Unlock()
		if !watched {
			continue
		}
		timer := time.NewTimer(retry)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		retry = min(retry*2, containerEventsRetry)
	}
}

func (s *Store) closeEventsWhenUnwatched(stream *docker.EventStream, client *docker.Client, stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case <-s.pollWake():
			s.mu.Lock()
			watched := s.focus.Visible && s.containerClient == client
			s.mu.Unlock()
			if !watched {
				_ = stream.Close()
				return
			}
		}
	}
}

func (s *Store) markContainersDirty() {
	s.mu.Lock()
	for name := range s.containers {
		s.containerDirty[name] = true
	}
	s.mu.Unlock()
}

// containerEvent gathers a burst of events, a compose up sends dozens, into
// one refresh shortly after the first.
func (s *Store) containerEvent(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name != "" {
		s.containerDirty[name] = true
	}
	if s.containerDebounce != nil {
		return
	}
	s.containerDebounce = time.AfterFunc(containerEventDelay, func() {
		s.mu.Lock()
		s.containerDebounce = nil
		s.mu.Unlock()
		if s.currentContext().Err() == nil {
			s.refreshContainers()
		}
	})
}

func (s *Store) containerStatsLoop() {
	last := make(map[string]time.Time)
	var selected model.ID
	for {
		s.mu.Lock()
		focus, battery, ctx, client := s.focus, s.host.OnBattery, s.ctx, s.containerClient
		running := make([]string, 0, len(s.containers))
		for name, entry := range s.containers {
			if entry.State == "running" {
				running = append(running, name)
			}
		}
		s.mu.Unlock()
		if focus.Selected != selected {
			selected = focus.Selected
			if selected.Kind() == model.KindContainer {
				delete(last, selected.Key())
			}
		}
		for name := range last {
			if !slices.Contains(running, name) {
				delete(last, name)
			}
		}
		listShown := containersOnScreen(focus)
		now := s.o.Now()
		var next time.Duration
		var due []string
		for _, name := range running {
			if client == nil {
				break
			}
			isSelected := selected == model.NewID(model.KindContainer, name)
			if !isSelected && !listShown {
				continue
			}
			source := pollContainerRows
			if isSelected {
				source = pollContainerStats
			}
			cadence := interval(source, focus, isSelected, battery)
			if cadence == 0 {
				continue
			}
			remaining := cadence - now.Sub(last[name])
			if last[name].IsZero() || remaining <= 0 {
				due = append(due, name)
				continue
			}
			if next == 0 || remaining < next {
				next = remaining
			}
		}
		if len(due) > 0 {
			for _, name := range due {
				s.refreshContainerStats(client, name)
				last[name] = s.o.Now()
			}
			continue
		}
		if next == 0 {
			select {
			case <-ctx.Done():
				return
			case <-s.pollWake():
				continue
			}
		}
		timer := time.NewTimer(next)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.pollWake():
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (s *Store) refreshContainerStats(client *docker.Client, name string) {
	stats, err := client.Stats(s.currentContext(), name)
	if err != nil {
		return
	}
	s.mu.Lock()
	entry := s.containers[name]
	if entry == nil || entry.State != "running" {
		s.mu.Unlock()
		return
	}
	updated := *entry
	updated.Stats = &stats
	if previous, ok := s.containerPrev[name]; ok {
		updated.CPUPercent, updated.CPUValid = docker.CPUPercent(previous, stats)
	}
	s.containerPrev[name] = stats
	s.containers[name] = &updated
	s.pushContainerMetricsLocked(name, &updated)
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
}

func (s *Store) pushContainerMetricsLocked(name string, entry *Container) {
	stats := entry.Stats
	id := model.NewID(model.KindContainer, name)
	now := s.o.Now()
	samples := make([]metricSample, 0, 4)
	if entry.CPUValid {
		cpus := max(stats.OnlineCPUs, 1)
		samples = append(samples, metricSample{metric: model.MetricCPU, value: clamp01(entry.CPUPercent / 100 / float64(cpus))})
	}
	if stats.MemoryLimit > 0 {
		samples = append(samples, metricSample{metric: model.MetricMem, value: clamp01(float64(stats.MemoryUsed) / float64(stats.MemoryLimit))})
	}
	disk := stats.BlockRead + stats.BlockWrite
	net := stats.NetRx + stats.NetTx
	previous := s.counters[id]
	if !previous.at.IsZero() {
		samples = append(samples,
			metricSample{metric: model.MetricDisk, value: rate(now, disk, previous, previous.disk)},
			metricSample{metric: model.MetricNet, value: rate(now, net, previous, previous.net)},
		)
	}
	s.counters[id] = counterSample{at: now, disk: disk, net: net}
	s.pushMetricsLocked(id, samples, now)
}

// containerState maps the engine's state and health onto Ryoport's states.
func containerState(c docker.Container) model.State {
	switch c.State {
	case "running":
		switch c.Health {
		case "unhealthy":
			return model.StateDegraded
		case "starting":
			return model.StateStarting
		}
		return model.StateRunning
	case "paused":
		return model.StatePaused
	case "restarting":
		return model.StateStarting
	case "removing":
		return model.StateStopping
	case "dead":
		return model.StateError
	case "exited", "stopped":
		if c.ExitCode != 0 && !stoppedBySignal(c) {
			return model.StateError
		}
		return model.StateStopped
	case "created", "configured":
		return model.StateStopped
	}
	return model.StateUnknown
}

// stoppedBySignal reports the exit codes a plain stop leaves behind: 130, 137
// and 143 are Ctrl+C, a kill after the timeout, and a polite end. Without
// this, stopping a container would file it under failures.
func stoppedBySignal(c docker.Container) bool {
	return !c.OOMKilled && (c.ExitCode == 130 || c.ExitCode == 137 || c.ExitCode == 143)
}

func containerPrimary(c docker.Container) model.Verb {
	switch c.State {
	case "running":
		return model.VerbConnect
	case "created", "configured", "exited", "stopped":
		return model.VerbStart
	}
	return model.VerbNone
}

// containerDetail is the row's facts: the image, then the published ports
// once each, as "nginx:1.27, 8080→80".
func containerDetail(c docker.Container) string {
	var ports []string
	for _, port := range c.Ports {
		if !port.Published() {
			continue
		}
		text := strconv.Itoa(port.HostPort) + "→" + strconv.Itoa(port.ContainerPort)
		if port.Protocol != "" && port.Protocol != "tcp" {
			text += "/" + port.Protocol
		}
		if !slices.Contains(ports, text) {
			ports = append(ports, text)
		}
	}
	if len(ports) == 0 {
		return c.Image
	}
	return c.Image + ", " + strings.Join(ports, ", ")
}

// ContainerProof is the sentence that proves a container's state when the
// state alone does not: why it stopped, or how its health check stands.
func ContainerProof(c *Container) string {
	switch c.State {
	case "exited", "stopped":
		if c.ExitCode == 0 || stoppedBySignal(c.Container) {
			return ""
		}
		return exitWords(c.ExitCode, c.OOMKilled)
	case "dead":
		return i18n.T("The engine marked it dead")
	case "running":
		switch c.Health {
		case "unhealthy":
			return i18n.T("Health check failing")
		case "starting":
			return i18n.T("Health check starting")
		}
	}
	return ""
}

func containerAlerts(snap *Snapshot) []model.Alert {
	var alerts []model.Alert
	caps := snap.Host.Containers
	if caps.Installed && !caps.Reachable {
		engine := caps.Engine.Label()
		isDocker := caps.Engine == docker.EngineDocker
		switch caps.Problem {
		case docker.ProblemPermission:
			alert := model.Alert{ID: "containers-permission", Severity: model.SeverityWarn, Title: i18n.Tf("Ryoport can't reach %s", engine)}
			if isDocker {
				alert.Body = i18n.T("Your account isn't in the docker group. Add it, then log out and back in.")
				if snap.Host.Ryoku {
					alert.Fix = model.FixJoinDockerGroup
				}
			} else {
				alert.Body = i18n.Tf("Your account can't open the Podman socket at %s.", caps.Socket)
			}
			alerts = append(alerts, alert)
		case docker.ProblemNotRunning:
			alert := model.Alert{ID: "containers-not-running", Severity: model.SeverityWarn, Title: i18n.Tf("%s isn't running", engine)}
			switch {
			case isDocker && snap.Host.Ryoku:
				alert.Body = i18n.T("It runs apps in containers, each apart from the rest of this computer. Start it to see and run them here.")
				alert.Fix = model.FixStartContainers
			case isDocker:
				alert.Body = i18n.T("Start the Docker service to manage your containers here.")
			default:
				alert.Body = i18n.T("Start the Podman API socket to manage your containers here.")
			}
			alerts = append(alerts, alert)
		}
	}
	for name, entry := range snap.Containers {
		id := model.NewID(model.KindContainer, name)
		if containerState(entry.Container) == model.StateDegraded {
			alerts = append(alerts, model.Alert{
				ID: "container-unhealthy:" + name, Target: id,
				Severity: model.SeverityWarn, Title: i18n.Tf("%s is unhealthy", name), Body: ContainerProof(entry),
			})
		}
		if containerState(entry.Container) != model.StateError {
			continue
		}
		alerts = append(alerts, model.Alert{
			ID: "container-failed:" + name, Target: id,
			Severity: model.SeverityBad, Title: i18n.Tf("%s failed", name), Body: ContainerProof(entry), Since: entry.FinishedAt,
		})
	}
	return alerts
}

func (s *Store) containerTarget(name string) (*docker.Client, docker.Caps, error) {
	s.mu.Lock()
	client, caps := s.containerClient, s.host.Containers
	s.mu.Unlock()
	if !containerNamePattern.MatchString(name) {
		return nil, caps, errors.New(i18n.T("that isn't a container name"))
	}
	if client == nil {
		return nil, caps, errors.New(i18n.Tf("%s isn't reachable", caps.Engine.Label()))
	}
	return client, caps, nil
}

// containerAction runs one engine request for a container, shows pending as
// the row's state until the list has been read again, and records the result.
func (s *Store) containerAction(name string, pending model.State, success, failure string, fn func(context.Context, *docker.Client) error) {
	id := model.NewID(model.KindContainer, name)
	if pending != "" {
		s.mu.Lock()
		s.containerPending[name] = pending
		s.publishLocked()
		s.mu.Unlock()
		s.o.Invalidate()
	}
	s.runAction(id, success, failure, func(ctx context.Context) error {
		client, _, err := s.containerTarget(name)
		if err != nil {
			return err
		}
		return fn(ctx, client)
	}, func(bool) {
		s.mu.Lock()
		s.containerDirty[name] = true
		s.mu.Unlock()
		s.refreshContainers()
		if pending != "" {
			s.mu.Lock()
			delete(s.containerPending, name)
			s.publishLocked()
			s.mu.Unlock()
			s.o.Invalidate()
		}
	})
}

func (s *Store) StartContainer(name string) {
	s.containerAction(name, model.StateStarting, i18n.Tf("Started %s", name), i18n.Tf("Couldn't start %s", name), func(ctx context.Context, client *docker.Client) error {
		return client.Start(ctx, name)
	})
}

// StopContainer stops a container, killing it after timeout; zero uses the
// container's own stop timeout.
func (s *Store) StopContainer(name string, timeout time.Duration) {
	s.containerAction(name, model.StateStopping, i18n.Tf("Stopped %s", name), i18n.Tf("Couldn't stop %s", name), func(ctx context.Context, client *docker.Client) error {
		return client.Stop(ctx, name, timeout)
	})
}

func (s *Store) RestartContainer(name string) {
	s.containerAction(name, model.StateStarting, i18n.Tf("Restarted %s", name), i18n.Tf("Couldn't restart %s", name), func(ctx context.Context, client *docker.Client) error {
		return client.Restart(ctx, name, containerStopTimeout)
	})
}

func (s *Store) PauseContainer(name string) {
	s.containerAction(name, "", i18n.Tf("Paused %s", name), i18n.Tf("Couldn't pause %s", name), func(ctx context.Context, client *docker.Client) error {
		return client.Pause(ctx, name)
	})
}

func (s *Store) ResumeContainer(name string) {
	s.containerAction(name, "", i18n.Tf("Resumed %s", name), i18n.Tf("Couldn't resume %s", name), func(ctx context.Context, client *docker.Client) error {
		return client.Unpause(ctx, name)
	})
}

func (s *Store) KillContainer(name string) {
	s.containerAction(name, model.StateStopping, i18n.Tf("Killed %s", name), i18n.Tf("Couldn't kill %s", name), func(ctx context.Context, client *docker.Client) error {
		return client.Kill(ctx, name, "")
	})
}

// RemoveContainer deletes a container. force stops a running one first and
// volumes also deletes its anonymous volumes.
func (s *Store) RemoveContainer(name string, force, volumes bool) {
	s.containerAction(name, model.StateStopping, i18n.Tf("Removed %s", name), i18n.Tf("Couldn't remove %s", name), func(ctx context.Context, client *docker.Client) error {
		return client.Remove(ctx, name, force, volumes)
	})
}

// RefreshContainerLogs reads the last tail lines of a container's log into
// Snapshot.Containers[name].Logs. Once a log is held, only the lines written
// since are read and added. Reading is not an event; only a failure is
// recorded.
func (s *Store) RefreshContainerLogs(name string, tail int) {
	if tail <= 0 {
		tail = containerLogTail
	}
	go func() {
		id := model.NewID(model.KindContainer, name)
		client, _, err := s.containerTarget(name)
		var lines, held []docker.LogLine
		if err == nil {
			s.mu.Lock()
			entry := s.containers[name]
			s.mu.Unlock()
			if entry == nil {
				return
			}
			var since time.Time
			if n := len(entry.Logs); n > 0 && n >= min(tail, entry.logTail) {
				held, since = entry.Logs, entry.Logs[n-1].Time
			}
			lines, err = client.Logs(s.currentContext(), name, tail, entry.TTY, since)
		}
		if err != nil {
			s.finishAction(model.EventError, i18n.Tf("Couldn't read the log of %s", name), id, err)
			return
		}
		s.mu.Lock()
		entry := s.containers[name]
		if entry == nil {
			s.mu.Unlock()
			return
		}
		// Two reads can overlap; the lines another one already added stay out.
		if n := len(entry.Logs); len(held) > 0 && n > 0 {
			held = entry.Logs
			last := held[n-1].Time
			lines = slices.DeleteFunc(lines, func(line docker.LogLine) bool { return !line.Time.After(last) })
		}
		updated := *entry
		if len(held) > 0 {
			lines = append(slices.Clip(held), lines...)
			lines = lines[max(0, len(lines)-containerLogKeep):]
		} else {
			updated.logTail = tail
		}
		updated.Logs, updated.LogsAt = lines, s.o.Now()
		s.containers[name] = &updated
		s.publishLocked()
		s.mu.Unlock()
		s.o.Invalidate()
	}()
}

// OpenContainerShell opens a terminal inside a running container.
func (s *Store) OpenContainerShell(name string) {
	s.containerTerminal(name, "", i18n.Tf("Opened a terminal in %s", name), i18n.Tf("Couldn't open a terminal in %s", name), func(caps docker.Caps) []string {
		return caps.Command("exec", "-it", name, "sh", "-c", containerShell)
	})
}

// OpenContainerLogs follows a container's log live in a terminal.
func (s *Store) OpenContainerLogs(name string) {
	s.containerTerminal(name, " logs", i18n.Tf("Opened the log of %s", name), i18n.Tf("Couldn't open the log of %s", name), func(caps docker.Caps) []string {
		return caps.Command("logs", "-f", "--tail", strconv.Itoa(containerLogTail), name)
	})
}

// containerTerminal titles the window like SSH terminals, "docker: web" or
// "docker logs: web", so the two kinds read apart in a window list.
func (s *Store) containerTerminal(name, titleSuffix, success, failure string, argv func(docker.Caps) []string) {
	id := model.NewID(model.KindContainer, name)
	s.runAction(id, success, failure, func(context.Context) error {
		_, caps, err := s.containerTarget(name)
		if err != nil {
			return err
		}
		command := argv(caps)
		if command == nil {
			return errors.New(i18n.Tf("install the %s command to open a terminal here", string(caps.Engine)))
		}
		title := filepath.Base(caps.CLI) + titleSuffix + ": " + name
		return launch.Terminal(command, containerTerminalClass, title)
	}, nil)
}

// RunNew makes a container out of spec. It runs in a terminal, which shows how
// far the image is and stays open when something is wrong.
func (s *Store) RunNew(spec docker.RunSpec) {
	if err := spec.Check(); err != nil {
		return
	}
	s.engineTerminal(i18n.Tf("Getting %s", spec.Image), i18n.Tf("Couldn't run %s", spec.Image), i18n.Tf("Run %s", spec.Image), func(caps docker.Caps) []string { return caps.Command(spec.Args()...) })
}

// ComposeUp starts the project file describes.
func (s *Store) ComposeUp(file string) {
	s.engineTerminal(i18n.Tf("Starting %s", filepath.Base(filepath.Dir(file))), i18n.Tf("Couldn't start %s", file), i18n.Tf("Start %s", filepath.Base(filepath.Dir(file))), func(caps docker.Caps) []string {
		return caps.Command("compose", "-f", file, "up", "-d")
	})
}

func (s *Store) engineTerminal(success, failure, title string, argv func(docker.Caps) []string) {
	s.runAction("", success, failure, func(context.Context) error {
		s.mu.Lock()
		caps := s.host.Containers
		s.mu.Unlock()
		command := argv(caps)
		if command == nil {
			return errors.New(i18n.Tf("install the %s command to do that here", string(caps.Engine)))
		}
		return launch.Terminal(command, containerTerminalClass, title)
	}, nil)
}

// OpenContainerPort opens a published port in the browser.
func (s *Store) OpenContainerPort(name string, port docker.Port) {
	id := model.NewID(model.KindContainer, name)
	s.runAction(id, i18n.Tf("Opened port %s of %s", strconv.Itoa(port.HostPort), name), i18n.Tf("Couldn't open port %s of %s", strconv.Itoa(port.HostPort), name), func(context.Context) error {
		address := port.URL()
		if address == "" {
			return errors.New(i18n.T("that port isn't published"))
		}
		return launch.OpenURL(address)
	}, nil)
}

// StartContainerEngine starts the Docker service through ryoku-host, which
// speaks to systemd or runit, whichever the computer runs.
func (s *Store) StartContainerEngine() {
	host, err := exec.LookPath("ryoku-host")
	if err != nil {
		s.notice(model.EventWarn, i18n.T("Start the Docker service to manage your containers here."))
		return
	}
	s.runAction("", i18n.T("Started Docker"), i18n.T("Couldn't start Docker"), func(ctx context.Context) error {
		return runPrivileged(ctx, host, "svc", "--system", "start", "docker")
	}, func(ok bool) {
		if ok {
			s.awaitContainers(15 * time.Second)
		}
	})
}

// GrantContainerAccess adds the user to the docker group through ryoku-host's
// Containers permission. The group only applies from the next login.
func (s *Store) GrantContainerAccess() {
	host, err := exec.LookPath("ryoku-host")
	if err != nil {
		s.notice(model.EventWarn, i18n.T("Add your account to the docker group, then log out and back in."))
		return
	}
	s.runAction("", i18n.T("Added you to the docker group. Log out and back in to use it"), i18n.T("Couldn't add you to the docker group"), func(ctx context.Context) error {
		self, permissions, err := hostPermissions(ctx, host)
		if err != nil {
			return err
		}
		if !slices.Contains(permissions, "containers") {
			permissions = append(permissions, "containers")
		}
		return runPrivileged(ctx, host, "users", "set-perms", self, strings.Join(permissions, ","))
	}, nil)
}

// hostPermissions reads the signed-in account and the permissions it holds,
// because set-perms replaces the whole set.
func hostPermissions(ctx context.Context, host string) (string, []string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, host, "users", "list").Output()
	if err != nil {
		return "", nil, fmt.Errorf(i18n.T("read your account: %w"), err)
	}
	var answer struct {
		Self  string `json:"self"`
		Users []struct {
			Name        string   `json:"name"`
			Permissions []string `json:"permissions"`
		} `json:"users"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		return "", nil, fmt.Errorf(i18n.T("read your account: %w"), err)
	}
	for _, user := range answer.Users {
		if user.Name == answer.Self && answer.Self != "" {
			return user.Name, user.Permissions, nil
		}
	}
	return "", nil, errors.New(i18n.T("ryoku-host didn't name your account"))
}

func runPrivileged(ctx context.Context, argv ...string) error {
	ctx, cancel := context.WithTimeout(ctx, containerFixTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "pkexec", argv...).CombinedOutput()
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		switch exitErr.ExitCode() {
		case 126:
			return errors.New(i18n.T("authentication was dismissed"))
		case 127:
			// nothing on this desktop asks for the password, but sudo can
			asks := append([]string{"sh", "-c", `sudo "$@" || { printf '\nPress Enter to close\n'; read _; }`, "sh"}, argv...)
			if launch.Terminal(asks, containerTerminalClass, "Password needed") == nil {
				return errors.New(i18n.T("it needs your password. Type it in the terminal that opened"))
			}
			return errors.New(i18n.Tf("not authorised. In a terminal: sudo %s", strings.Join(argv, " ")))
		}
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return errors.New(last)
	}
	return err
}

// awaitContainers looks for the engine every second until it answers or the
// wait runs out, since a service that was just started takes a moment to
// open its socket.
func (s *Store) awaitContainers(wait time.Duration) {
	deadline := s.o.Now().Add(wait)
	for {
		if s.refreshContainers() || !s.o.Now().Before(deadline) {
			return
		}
		select {
		case <-s.currentContext().Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (s *Store) notice(level model.EventLevel, text string) {
	s.mu.Lock()
	s.pushNoticeLocked(level, text, "", "")
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
}

package store

import (
	"slices"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/model"
)

// ContainerProject is one compose project as the Containers overview shows
// it: its containers by name and how many of them run.
type ContainerProject struct {
	Name       string
	WorkingDir string
	Names      []string
	Running    int
	Failed     int
}

// ContainerTotals counts the containers by the state their rows show and
// adds up what the running ones use.
type ContainerTotals struct {
	Running, Paused, Stopped, Failed int
	// CPU is the summed share of the whole host, oldest sample first, aligned
	// at the newest sample because every container started its series at a
	// different time.
	CPU         []float64
	MemoryUsed  uint64
	MemoryTotal uint64
	Standalone  []string
}

// ContainerProjects lists the compose projects by name. A container that
// belongs to none is left out; ContainerTotals names those.
func ContainerProjects(snap *Snapshot) []ContainerProject {
	if snap == nil {
		return nil
	}
	byName := make(map[string]*ContainerProject)
	for name, entry := range snap.Containers {
		project := entry.Compose.Project
		if project == "" {
			continue
		}
		group := byName[project]
		if group == nil {
			group = &ContainerProject{Name: project}
			byName[project] = group
		}
		if group.WorkingDir == "" {
			group.WorkingDir = entry.Compose.WorkingDir
		}
		group.Names = append(group.Names, name)
		if entry.State == "running" {
			group.Running++
		}
		if containerState(entry.Container) == model.StateError {
			group.Failed++
		}
	}
	out := make([]ContainerProject, 0, len(byName))
	for _, group := range byName {
		slices.Sort(group.Names)
		out = append(out, *group)
	}
	slices.SortFunc(out, func(a, b ContainerProject) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// SumContainers totals every container. The memory total is the host's when
// the Now board has read it; otherwise the largest limit among the running
// containers, which is the host's memory for any container run without one.
func SumContainers(snap *Snapshot) ContainerTotals {
	var totals ContainerTotals
	if snap == nil {
		return totals
	}
	totals.MemoryTotal = snap.HostStats.MemoryTotal
	var limit uint64
	for name, entry := range snap.Containers {
		if entry.Compose.Project == "" {
			totals.Standalone = append(totals.Standalone, name)
		}
		switch containerState(entry.Container) {
		case model.StateError:
			totals.Failed++
			continue
		case model.StatePaused:
			totals.Paused++
			continue
		case model.StateStopped:
			totals.Stopped++
			continue
		}
		if entry.State != "running" {
			continue
		}
		totals.Running++
		if entry.Stats != nil {
			totals.MemoryUsed += entry.Stats.MemoryUsed
			limit = max(limit, entry.Stats.MemoryLimit)
		}
		series := snap.Series(model.NewID(model.KindContainer, name), model.MetricCPU)
		if series == nil || series.Len() == 0 {
			continue
		}
		values := series.Values()
		if len(values) > len(totals.CPU) {
			grown := make([]float64, len(values))
			copy(grown[len(values)-len(totals.CPU):], totals.CPU)
			totals.CPU = grown
		}
		offset := len(totals.CPU) - len(values)
		for i, value := range values {
			totals.CPU[offset+i] += value
		}
	}
	if totals.MemoryTotal == 0 {
		totals.MemoryTotal = limit
	}
	slices.Sort(totals.Standalone)
	return totals
}

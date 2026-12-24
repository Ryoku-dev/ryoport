package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/launch"
	"github.com/ryoku-dev/ryoport/internal/model"
)

// ProjectAction is one thing done to every container of a compose project.
type ProjectAction string

const (
	ProjectStart   ProjectAction = "start"
	ProjectStop    ProjectAction = "stop"
	ProjectRestart ProjectAction = "restart"
	ProjectRemove  ProjectAction = "remove"
	// ProjectUpdate pulls newer images and recreates what changed. It runs
	// in a terminal, because it can ask, take long and fail in long words.
	ProjectUpdate ProjectAction = "update"
)

// Project acts on a whole compose project in the order its services depend on
// each other: what others wait for starts first and stops last.
func (s *Store) Project(project string, action ProjectAction) {
	if action == ProjectUpdate {
		s.projectUpdate(project)
		return
	}
	var levels [][]string
	switch action {
	case ProjectStart:
		levels = projectLevels(s.Snapshot(), project, func(state string) bool { return state != "running" && state != "paused" })
	case ProjectStop:
		levels = projectLevels(s.Snapshot(), project, func(state string) bool { return state == "running" || state == "restarting" || state == "paused" })
	default:
		levels = projectLevels(s.Snapshot(), project, func(string) bool { return true })
	}
	pending, past, failed := model.StateStarting, i18n.Tf("Started %s", project), i18n.Tf("Couldn't start %s", project)
	switch action {
	case ProjectStop:
		pending, past, failed = model.StateStopping, i18n.Tf("Stopped %s", project), i18n.Tf("Couldn't stop %s", project)
	case ProjectRestart:
		past, failed = i18n.Tf("Restarted %s", project), i18n.Tf("Couldn't restart %s", project)
	case ProjectRemove:
		pending, past, failed = model.StateStopping, i18n.Tf("Removed %s", project), i18n.Tf("Couldn't remove %s", project)
	}
	if action == ProjectStop || action == ProjectRemove {
		slices.Reverse(levels)
	}
	names := slices.Concat(levels...)
	if len(names) == 0 {
		return
	}
	s.mu.Lock()
	for _, name := range names {
		s.containerPending[name] = pending
	}
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()

	s.runAction(model.NewID(model.KindProject, project), past, failed, func(ctx context.Context) error {
		client, _, err := s.containerTarget(names[0])
		if err != nil {
			return err
		}
		for _, level := range levels {
			if err := eachContainer(level, func(name string) error {
				switch action {
				case ProjectStart:
					return client.Start(ctx, name)
				case ProjectStop:
					return client.Stop(ctx, name, 0)
				case ProjectRestart:
					return client.Restart(ctx, name, containerStopTimeout)
				}
				return client.Remove(ctx, name, true, false)
			}); err != nil {
				return err
			}
		}
		return nil
	}, func(bool) {
		s.mu.Lock()
		for _, name := range names {
			s.containerDirty[name] = true
		}
		s.mu.Unlock()
		s.refreshContainers()
		s.mu.Lock()
		for _, name := range names {
			delete(s.containerPending, name)
		}
		s.publishLocked()
		s.mu.Unlock()
		s.o.Invalidate()
	})
}

func eachContainer(names []string, do func(string) error) error {
	errs := make([]error, len(names))
	var wait sync.WaitGroup
	for i, name := range names {
		wait.Go(func() {
			if err := do(name); err != nil {
				errs[i] = fmt.Errorf("%s: %w", name, err)
			}
		})
	}
	wait.Wait()
	return errors.Join(errs...)
}

// projectLevels sorts the project's containers that pass want into groups:
// every service in a group depends only on services in earlier groups. A
// cycle, which compose refuses anyway, lands in one last group.
func projectLevels(snap *Snapshot, project string, want func(state string) bool) [][]string {
	services := make(map[string][]string)
	depends := make(map[string][]string)
	for name, entry := range snap.Containers {
		if entry.Compose.Project != project {
			continue
		}
		service := entry.Compose.Service
		if service == "" {
			service = name
		}
		services[service] = append(services[service], name)
		depends[service] = entry.Compose.DependsOn
	}
	placed := make(map[string]bool)
	var levels [][]string
	for len(placed) < len(services) {
		var ready []string
		for service := range services {
			if !placed[service] && !slices.ContainsFunc(depends[service], func(other string) bool { return services[other] != nil && !placed[other] }) {
				ready = append(ready, service)
			}
		}
		if len(ready) == 0 {
			for service := range services {
				if !placed[service] {
					ready = append(ready, service)
				}
			}
		}
		var level []string
		for _, service := range ready {
			placed[service] = true
			for _, name := range services[service] {
				if want(snap.Containers[name].State) {
					level = append(level, name)
				}
			}
		}
		if len(level) > 0 {
			slices.Sort(level)
			levels = append(levels, level)
		}
	}
	return levels
}

// projectSource is where the project's compose files are.
func (s *Store) projectSource(project string) (dir string, files []string) {
	for _, entry := range s.Snapshot().Containers {
		if entry.Compose.Project == project && entry.Compose.WorkingDir != "" {
			return entry.Compose.WorkingDir, entry.Compose.Files
		}
	}
	return "", nil
}

func (s *Store) projectUpdate(project string) {
	id := model.NewID(model.KindProject, project)
	s.runAction(id, i18n.Tf("Opened the update of %s", project), i18n.Tf("Couldn't update %s", project), func(context.Context) error {
		dir, files := s.projectSource(project)
		if dir == "" {
			return errors.New(i18n.T("its compose folder isn't known"))
		}
		if _, err := os.Stat(dir); err != nil {
			return fmt.Errorf(i18n.T("its folder %s is gone"), dir)
		}
		s.mu.Lock()
		caps := s.host.Containers
		s.mu.Unlock()
		args := []string{"compose", "-p", project, "--project-directory", dir}
		for _, file := range files {
			args = append(args, "-f", file)
		}
		compose := caps.Command(args...)
		// Positional arguments keep every path out of the script's own text.
		script := `"$@" pull && "$@" up -d; echo; printf 'Press Enter to close. '; read _`
		return launch.Terminal(append([]string{"sh", "-c", script, "sh"}, compose...), containerTerminalClass, "Update "+project)
	}, nil)
}

func (s *Store) OpenProjectFolder(project string) {
	s.runAction(model.NewID(model.KindProject, project), i18n.Tf("Opened the folder of %s", project), i18n.Tf("Couldn't open the folder of %s", project), func(context.Context) error {
		dir, _ := s.projectSource(project)
		if dir == "" {
			return errors.New(i18n.T("its compose folder isn't known"))
		}
		return launch.OpenPath(dir)
	}, nil)
}

func (s *Store) OpenComposeFile(project string) {
	s.runAction(model.NewID(model.KindProject, project), i18n.Tf("Opened the compose file of %s", project), i18n.Tf("Couldn't open the compose file of %s", project), func(context.Context) error {
		_, files := s.projectSource(project)
		if len(files) == 0 {
			return errors.New(i18n.T("its compose file isn't known"))
		}
		return launch.OpenPath(files[0])
	}, nil)
}

// RevealContainerEnv reads a container's environment into the snapshot. It
// stays out of the inspect answer because the values are often secrets.
func (s *Store) RevealContainerEnv(name string) {
	go func() {
		id := model.NewID(model.KindContainer, name)
		client, _, err := s.containerTarget(name)
		var env []string
		if err == nil {
			env, err = client.Env(s.currentContext(), name)
		}
		if err != nil {
			s.finishAction(model.EventError, i18n.Tf("Couldn't read the environment of %s", name), id, err)
			return
		}
		s.mu.Lock()
		if entry := s.containers[name]; entry != nil {
			updated := *entry
			updated.Env = env
			s.containers[name] = &updated
			s.publishLocked()
		}
		s.mu.Unlock()
		s.o.Invalidate()
	}()
}

// RefreshStorage reads images, volumes and networks into Snapshot.Storage.
func (s *Store) RefreshStorage() {
	s.mu.Lock()
	client := s.containerClient
	if client == nil || s.storage.Loading {
		s.mu.Unlock()
		return
	}
	s.storage.Loading = true
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
	go func() {
		storage, err := client.Storage(s.currentContext())
		s.mu.Lock()
		s.storage.Loading, s.storage.At, s.storage.Error = false, s.o.Now(), firstLine(err)
		if err == nil {
			s.storage.Storage = storage
		}
		s.publishLocked()
		s.mu.Unlock()
		s.o.Invalidate()
	}()
}

// storageAction changes what the engine keeps and reads it again.
func (s *Store) storageAction(success, failure string, fn func(context.Context, *docker.Client) error) {
	s.runAction("storage:", success, failure, func(ctx context.Context) error {
		s.mu.Lock()
		client := s.containerClient
		s.mu.Unlock()
		if client == nil {
			return errors.New(i18n.T("the container engine isn't reachable"))
		}
		return fn(ctx, client)
	}, func(bool) { s.RefreshStorage() })
}

func (s *Store) RemoveImage(image docker.Image) {
	s.storageAction(i18n.Tf("Removed image %s", image.Label()), i18n.Tf("Couldn't remove image %s", image.Label()), func(ctx context.Context, client *docker.Client) error {
		return client.RemoveImage(ctx, image.ID, len(image.Tags) > 1)
	})
}

func (s *Store) RemoveVolume(name string) {
	s.storageAction(i18n.Tf("Removed volume %s", name), i18n.Tf("Couldn't remove volume %s", name), func(ctx context.Context, client *docker.Client) error {
		return client.RemoveVolume(ctx, name)
	})
}

func (s *Store) RemoveNetwork(network docker.EngineNetwork) {
	s.storageAction(i18n.Tf("Removed network %s", network.Name), i18n.Tf("Couldn't remove network %s", network.Name), func(ctx context.Context, client *docker.Client) error {
		return client.RemoveNetwork(ctx, network.ID)
	})
}

func (s *Store) PruneImages() {
	go func() {
		s.mu.Lock()
		client := s.containerClient
		s.mu.Unlock()
		if client == nil {
			return
		}
		freed, err := client.PruneImages(s.currentContext())
		if err != nil {
			s.finishAction(model.EventError, i18n.T("Couldn't remove unused images"), "", err)
		} else {
			s.finishAction(model.EventOK, i18n.Tf("Freed %s of images and build cache", gigabytes(freed)), "", nil)
		}
		s.RefreshStorage()
	}()
}

func gigabytes(bytes int64) string {
	if bytes < 1e9 {
		return i18n.Tf("%d MB", bytes/1e6)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(bytes)/1e9), ".0") + " GB"
}

const storageStale = time.Minute

// Stale reports a storage list old enough to read again when it is shown.
func (c ContainerStorage) Stale(now time.Time) bool {
	return !c.Loading && now.Sub(c.At) > storageStale
}

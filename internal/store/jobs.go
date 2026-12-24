package store

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/internal/config"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/update"
	"github.com/ryoku-dev/ryoport/internal/xdg"
)

type jobRunner func(context.Context, func(build.Event)) (string, error)

func (s *Store) startJob(title string, target model.ID, successVerb string, run jobRunner) string {
	s.mu.Lock()
	s.nextID++
	id := "job-" + strconv.FormatUint(s.nextID, 10)
	ctx, cancel := context.WithCancel(s.ctx)
	s.jobs[id] = &runningJob{job: model.Job{
		ID: id, Target: target, Title: title, Phase: "Starting", Progress: -1,
		Started: s.o.Now(), State: model.JobRunning, Cancelable: true,
	}, cancel: cancel}
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()

	go func() {
		if target != "" {
			lock := s.resourceLock(target)
			lock.Lock()
			defer lock.Unlock()
		}
		result, err := run(ctx, func(event build.Event) { s.applyJobEvent(id, event) })
		s.finishJob(id, result, successVerb, err)
	}()
	return id
}

func (s *Store) applyJobEvent(id string, event build.Event) {
	s.mu.Lock()
	running := s.jobs[id]
	if running == nil || running.job.State != model.JobRunning {
		s.mu.Unlock()
		return
	}
	applyBuildEvent(&running.job, event)
	if running.job.Target == "" && event.Name != "" && event.Name != "virtio-win" {
		running.job.Target = model.NewID(model.KindMachine, event.Name)
	}
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
}

func applyBuildEvent(job *model.Job, event build.Event) {
	switch event.Phase {
	case build.PhaseResolve:
		job.Phase = "Resolving"
	case build.PhaseDownload:
		job.Phase = "Downloading"
	case build.PhaseConfig:
		job.Phase = "Writing config"
	case build.PhaseDone:
		job.Phase = "Finishing"
	case build.PhaseCancelled:
		job.Phase = "Cancelling"
	case build.PhaseError:
		job.Phase = firstNonempty(event.Message, "Failed")
	case build.PhaseLog:
		if done, ok := barPercent(event.Line); ok {
			job.Progress = done
			break
		}
		if line := cleanLogLine(event.Line); line != "" {
			job.Detail = line
			log := job.Log
			if len(log) >= 8 {
				log = log[len(log)-7:]
			}
			next := make([]string, len(log), len(log)+1)
			copy(next, log)
			job.Log = append(next, line)
		}
	}
	if event.Progress != nil {
		job.Done = event.Progress.Recv
		job.Total = event.Progress.Total
		job.Rate = event.Progress.BPS
		job.Progress = -1
		if job.Total > 0 {
			job.Progress = clamp01(float64(job.Done) / float64(job.Total))
		}
	}
}

// barPercent reads curl's bar, "#######   28.0%", which quickget prints while
// it downloads.
func barPercent(line string) (float64, bool) {
	fields := strings.Fields(line)
	if len(fields) == 0 || !strings.HasSuffix(fields[len(fields)-1], "%") || strings.Trim(strings.Join(fields[:len(fields)-1], ""), "#=O-") != "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(strings.TrimSuffix(fields[len(fields)-1], "%"), 64)
	return clamp01(value / 100), err == nil
}

// cleanLogLine turns a line of quickget or download output into something a
// person reads at a glance: list bullets go, a bare "URL: ..." line becomes
// the host it comes from, and runs of spaces collapse.
func cleanLogLine(line string) string {
	line = strings.Join(strings.Fields(line), " ")
	for _, bullet := range []string{"- ", "* ", "> "} {
		line = strings.TrimPrefix(line, bullet)
	}
	if rest, ok := strings.CutPrefix(line, "URL: "); ok {
		if parsed, err := url.Parse(strings.TrimSpace(rest)); err == nil && parsed.Host != "" {
			return i18n.Tf("From %s", parsed.Host)
		}
	}
	const most = 120
	if runes := []rune(line); len(runes) > most {
		line = string(runes[:most-1]) + "…"
	}
	return line
}

func (s *Store) finishJob(id, result, successVerb string, err error) {
	s.mu.Lock()
	running := s.jobs[id]
	if running == nil {
		s.mu.Unlock()
		return
	}
	running.job.Finished = s.o.Now()
	running.job.Cancelable = false
	level := model.EventOK
	text := i18n.Tf("%s finished", running.job.Title)
	if successVerb != "" {
		name := result
		if name == "" {
			name = running.job.Target.Key()
		}
		if name != "" {
			text = fmt.Sprintf(successVerb, name)
		}
	}
	if errors.Is(err, context.Canceled) {
		running.job.State = model.JobCancelled
		running.job.Phase = "Cancelled"
		level = model.EventWarn
		text = i18n.Tf("Cancelled %s", strings.ToLower(running.job.Title))
	} else if err != nil {
		running.job.State = model.JobFailed
		running.job.Err = firstLine(err)
		running.job.Phase = running.job.Err
		level = model.EventError
		text = i18n.Tf("Couldn't %s: %s", strings.ToLower(running.job.Title), running.job.Err)
	} else {
		running.job.State = model.JobDone
		running.job.Phase = "Done"
		running.job.Progress = 1
	}
	target := running.job.Target
	s.recordLocked(level, text, target, firstLine(err))
	s.pushNoticeLocked(level, text, target, "")
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
	time.AfterFunc(30*time.Minute, s.publish)
	if err == nil || result != "" {
		switch target.Kind() {
		case model.KindMachine:
			go s.refreshMachines()
		case model.KindPassthrough:
			go s.refreshPassthrough()
		}
	}
}

func (s *Store) Cancel(jobID string) {
	s.mu.Lock()
	job := s.jobs[jobID]
	if job != nil && job.job.State == model.JobRunning && job.cancel != nil {
		job.job.Phase = "Cancelling"
		job.cancel()
		s.publishLocked()
	}
	s.mu.Unlock()
	if job != nil {
		s.o.Invalidate()
	}
}

func sortJobs(jobs []model.Job) {
	sort.SliceStable(jobs, func(i, j int) bool {
		if (jobs[i].State == model.JobRunning) != (jobs[j].State == model.JobRunning) {
			return jobs[i].State == model.JobRunning
		}
		return jobs[i].Started.After(jobs[j].Started)
	})
}

func (s *Store) LoadCatalog(refresh bool) {
	s.mu.Lock()
	if s.catalogLoading || (!refresh && s.loaded[SourceCatalog] && s.errors[SourceCatalog] == "") {
		s.mu.Unlock()
		return
	}
	s.catalogLoading = true
	delete(s.errors, SourceCatalog)
	delete(s.loaded, SourceCatalog)
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()

	go func() {
		catalog, err := s.o.Build.Catalog(s.currentContext(), refresh)
		s.mu.Lock()
		s.catalogLoading = false
		if err == nil {
			s.catalog.OS = catalog
		} else {
			s.errors[SourceCatalog] = firstLine(err)
		}
		s.loaded[SourceCatalog] = true
		s.publishLocked()
		s.mu.Unlock()
		s.o.Invalidate()
		s.prefetchLogos(catalog)
	}()
}

func (s *Store) refreshTemplates() {
	s.mu.Lock()
	templates, err := build.Templates()
	if err != nil {
		s.pushNoticeLocked(model.EventWarn, i18n.Tf("Couldn't load machine templates: %s", firstLine(err)), "", "")
	} else {
		s.catalog.Templates = templates
	}
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
}

func (s *Store) prefetchLogos(systems []build.OS) {
	slugs := make([]string, 0, len(systems))
	for _, system := range systems {
		slugs = append(slugs, system.OS)
	}
	s.resolveLogos(slugs)
}

func (s *Store) resolveLogos(slugs []string) {
	seen := make(map[string]bool, len(slugs))
	for _, slug := range slugs {
		if seen[slug] || !validLogoSlug(slug) {
			continue
		}
		seen[slug] = true
		s.mu.Lock()
		resolved := s.catalog.Logos[slug] != ""
		requested := s.logosRequested[slug]
		s.mu.Unlock()
		if resolved {
			continue
		}
		if path := cachedLogo(slug); path != "" {
			s.publishLogo(slug, path)
			continue
		}
		if requested {
			continue
		}
		s.mu.Lock()
		if s.catalog.Logos[slug] != "" || s.logosRequested[slug] {
			s.mu.Unlock()
			continue
		}
		s.logosRequested[slug] = true
		s.mu.Unlock()
		go s.fetchLogo(slug)
	}
}

func (s *Store) fetchLogo(slug string) {
	ctx := s.currentContext()
	select {
	case s.logoSlots <- struct{}{}:
	case <-ctx.Done():
		return
	}
	logo := s.o.Build.Prefetch(ctx, []string{slug})[slug]
	<-s.logoSlots
	if logo != "" {
		s.publishLogo(slug, logo)
	}
}

func cachedLogo(slug string) string {
	for _, extension := range []string{".svg", ".png"} {
		path := filepath.Join(xdg.IconCache(), slug+extension)
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return path
		}
	}
	return ""
}

func validLogoSlug(slug string) bool {
	if slug == "" {
		return false
	}
	first := slug[0]
	if (first < 'a' || first > 'z') && (first < '0' || first > '9') {
		return false
	}
	for _, char := range slug {
		alpha := char >= 'a' && char <= 'z'
		digit := char >= '0' && char <= '9'
		if alpha || digit || char == '.' || char == '_' || char == '-' {
			continue
		}
		return false
	}
	return true
}

func (s *Store) publishLogo(osName, logo string) {
	s.mu.Lock()
	updated := cloneMap(s.catalog.Logos)
	updated[osName] = logo
	s.catalog.Logos = updated
	for name, machine := range s.machines {
		if machine.OS == osName {
			copyValue := *machine
			copyValue.Logo = logo
			s.machines[name] = &copyValue
		}
	}
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
}

func (s *Store) CheckUpdate() {
	go func() {
		info, err := s.o.Update.Check(s.currentContext())
		s.mu.Lock()
		s.loaded[SourceUpdate] = true
		s.settings.Updates.LastCheck = s.o.Now()
		if err != nil {
			s.errors[SourceUpdate] = firstLine(err)
		} else {
			s.update = info
			delete(s.errors, SourceUpdate)
		}
		if saveErr := config.Save(s.settings); saveErr != nil && err == nil {
			s.errors[SourceUpdate] = firstLine(saveErr)
		}
		s.publishLocked()
		s.mu.Unlock()
		s.o.Invalidate()
	}()
}

func (s *Store) ApplyUpdate() {
	s.mu.Lock()
	info := s.update
	s.mu.Unlock()
	s.startJob(i18n.T("Apply update"), "", i18n.T("Updated %s"), func(ctx context.Context, _ func(build.Event)) (string, error) {
		err := s.o.Update.Apply(ctx, info, func(done, total int64) {
			s.applyUpdateProgress(done, total)
		})
		if err == nil {
			s.mu.Lock()
			s.update.Available = false
			s.update.RestartPending = true
			s.publishLocked()
			s.mu.Unlock()
			s.o.Invalidate()
		}
		return "Ryoport", err
	})
}

func (s *Store) applyUpdateProgress(done, total int64) {
	s.mu.Lock()
	for _, running := range s.jobs {
		if running.job.State == model.JobRunning && running.job.Title == i18n.T("Apply update") {
			running.job.Phase = "Downloading"
			running.job.Done = done
			running.job.Total = total
			running.job.Progress = -1
			if total > 0 {
				running.job.Progress = clamp01(float64(done) / float64(total))
			}
			break
		}
	}
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
}

func (s *Store) Relaunch() {
	go func() {
		if err := update.Relaunch(); err != nil {
			s.finishAction(model.EventError, i18n.T("Couldn't relaunch Ryoport"), "", err)
			return
		}
		s.o.Quit()
	}()
}

func firstNonempty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// Making is the name a job is creating, read back from its title.
func Making(title string) (string, bool) {
	before, after, _ := strings.Cut(i18n.T("Create %s"), "%s")
	name, ok := strings.CutPrefix(title, before)
	if !ok {
		return "", false
	}
	return strings.CutSuffix(name, after)
}

// PhaseWords is a job's phase as it is drawn. The phase itself stays English:
// the window reads it to tell which step a job is on.
func PhaseWords(phase string) string {
	switch phase {
	case "Starting":
		return i18n.T("Starting")
	case "Resolving":
		return i18n.T("Resolving")
	case "Downloading":
		return i18n.T("Downloading")
	case "Writing config":
		return i18n.T("Writing config")
	case "Finishing":
		return i18n.T("Finishing")
	case "Cancelling":
		return i18n.T("Cancelling")
	case "Cancelled":
		return i18n.T("Cancelled")
	case "Done":
		return i18n.T("Done")
	case "Failed":
		return i18n.T("Failed")
	}
	return phase
}

package store

import (
	"cmp"
	"context"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/internal/config"
	"github.com/ryoku-dev/ryoport/internal/console"
	"github.com/ryoku-dev/ryoport/internal/launch"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/passthrough"
	"github.com/ryoku-dev/ryoport/internal/qmp"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/vm"
	"github.com/ryoku-dev/ryoport/internal/xdg"
)

func (s *Store) resourceLock(id model.ID) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	lock := s.locks[id]
	if lock == nil {
		lock = &sync.Mutex{}
		s.locks[id] = lock
	}
	return lock
}

func (s *Store) runAction(target model.ID, success, failure string, fn func(context.Context) error, after func(bool)) {
	go func() {
		lock := s.resourceLock(target)
		lock.Lock()
		defer lock.Unlock()
		err := fn(s.currentContext())
		if after != nil {
			after(err == nil)
		}
		if err != nil {
			s.finishAction(model.EventError, failure, target, err)
			return
		}
		s.finishAction(model.EventOK, success, target, nil)
	}()
}

func (s *Store) finishAction(level model.EventLevel, text string, target model.ID, err error) {
	if err != nil {
		text += ": " + firstLine(err)
	}
	s.mu.Lock()
	s.recordLocked(level, text, target, firstLine(err))
	s.pushNoticeLocked(level, text, target, "")
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
}

func (s *Store) recordLocked(level model.EventLevel, text string, target model.ID, detail string) {
	s.appendEventLocked(model.Event{At: s.o.Now(), Target: target, Level: level, Text: text, Detail: detail})
}

func (s *Store) appendEventLocked(event model.Event) {
	s.events = append([]model.Event{event}, s.events...)
	if len(s.events) > 200 {
		s.events = s.events[:200]
	}
	if s.log != nil {
		_ = s.log.Append(event)
	}
}

// noteAlertsLocked puts each new problem of a server or a container in the
// history, at the time it began, so it can be read about once it is mended.
func (s *Store) noteAlertsLocked(alerts []model.Alert) {
	now, open := s.o.Now(), make(map[string]bool, len(alerts))
	for _, alert := range alerts {
		if kind := alert.Target.Kind(); kind != model.KindServer && kind != model.KindContainer && kind != model.KindHostedContainer || strings.HasPrefix(alert.ID, "job:") {
			continue
		}
		key := alert.ID + alert.Since.String()
		open[key] = true
		if s.alerted[key] {
			continue
		}
		// one still open from the last time Ryoport ran is there already
		since := alert.Since
		if since.IsZero() {
			since = now.Add(-24 * time.Hour)
		}
		if slices.ContainsFunc(s.events, func(e model.Event) bool {
			return e.Target == alert.Target && e.Text == alert.Title && !e.At.Before(since.Truncate(time.Second))
		}) {
			continue
		}
		level := model.EventWarn
		if alert.Severity == model.SeverityBad {
			level = model.EventError
		}
		event := model.Event{At: now, Target: alert.Target, Level: level, Text: alert.Title, Detail: alert.Body}
		if !alert.Since.IsZero() {
			event.At = alert.Since
		}
		s.appendEventLocked(event)
	}
	s.alerted = open
}

func (s *Store) pushNoticeLocked(level model.EventLevel, text string, target model.ID, undo string) {
	// a removal says so at once, with its undo, and again when it is done
	if undo == "" && slices.ContainsFunc(s.notices, func(n Notice) bool { return n.Undo != "" && n.Target == target && n.Text == text }) {
		return
	}
	s.nextID++
	notice := Notice{ID: s.nextID, Level: level, Text: text, Target: target, Undo: undo}
	next := append(append([]Notice(nil), s.notices...), notice)
	if len(next) > 3 {
		next = append([]Notice(nil), next[len(next)-3:]...)
	}
	s.notices = next
}

// StartDisplay is how a plain Start opens a machine: the display chosen in
// Settings, falling back to a window when SPICE was chosen but no SPICE
// viewer is installed, so Start never opens a machine nobody can see.
func StartDisplay(snap *Snapshot) vm.Display {
	switch display := vm.Display(snap.Settings.Defaults.Display); display {
	case vm.DisplayHeadless:
		return display
	case vm.DisplaySpice:
		if snap.Host.Engine.Spice {
			return display
		}
	}
	return vm.DisplayWindow
}

func (s *Store) Primary(id model.ID) {
	snap := s.Snapshot()
	resource, ok := snap.Resource(id)
	if !ok {
		return
	}
	switch resource.Kind {
	case model.KindMachine:
		machine := snap.Machines[id.Key()]
		if resource.Primary == model.VerbStart {
			s.Start(id.Key(), StartDisplay(snap), false)
		} else if resource.Primary == model.VerbOpen && machine != nil && machine.Display == "none" && machine.Spice == "" && machine.SSH != "" {
			// there is no screen to open at all
			s.OpenSSH(id.Key())
		} else if resource.Primary == model.VerbOpen {
			s.OpenViewer(id.Key())
		}
	case model.KindPassthrough:
		if resource.Primary == model.VerbStart || resource.Primary == model.VerbOpen {
			s.StartPassthrough(id.Key())
		}
	case model.KindServer:
		if resource.Primary == model.VerbSetPass {
			s.mu.Lock()
			s.pushNoticeLocked(model.EventWarn, i18n.Tf("Enter the password for %s", id.Key()), id, "")
			s.publishLocked()
			s.mu.Unlock()
			s.o.Invalidate()
		} else {
			s.Connect(id.Key())
		}
	case model.KindConsole:
		s.OpenConsole(id.Key())
	case model.KindContainer:
		switch resource.Primary {
		case model.VerbConnect:
			s.OpenContainerShell(id.Key())
		case model.VerbStart:
			s.StartContainer(id.Key())
		}
	}
}

func pinnedOwner(id model.ID) string {
	if id.Kind() == model.KindServer {
		return "remote"
	}
	return "settings"
}

func (s *Store) SetPinned(id model.ID, pinned bool) {
	if pinnedOwner(id) == "remote" {
		s.runAction(id, pinnedMessage(id.Key(), pinned), i18n.Tf("Couldn't change pin for %s", id.Key()), func(context.Context) error {
			return s.o.Remote.SetPinned(id.Key(), pinned)
		}, func(ok bool) {
			if ok {
				go s.refreshServers()
			}
		})
		return
	}
	s.UpdateSettings(func(settings *config.Settings) {
		value := string(id)
		filtered := settings.Pinned[:0]
		for _, current := range settings.Pinned {
			if current != value {
				filtered = append(filtered, current)
			}
		}
		settings.Pinned = filtered
		if pinned {
			settings.Pinned = append(settings.Pinned, value)
		}
	})
}

func pinnedMessage(name string, pinned bool) string {
	if pinned {
		return i18n.Tf("Pinned %s", name)
	}
	return i18n.Tf("Unpinned %s", name)
}

func (s *Store) UpdateSettings(change func(*config.Settings)) {
	if change == nil {
		return
	}
	go func() {
		lock := s.resourceLock("settings:")
		lock.Lock()
		defer lock.Unlock()
		s.mu.Lock()
		settings := cloneSettings(s.settings)
		s.mu.Unlock()
		change(&settings)
		if err := config.Save(settings); err != nil {
			s.finishAction(model.EventError, i18n.T("Couldn't save settings"), "", err)
			return
		}
		s.mu.Lock()
		s.settings = settings
		s.publishLocked()
		s.mu.Unlock()
		s.o.Invalidate()
		s.signalPollers()
	}()
}

// setMachinePending shows state on a machine's row until the next one is
// set; empty goes back to what the machine reports.
func (s *Store) setMachinePending(name string, state model.State) {
	s.mu.Lock()
	if state == "" {
		delete(s.machinePending, name)
	} else {
		s.machinePending[name] = state
	}
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
}

func (s *Store) Start(name string, display vm.Display, disposable bool) {
	id := model.NewID(model.KindMachine, name)
	s.setMachinePending(name, model.StateStarting)
	did := i18n.Tf("Started %s", name)
	if disposable {
		did += i18n.T(", keeping nothing it writes")
	}
	s.runAction(id, did, i18n.Tf("Couldn't start %s", name), func(ctx context.Context) error {
		return s.o.VM.Launch(ctx, name, display, disposable)
	}, func(ok bool) {
		if !ok {
			s.setMachinePending(name, "")
		}
		go s.refreshMachines()
	})
}

// shutDownWait is how long a guest gets to shut down before Ryoport says it
// has not. Installing updates can take longer; nothing is killed.
const shutDownWait = 90 * time.Second

// Stop shuts a machine down, or cuts its power. Cutting the power does not
// wait its turn: it is what people reach for while a shutdown hangs.
func (s *Store) Stop(name string, force bool) {
	id := model.NewID(model.KindMachine, name)
	s.setMachinePending(name, model.StateStopping)
	after := func() {
		s.refreshMachines()
		s.setMachinePending(name, "")
	}
	if force {
		go func() {
			err := s.o.VM.Stop(s.currentContext(), name, true)
			after()
			if err != nil {
				s.finishAction(model.EventError, i18n.Tf("Couldn't force off %s", name), id, err)
				return
			}
			s.finishAction(model.EventOK, i18n.Tf("Forced off %s", name), id, nil)
		}()
		return
	}
	s.runAction(id, i18n.Tf("Shut down %s", name), i18n.Tf("Couldn't shut down %s", name), func(ctx context.Context) error {
		return s.o.VM.ShutDown(ctx, name, shutDownWait)
	}, func(bool) { after() })
}

// Restart shuts a machine down and starts it again, which is also what picks
// up changed hardware.
func (s *Store) Restart(name string) {
	s.whileOff(name, false, i18n.Tf("Restarted %s", name), i18n.Tf("Couldn't restart %s", name), func(context.Context) error { return nil })
}

// whileOff runs change with the machine off and starts it again when it ran.
func (s *Store) whileOff(name string, force bool, success, failure string, change func(context.Context) error) {
	machine := s.Snapshot().Machines[name]
	if machine != nil && machine.Running {
		s.setMachinePending(name, model.StateStopping)
	}
	s.runAction(model.NewID(model.KindMachine, name), success, failure, func(ctx context.Context) error {
		return s.o.VM.WhileOff(ctx, name, force, shutDownWait, func() error {
			if machine != nil && machine.Running {
				defer s.setMachinePending(name, model.StateStarting)
			}
			return change(ctx)
		})
	}, func(bool) {
		s.refreshMachines()
		s.setMachinePending(name, "")
	})
}

func (s *Store) OpenViewer(name string) {
	id := model.NewID(model.KindMachine, name)
	s.runAction(id, i18n.Tf("Opened %s", name), i18n.Tf("Couldn't open %s", name), func(context.Context) error { return s.o.VM.OpenViewer(name) }, nil)
}

func (s *Store) OpenSSH(name string) {
	id := model.NewID(model.KindMachine, name)
	s.runAction(id, i18n.Tf("Opened SSH to %s", name), i18n.Tf("Couldn't open SSH to %s", name), func(context.Context) error {
		argv, err := s.o.VM.SSHCommand(name)
		if err != nil {
			return err
		}
		return launch.Terminal(argv, "dev.ryoku.ryoport_ssh", name)
	}, nil)
}

func (s *Store) OpenSerial(name string) {
	id := model.NewID(model.KindMachine, name)
	s.runAction(id, i18n.Tf("Opened the serial console of %s", name), i18n.Tf("Couldn't open the serial console of %s", name), func(context.Context) error {
		argv, err := s.o.VM.SerialCommand(name)
		if err != nil {
			return err
		}
		return launch.Terminal(argv, "dev.ryoku.ryoport_console", name)
	}, nil)
}

func (s *Store) Power(name string, action qmp.PowerAction) {
	id := model.NewID(model.KindMachine, name)
	s.runAction(id, i18n.Tf("Sent %s to %s", string(action), name), i18n.Tf("Couldn't send %s to %s", string(action), name), func(ctx context.Context) error { return s.o.VM.Power(ctx, name, action) }, nil)
}

func (s *Store) Balloon(name string, mb int) {
	id := model.NewID(model.KindMachine, name)
	s.runAction(id, i18n.Tf("Changed memory for %s", name), i18n.Tf("Couldn't change memory for %s", name), func(ctx context.Context) error { return s.o.VM.Balloon(ctx, name, mb) }, nil)
}

func (s *Store) PinCPU(name string, on bool) {
	id := model.NewID(model.KindMachine, name)
	s.runAction(id, i18n.Tf("Changed CPU pinning for %s", name), i18n.Tf("Couldn't change CPU pinning for %s", name), func(ctx context.Context) error { return s.o.VM.Pin(ctx, name, on) }, nil)
}

func (s *Store) SetConfig(name, key, value string) {
	id := model.NewID(model.KindMachine, name)
	s.runAction(id, i18n.Tf("Saved %s", name), i18n.Tf("Couldn't save %s", name), func(context.Context) error { return s.o.VM.SetConfig(name, key, value) }, func(bool) { go s.refreshMachines() })
}

// CreateSnapshot takes a snapshot. A running machine is shut down for it and
// started again.
func (s *Store) CreateSnapshot(name, tag string) {
	s.whileOff(name, false, i18n.Tf("Took snapshot %s of %s", tag, name), i18n.Tf("Couldn't take a snapshot of %s", name), func(ctx context.Context) error {
		return s.o.VM.CreateSnapshot(ctx, name, tag)
	})
}

// RestoreSnapshot goes back to a snapshot. A running machine is cut off, since
// what it holds is thrown away, and started again.
func (s *Store) RestoreSnapshot(name, tag string) {
	s.whileOff(name, true, i18n.Tf("Rolled %s back to %s", name, tag), i18n.Tf("Couldn't roll %s back", name), func(ctx context.Context) error {
		return s.o.VM.RestoreSnapshot(ctx, name, tag)
	})
}

// Clone copies a machine under a new name as a job.
func (s *Store) Clone(name, as string) string {
	target := model.NewID(model.KindMachine, as)
	return s.startJob(i18n.Tf("Create %s", as), target, i18n.T("Created %s"), func(ctx context.Context, emit func(build.Event)) (string, error) {
		lock := s.resourceLock(model.NewID(model.KindMachine, name))
		lock.Lock()
		defer lock.Unlock()
		emit(build.Event{Phase: build.PhaseLog, Line: i18n.Tf("Copying %s", name)})
		return as, s.o.VM.WhileOff(ctx, name, false, shutDownWait, func() error {
			return s.o.VM.Clone(ctx, name, as)
		})
	})
}

func (s *Store) DeleteSnapshot(name, tag string) {
	s.machineAction(name, i18n.Tf("Deleted snapshot %s from %s", tag, name), i18n.Tf("Couldn't delete snapshot from %s", name), func(ctx context.Context) error { return s.o.VM.DeleteSnapshot(ctx, name, tag) })
}

func (s *Store) Rename(old, new string) {
	s.machineAction(old, i18n.Tf("Renamed %s to %s", old, new), i18n.Tf("Couldn't rename %s", old), func(context.Context) error { return s.o.VM.Rename(old, new) })
}

func (s *Store) Resize(name, size string) {
	s.machineAction(name, i18n.Tf("Resized %s", name), i18n.Tf("Couldn't resize %s", name), func(ctx context.Context) error { return s.o.VM.Resize(ctx, name, size) })
}

func (s *Store) Seal(name string) {
	s.machineAction(name, i18n.Tf("Sealed %s", name), i18n.Tf("Couldn't seal %s", name), func(ctx context.Context) error { return s.o.VM.Seal(ctx, name) })
}

func (s *Store) RestoreSeal(name string) {
	s.machineAction(name, i18n.Tf("Restored %s", name), i18n.Tf("Couldn't restore %s", name), func(ctx context.Context) error { return s.o.VM.RestoreSeal(ctx, name) })
}

func (s *Store) MakeTemplate(name, template string) {
	s.machineAction(name, i18n.Tf("Created template %s", template), i18n.Tf("Couldn't create template %s", template), func(ctx context.Context) error {
		if err := s.o.Build.MakeTemplate(ctx, name, template); err != nil {
			return err
		}
		s.refreshTemplates()
		return nil
	})
}

func (s *Store) Delete(name string, diskOnly bool) {
	s.machineAction(name, i18n.Tf("Deleted %s", name), i18n.Tf("Couldn't delete %s", name), func(ctx context.Context) error { return s.o.VM.Delete(ctx, name, diskOnly) })
}

func (s *Store) OpenFolder(name string) {
	id := model.NewID(model.KindMachine, name)
	s.runAction(id, i18n.Tf("Opened folder for %s", name), i18n.Tf("Couldn't open folder for %s", name), func(context.Context) error { return launch.OpenPath(s.o.VM.Folder(name)) }, nil)
}

func (s *Store) SetUSB(name, idValue string, on bool) {
	s.machineAuxAction(name, i18n.Tf("Changed USB devices for %s", name), i18n.Tf("Couldn't change USB devices for %s", name), func(ctx context.Context) error { return s.o.VM.SetUSB(ctx, name, idValue, on) })
}

func (s *Store) AddForward(name, spec string) {
	s.machineAuxAction(name, i18n.Tf("Added port forward to %s", name), i18n.Tf("Couldn't add port forward to %s", name), func(ctx context.Context) error { return s.o.VM.AddPortForward(ctx, name, spec) })
}

func (s *Store) RemoveForward(name, spec string) {
	s.machineAuxAction(name, i18n.Tf("Removed port forward from %s", name), i18n.Tf("Couldn't remove port forward from %s", name), func(ctx context.Context) error { return s.o.VM.RemovePortForward(ctx, name, spec) })
}

func (s *Store) machineAuxAction(name, success, failure string, fn func(context.Context) error) {
	id := model.NewID(model.KindMachine, name)
	s.runAction(id, success, failure, fn, func(bool) { go s.refreshMachineAux(name) })
}

func (s *Store) machineAction(name, success, failure string, fn func(context.Context) error) {
	id := model.NewID(model.KindMachine, name)
	s.runAction(id, success, failure, fn, func(bool) { go s.refreshMachines() })
}

func (s *Store) VirtIO(name string) string {
	target := model.ID("")
	if name != "" {
		target = model.NewID(model.KindMachine, name)
	}
	return s.startJob(i18n.T("Download VirtIO driver CD"), target, i18n.T("Downloaded %s"), func(ctx context.Context, emit func(build.Event)) (string, error) {
		_, err := s.o.Build.VirtIO(ctx, name, emit)
		return i18n.T("VirtIO driver CD"), err
	})
}

// Create downloads and makes a catalogue machine. Sizes left at zero come
// from Settings.
func (s *Store) Create(options build.CreateOptions) string {
	defaults := s.Snapshot().Settings.Defaults
	options.Cores = cmp.Or(options.Cores, defaults.Cores)
	options.RAMGB = cmp.Or(options.RAMGB, defaults.RAMGB)
	options.DiskGB = cmp.Or(options.DiskGB, defaults.DiskGB)
	return s.startJob(i18n.Tf("Create %s", cmp.Or(options.Name, options.OS)), "", i18n.T("Created %s"), func(ctx context.Context, emit func(build.Event)) (string, error) {
		return s.o.Build.Create(ctx, options, emit)
	})
}

func (s *Store) Import(name, iso, guest, osName string, size build.Size) {
	id := model.NewID(model.KindMachine, name)
	s.runAction(id, i18n.Tf("Created %s", name), i18n.Tf("Couldn't create %s", name), func(context.Context) error { return s.o.Build.Import(name, iso, guest, osName, size) }, func(bool) { go s.refreshMachines() })
}

func (s *Store) Instant(options build.InstantOptions) string {
	defaults := s.Snapshot().Settings.Defaults
	options.Cores = cmp.Or(options.Cores, defaults.Cores)
	options.RAMGB = cmp.Or(options.RAMGB, defaults.RAMGB)
	options.DiskGB = cmp.Or(options.DiskGB, defaults.DiskGB)
	name := options.Name
	if name == "" {
		name = options.OS + "-instant"
	}
	target := model.NewID(model.KindMachine, name)
	return s.startJob(i18n.Tf("Create %s", name), target, i18n.T("Created %s"), func(ctx context.Context, emit func(build.Event)) (string, error) {
		return s.o.Build.Instant(ctx, options, emit)
	})
}

func (s *Store) Spawn(options build.SpawnOptions) string {
	target := model.NewID(model.KindMachine, options.Name)
	return s.startJob(i18n.Tf("Create %s", options.Name), target, i18n.T("Created %s"), func(ctx context.Context, _ func(build.Event)) (string, error) {
		return s.o.Build.Spawn(ctx, options)
	})
}

func (s *Store) InstallEngine() {
	advice := s.Snapshot().Host.Setup
	if len(advice.Argv) == 0 {
		text := advice.Hint
		if text == "" {
			text = i18n.T("Install quickemu with your system package manager.")
		}
		s.mu.Lock()
		s.pushNoticeLocked(model.EventWarn, text, "", "")
		s.publishLocked()
		s.mu.Unlock()
		s.o.Invalidate()
		return
	}
	s.runAction("", i18n.T("Opened the VM engine installer"), i18n.T("Couldn't open the VM engine installer"), func(context.Context) error {
		return launch.Terminal(advice.Argv, "dev.ryoku.ryoport_install", "Install VM engine")
	}, nil)
}

func (s *Store) StartPassthrough(name string) {
	id := model.NewID(model.KindPassthrough, name)
	s.runAction(id, i18n.Tf("Started %s", name), i18n.Tf("Couldn't start %s", name), func(ctx context.Context) error { return passthrough.Start(ctx, name) }, func(bool) { go s.refreshPassthrough() })
}

func (s *Store) StopPassthrough(name string) {
	id := model.NewID(model.KindPassthrough, name)
	s.runAction(id, i18n.Tf("Stopped %s", name), i18n.Tf("Couldn't stop %s", name), func(ctx context.Context) error { return passthrough.Stop(ctx, name) }, func(bool) { go s.refreshPassthrough() })
}

func (s *Store) RemovePassthrough(name string, deleteDisk bool) {
	id := model.NewID(model.KindPassthrough, name)
	s.runAction(id, i18n.Tf("Removed %s", name), i18n.Tf("Couldn't remove %s", name), func(ctx context.Context) error { return passthrough.Remove(ctx, name, deleteDisk) }, func(bool) { go s.refreshPassthrough() })
}

func (s *Store) CreatePassthrough(options passthrough.CreateOptions) string {
	target := model.NewID(model.KindPassthrough, options.Name)
	return s.startJob(i18n.Tf("Create %s", options.Name), target, i18n.T("Created %s"), func(ctx context.Context, _ func(build.Event)) (string, error) {
		return options.Name, passthrough.Create(ctx, options)
	})
}

func (s *Store) OpenHubGPU() {
	s.runAction("", i18n.T("Opened GPU settings"), i18n.T("Couldn't open GPU settings"), func(context.Context) error { return passthrough.OpenHub("gpu") }, nil)
}

func (s *Store) OpenHubStyle() {
	s.runAction("", i18n.T("Opened Ryoku Settings"), i18n.T("Couldn't open Ryoku Settings"), func(context.Context) error { return passthrough.OpenHub("appearance") }, nil)
}

func (s *Store) Connect(alias string) {
	id := model.NewID(model.KindServer, alias)
	s.runAction(id, i18n.Tf("Opened a terminal to %s", alias), i18n.Tf("Couldn't open a terminal to %s", alias), func(context.Context) error { return s.o.Remote.Connect(alias) }, nil)
}

func (s *Store) OpenFiles(alias string) {
	id := model.NewID(model.KindServer, alias)
	s.runAction(id, i18n.Tf("Opened files on %s", alias), i18n.Tf("Couldn't open files on %s", alias), func(ctx context.Context) error {
		return s.o.Remote.OpenFiles(ctx, alias)
	}, nil)
}

func (s *Store) RunCommand(alias, command string) {
	id := model.NewID(model.KindServer, alias)
	s.runAction(id, i18n.Tf("Opened command on %s", alias), i18n.Tf("Couldn't run command on %s", alias), func(context.Context) error { return s.o.Remote.RunInTerminal(alias, command) }, func(bool) {
		// it may have mended or broken something: look soon, and once more
		for _, wait := range []time.Duration{3 * time.Second, 9 * time.Second} {
			time.AfterFunc(wait, func() { s.refreshProbe(alias) })
		}
	})
}

// hostedWords is what is said when something on a server was done, or wasn't.
func hostedWords(action, name, alias string) (did, failed string) {
	switch action {
	case "start":
		return i18n.Tf("Started %s on %s", name, alias), i18n.Tf("Couldn't start %s on %s", name, alias)
	case "stop":
		return i18n.Tf("Stopped %s on %s", name, alias), i18n.Tf("Couldn't stop %s on %s", name, alias)
	}
	return i18n.Tf("Restarted %s on %s", name, alias), i18n.Tf("Couldn't restart %s on %s", name, alias)
}

// hostedDoes is what it is while that is done.
var hostedDoes = map[string]string{"start": "starting", "stop": "stopping", "restart": "restarting"}

// setHosted shows at once what something on a server is about to be. The next
// look at the server says how it went.
func (s *Store) setHosted(alias string, what remote.Hosted, state string) {
	s.mu.Lock()
	if old := s.servers[alias]; old != nil && old.Probe != nil {
		server, probe := *old, *old.Probe
		probe.Guests = slices.Clone(probe.Guests)
		for i, guest := range probe.Guests {
			if guest.Engine == what.Engine && guest.Name == what.Name {
				probe.Guests[i].State = state
			}
		}
		server.Probe = &probe
		s.servers[alias] = &server
		s.publishLocked()
	}
	s.mu.Unlock()
	s.o.Invalidate()
}

// runsKept is how many commands sent to several servers stay readable.
const runsKept = 5

// RunOn runs one command on several servers at once and publishes what each
// answered in Snapshot.Runs, newest first.
func (s *Store) RunOn(aliases []string, command string) { s.runOn(aliases, command, true) }

func (s *Store) ReadOn(alias, command string) { s.runOn([]string{alias}, command, false) }

func (s *Store) runOn(aliases []string, command string, noted bool) {
	s.mu.Lock()
	s.nextID++
	run := Run{ID: s.nextID, Command: command, Started: s.o.Now(), Results: make([]RunResult, len(aliases))}
	for i, alias := range aliases {
		run.Results[i].Alias = alias
	}
	s.runs = append([]Run{run}, s.runs[:min(len(s.runs), runsKept-1)]...)
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
	for i, alias := range aliases {
		go func() {
			output, exit, err := s.o.Remote.Run(s.currentContext(), alias, command)
			result := RunResult{Alias: alias, Done: true, Output: output, Exit: exit, Error: firstLine(err)}
			s.mu.Lock()
			s.runs = slices.Clone(s.runs)
			for r := range s.runs {
				if s.runs[r].ID == run.ID {
					s.runs[r].Results = slices.Clone(s.runs[r].Results)
					s.runs[r].Results[i] = result
				}
			}
			level, text := model.EventOK, i18n.Tf("Ran %s on %s", command, alias)
			if err != nil || exit != 0 {
				level, text = model.EventWarn, i18n.Tf("%s failed on %s", command, alias)
			}
			if noted {
				s.recordLocked(level, text, model.NewID(model.KindServer, alias), result.Error)
			}
			s.publishLocked()
			s.mu.Unlock()
			s.o.Invalidate()
		}()
	}
}

func (s *Store) SaveServer(input remote.HostInput, previous string) {
	id := model.NewID(model.KindServer, input.Alias)
	s.runAction(id, i18n.Tf("Saved %s", input.Alias), i18n.Tf("Couldn't save %s", input.Alias), func(context.Context) error {
		if err := s.o.Remote.Save(input); err != nil {
			return err
		}
		if previous != "" && previous != input.Alias {
			return s.o.Remote.Remove(previous)
		}
		return nil
	}, func(bool) { go s.refreshServers() })
}

func (s *Store) RemoveServer(alias string) {
	id := model.NewID(model.KindServer, alias)
	s.mu.Lock()
	server := s.servers[alias]
	if server == nil {
		s.mu.Unlock()
		return
	}
	input := hostInput(server.Host)
	token := s.newUndoTokenLocked()
	done := make(chan struct{})
	s.undo[token] = undoEntry{expires: s.o.Now().Add(10 * time.Second), host: &input, done: done}
	delete(s.servers, alias)
	s.pushNoticeLocked(model.EventWarn, i18n.Tf("Removed %s", alias), id, token)
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
	s.runAction(id, i18n.Tf("Removed %s", alias), i18n.Tf("Couldn't remove %s", alias), func(context.Context) error { return s.o.Remote.Remove(alias) }, func(ok bool) {
		close(done)
		if !ok {
			go s.refreshServers()
		}
	})
}

func (s *Store) SetPassword(alias, password string) {
	id := model.NewID(model.KindServer, alias)
	s.runAction(id, i18n.Tf("Saved password for %s", alias), i18n.Tf("Couldn't save password for %s", alias), func(context.Context) error { return s.o.Remote.SetPassword(alias, password) }, func(bool) { go s.refreshProbe(alias) })
}

func (s *Store) ClearPassword(alias string) {
	id := model.NewID(model.KindServer, alias)
	s.runAction(id, i18n.Tf("Cleared password for %s", alias), i18n.Tf("Couldn't clear password for %s", alias), func(context.Context) error { return s.o.Remote.ClearPassword(alias) }, nil)
}

func (s *Store) DeployKey(alias, publicKey string) {
	id := model.NewID(model.KindServer, alias)
	s.runAction(id, i18n.Tf("Deployed key to %s", alias), i18n.Tf("Couldn't deploy key to %s", alias), func(context.Context) error {
		before := sshSavedAt()
		if err := s.o.Remote.CopyID(alias, publicKey); err != nil {
			return err
		}
		go s.awaitKey(alias, before)
		return nil
	}, nil)
}

// awaitKey reads the servers again once the terminal that copies a key has
// written it to their settings. Otherwise the next save would undo that.
// shortcut: gives up after five minutes, watch the file if copies take longer.
func (s *Store) awaitKey(alias string, before time.Time) {
	ctx, cancel := context.WithTimeout(s.currentContext(), 5*time.Minute)
	defer cancel()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for sshSavedAt().Equal(before) {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
	s.refreshServers()
	s.refreshProbe(alias)
}

func sshSavedAt() time.Time {
	info, err := os.Stat(xdg.SSHManaged())
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

func (s *Store) Keygen(name, kind string) {
	s.runAction("", i18n.Tf("Created SSH key %s", name), i18n.Tf("Couldn't create SSH key %s", name), func(context.Context) error {
		_, err := s.o.Remote.Keygen(name, kind)
		return err
	}, func(bool) { go s.refreshKeys() })
}

func (s *Store) ForgetHostKey(alias string) {
	id := model.NewID(model.KindServer, alias)
	s.runAction(id, i18n.Tf("Forgot host key for %s", alias), i18n.Tf("Couldn't forget host key for %s", alias), func(context.Context) error { return s.o.Remote.KnownRemove(alias) }, nil)
}

func (s *Store) OpenTunnel(alias, spec string) {
	id := model.NewID(model.KindServer, alias)
	s.runAction(id, i18n.Tf("Opened tunnel to %s", alias), i18n.Tf("Couldn't open tunnel to %s", alias), func(context.Context) error {
		_, err := s.o.Remote.OpenTunnel(alias, spec)
		return err
	}, func(bool) { go s.refreshProbe(alias) })
}

func (s *Store) CloseTunnel(idValue string) {
	s.runAction("", i18n.T("Closed tunnel"), i18n.T("Couldn't close tunnel"), func(context.Context) error { return s.o.Remote.CloseTunnel(idValue) }, nil)
}

func (s *Store) PVEAction(alias, node, kind string, vmid int, action string) {
	id := model.NewID(model.KindServer, alias)
	s.runAction(id, i18n.Tf("Sent %s to guest", action), i18n.Tf("Couldn't send %s to guest", action), func(ctx context.Context) error { return s.o.Remote.PVEAction(ctx, alias, node, kind, vmid, action) }, func(bool) { go s.refreshProbe(alias) })
}

func (s *Store) OpenURL(url string) {
	s.runAction("", i18n.T("Opened link"), i18n.T("Couldn't open link"), func(context.Context) error { return launch.OpenURL(url) }, nil)
}

func (s *Store) OpenConsole(idValue string) {
	id, name := model.NewID(model.KindConsole, idValue), idValue
	if r, ok := s.Snapshot().Resource(id); ok {
		name = r.Name
	}
	s.runAction(id, i18n.Tf("Opened %s", name), i18n.Tf("Couldn't open %s", name), func(context.Context) error { return s.o.Console.Open(idValue) }, nil)
}

func (s *Store) SaveConsole(profile console.Profile) {
	id := model.NewID(model.KindConsole, profile.ID)
	s.runAction(id, i18n.Tf("Saved %s", profile.Name), i18n.Tf("Couldn't save %s", profile.Name), func(context.Context) error { return s.o.Console.Save(profile) }, func(bool) { go s.refreshConsoles() })
}

func (s *Store) RemoveConsole(idValue string) {
	id := model.NewID(model.KindConsole, idValue)
	s.mu.Lock()
	profile := s.consoles[idValue]
	if profile == nil {
		s.mu.Unlock()
		return
	}
	copyProfile := profile.Profile
	token := s.newUndoTokenLocked()
	done := make(chan struct{})
	s.undo[token] = undoEntry{expires: s.o.Now().Add(10 * time.Second), console: &copyProfile, done: done}
	delete(s.consoles, idValue)
	s.pushNoticeLocked(model.EventWarn, i18n.Tf("Removed %s", profile.Name), id, token)
	s.publishLocked()
	s.mu.Unlock()
	s.o.Invalidate()
	s.runAction(id, i18n.Tf("Removed %s", profile.Name), i18n.Tf("Couldn't remove %s", profile.Name), func(context.Context) error { return s.o.Console.Remove(idValue) }, func(ok bool) {
		close(done)
		if !ok {
			go s.refreshConsoles()
		}
	})
}

func (s *Store) SetConsolePassword(idValue, password string) {
	id := model.NewID(model.KindConsole, idValue)
	s.runAction(id, i18n.T("Saved console password"), i18n.T("Couldn't save console password"), func(context.Context) error { return s.o.Console.SetPassword(idValue, password) }, nil)
}

func (s *Store) ClearConsolePassword(idValue string) {
	id := model.NewID(model.KindConsole, idValue)
	s.runAction(id, i18n.T("Cleared console password"), i18n.T("Couldn't clear console password"), func(context.Context) error { return s.o.Console.ClearPassword(idValue) }, nil)
}

func (s *Store) newUndoTokenLocked() string {
	s.nextID++
	return "undo-" + strconv.FormatUint(s.nextID, 10)
}

func (s *Store) Undo(token string) {
	s.mu.Lock()
	entry, ok := takeUndo(s.undo, token, s.o.Now())
	s.mu.Unlock()
	if !ok {
		return
	}
	if entry.host != nil {
		input := *entry.host
		go func() {
			if waitUndoRemoval(s.currentContext(), entry.done) != nil {
				return
			}
			s.runAction(model.NewID(model.KindServer, input.Alias), i18n.Tf("Restored %s", input.Alias), i18n.Tf("Couldn't restore %s", input.Alias), func(context.Context) error {
				return s.o.Remote.Save(input)
			}, func(bool) { go s.refreshServers() })
		}()
	}
	if entry.console != nil {
		profile := *entry.console
		go func() {
			if waitUndoRemoval(s.currentContext(), entry.done) != nil {
				return
			}
			s.runAction(model.NewID(model.KindConsole, profile.ID), i18n.Tf("Restored %s", profile.Name), i18n.Tf("Couldn't restore %s", profile.Name), func(context.Context) error {
				return s.o.Console.Save(profile)
			}, func(bool) { go s.refreshConsoles() })
		}()
	}
}

func waitUndoRemoval(ctx context.Context, done <-chan struct{}) error {
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func takeUndo(entries map[string]undoEntry, token string, now time.Time) (undoEntry, bool) {
	entry, ok := entries[token]
	if ok {
		delete(entries, token)
	}
	if !ok || !now.Before(entry.expires) {
		return undoEntry{}, false
	}
	return entry, true
}

func hostInput(host remote.Host) remote.HostInput {
	return remote.HostInput{
		Alias: host.Alias, HostName: host.HostName, User: host.User, Port: host.Port,
		IdentityFile: host.IdentityFile, ProxyJump: host.ProxyJump, Group: host.Group,
		Tags: append([]string(nil), host.Tags...), Notes: host.Notes, Pinned: host.Pinned,
		Watch: append([]string(nil), host.Watch...), Apps: append([]remote.App(nil), host.Apps...),
		Pve: host.Pve, Auth: host.Auth,
	}
}

package build

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/config"
	"github.com/ryoku-dev/ryoport/internal/fetch"
	"github.com/ryoku-dev/ryoport/internal/qconf"
	"github.com/ryoku-dev/ryoport/internal/vm"
	"github.com/ryoku-dev/ryoport/internal/xdg"
)

// InstantOptions controls a preinstalled cloud machine build.
type InstantOptions struct {
	OS         string
	Name       string
	Disposable bool
	Sealed     bool
	Tools      []string
	Pkgs       []string
	Cores      int
	RAMGB      int
	DiskGB     int
}

// Instant creates a cloud-image overlay, provisions it, and launches it headlessly.
func (b *Builder) Instant(ctx context.Context, options InstantOptions, emit func(Event)) (string, error) {
	var image CloudImage
	found := false
	for _, candidate := range Cloud() {
		if candidate.OS == options.OS {
			image, found = candidate, true
			break
		}
	}
	if !found {
		return "", failEvent(emit, fmt.Errorf("no cloud image named %q", options.OS))
	}
	name := options.Name
	if name == "" {
		name = options.OS + "-instant"
	}
	if !vm.ValidName(name) {
		return "", failEvent(emit, fmt.Errorf("invalid machine name %q", name))
	}
	if err := xdg.EnsureDir(b.VM.Root); err != nil {
		return "", failEvent(emit, err)
	}
	if _, err := os.Lstat(b.VM.ConfPath(name)); err == nil {
		return "", failEvent(emit, fmt.Errorf("%s already exists", name))
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", failEvent(emit, err)
	}
	dir := b.VM.Dir(name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		if errors.Is(err, os.ErrExist) {
			err = fmt.Errorf("the machine folder for %s already exists; choose a different name", name)
		}
		return "", failEvent(emit, err)
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(dir)
		}
	}()
	base, err := b.cloudBase(ctx, image, name, emit)
	if err != nil {
		return "", failEvent(emit, err)
	}
	defaults := config.Defaults().Defaults
	if options.Cores <= 0 {
		options.Cores = defaults.Cores
	}
	if options.RAMGB <= 0 {
		options.RAMGB = defaults.RAMGB
	}
	if options.DiskGB <= 0 {
		options.DiskGB = defaults.DiskGB
	}
	diskSize := strconv.Itoa(options.DiskGB) + "G"
	emitEvent(emit, Event{Phase: PhaseConfig})
	disk := filepath.Join(dir, "disk.qcow2")
	if output, err := exec.CommandContext(ctx, "qemu-img", "create", "-f", "qcow2", "-F", "qcow2", "-b", base, disk, diskSize).CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return "", failEvent(emit, ctx.Err())
		}
		return "", failEvent(emit, fmt.Errorf("could not create the disk overlay: %w %s", err, strings.TrimSpace(string(output))))
	}
	if err := b.writeSeed(ctx, dir, name, image.Sudo, options.OS, options.Tools, options.Pkgs, true); err != nil {
		return "", failEvent(emit, fmt.Errorf("could not build the cloud-init seed: %w", err))
	}
	conf := qconf.Parse(nil)
	settings := [][2]string{
		{"guest_os", "linux"},
		{"disk_img", name + "/disk.qcow2"},
		{"preallocation", "metadata"},
		{"fixed_iso", name + "/seed.iso"},
		{"cpu_cores", strconv.Itoa(options.Cores)},
		{"ram", strconv.Itoa(options.RAMGB) + "G"},
		{"disk_size", diskSize},
		{"ryovm_os", options.OS},
		{"ryovm_ssh_user", "ryoku"},
		{"ryovm_burn", "1"},
		{"public_dir", "none"},
	}
	if len(options.Tools) > 0 {
		settings = append(settings, [2]string{"ryovm_tools", strings.Join(options.Tools, ",")})
	}
	if options.Sealed {
		settings = append(settings, [2]string{"ryovm_sealed", "1"})
	}
	for _, setting := range settings {
		if err := conf.Set(setting[0], setting[1]); err != nil {
			return "", failEvent(emit, err)
		}
	}
	if options.Sealed {
		if output, err := exec.CommandContext(ctx, "qemu-img", "snapshot", "-c", "sealed", disk).CombinedOutput(); err != nil {
			return "", failEvent(emit, fmt.Errorf("could not seal the cloud disk: %s", strings.TrimSpace(string(output))))
		}
	}
	if err := conf.Write(b.VM.ConfPath(name)); err != nil {
		return "", failEvent(emit, err)
	}
	complete = true
	if err := b.VM.Launch(ctx, name, vm.DisplayHeadless, options.Disposable); err != nil {
		return name, failEvent(emit, fmt.Errorf("created %s but could not start it: %w", name, err))
	}
	emitEvent(emit, Event{Phase: PhaseDone, Name: name})
	return name, nil
}

func (b *Builder) cloudBase(ctx context.Context, image CloudImage, name string, emit func(Event)) (string, error) {
	images := filepath.Join(b.VM.Root, ".images")
	base := filepath.Join(images, image.OS+"-cloud.qcow2")
	if info, err := os.Lstat(base); err == nil {
		if info.Mode().IsRegular() && info.Size() > 0 {
			return base, nil
		}
		return "", fmt.Errorf("the cached image %s is invalid; move it aside and try again", base)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	emitEvent(emit, Event{Phase: PhaseResolve, Name: name})
	imageURL, err := b.ResolveCloud(ctx, image)
	if err != nil {
		return "", fmt.Errorf("could not resolve the image URL: %w", err)
	}
	if err := xdg.EnsureDir(images); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(images, ".download-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	part := filepath.Join(stage, "base.qcow2")
	emitEvent(emit, Event{Phase: PhaseDownload, Name: name})
	if err := fetch.DownloadClient(ctx, b.client(), imageURL, part, func(progress fetch.Progress) {
		emitEvent(emit, Event{Phase: PhaseDownload, Name: name, Progress: &progress})
	}); err != nil {
		return "", fmt.Errorf("image download failed: %w", err)
	}
	if info, err := os.Stat(part); err != nil || info.Size() == 0 {
		return "", errors.New("the image download was empty; try again")
	}
	// An existing overlay holds this path as its backing file. Publish once.
	if err := os.Link(part, base); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	return base, nil
}

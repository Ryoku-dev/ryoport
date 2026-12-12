package build

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ryoku-dev/ryoport/internal/qconf"
	"github.com/ryoku-dev/ryoport/internal/vm"
	"github.com/ryoku-dev/ryoport/internal/xdg"
)

type CreateOptions struct {
	OS, Release, Edition string
	Cores, RAMGB, DiskGB int
}

// Create downloads and configures one quickget catalogue machine.
func (b *Builder) Create(ctx context.Context, options CreateOptions, emit func(Event)) (string, error) {
	osName, release, edition := options.OS, options.Release, options.Edition
	if osName == "" || release == "" {
		return "", failEvent(emit, errors.New("create needs <os> <release> [edition]"))
	}
	name := osName + "-" + release
	if edition != "" {
		name += "-" + edition
	}
	if !vm.ValidName(name) {
		return "", failEvent(emit, fmt.Errorf("invalid machine name %q", name))
	}
	if err := xdg.EnsureDir(b.VM.Root); err != nil {
		return "", failEvent(emit, err)
	}
	lock, err := lockQuickget(ctx, b.VM.Root)
	if err != nil {
		return "", failEvent(emit, err)
	}
	defer lock.Close()
	if _, err := os.Stat(b.VM.ConfPath(name)); err == nil {
		return "", failEvent(emit, fmt.Errorf("%s already exists", name))
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", failEvent(emit, err)
	}
	_, dirErr := os.Lstat(b.VM.Dir(name))
	newDir := errors.Is(dirErr, os.ErrNotExist)

	made, err := b.createWithQuickget(ctx, name, osName, release, edition, emit)
	if err != nil {
		b.cleanPartial(name, newDir)
		return "", failEvent(emit, err)
	}
	if options.Cores > 0 && options.RAMGB > 0 && options.DiskGB > 0 {
		if err := b.configureNewMachine(made, options); err != nil {
			return made, failEvent(emit, fmt.Errorf("created %s but could not apply its size: %w", made, err))
		}
	}
	emitEvent(emit, Event{Phase: PhaseDone, Name: made})
	return made, nil
}

func lockQuickget(ctx context.Context, root string) (*os.File, error) {
	lock, err := os.OpenFile(filepath.Join(root, ".quickget.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for ctx.Err() == nil {
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return lock, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			_ = lock.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	_ = lock.Close()
	return nil, ctx.Err()
}

func (b *Builder) configureNewMachine(name string, options CreateOptions) error {
	path := b.VM.ConfPath(name)
	conf, err := qconf.Read(path)
	if err != nil {
		return err
	}
	sizing := [][2]string{
		{"cpu_cores", strconv.Itoa(options.Cores)},
		{"ram", strconv.Itoa(options.RAMGB) + "G"},
		{"disk_size", strconv.Itoa(options.DiskGB) + "G"},
	}
	for _, setting := range sizing {
		if err := conf.Set(setting[0], setting[1]); err != nil {
			return err
		}
	}
	return conf.Write(path)
}

func (b *Builder) createWithQuickget(ctx context.Context, requested, osName, release, edition string, emit func(Event)) (string, error) {
	emitEvent(emit, Event{Phase: PhaseDownload, Name: requested})
	before, err := confNames(b.VM.Root)
	if err != nil {
		return "", err
	}
	args := []string{osName, release}
	if edition != "" {
		args = append(args, edition)
	}
	cmd := exec.CommandContext(ctx, "quickget", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Dir = b.VM.Root
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM); err == nil {
			return nil
		}
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = 3 * time.Second
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return "", err
	}
	var lastLine string
	scanner := bufio.NewScanner(pipe)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	for scanner.Scan() {
		lastLine = strings.TrimSuffix(scanner.Text(), "\r")
		if lastLine != "" {
			emitEvent(emit, Event{Phase: PhaseLog, Line: lastLine})
		}
	}
	waitErr := cmd.Wait()
	if scanErr := scanner.Err(); scanErr != nil && waitErr == nil {
		waitErr = scanErr
	}
	made, findErr := b.newConfigs(before, osName+"-"+release)
	if ctx.Err() != nil {
		for _, name := range made {
			_ = os.Remove(b.VM.ConfPath(name))
		}
		return "", ctx.Err()
	}
	if findErr != nil {
		return "", findErr
	}
	if len(made) == 0 {
		if lastLine != "" {
			return "", fmt.Errorf("download failed: %s", lastLine)
		}
		if waitErr != nil {
			return "", fmt.Errorf("download failed: %w", waitErr)
		}
		return "", errors.New("download failed")
	}
	sort.Strings(made)
	result := made[len(made)-1]
	for _, candidate := range made {
		if err := stampOS(b.VM.ConfPath(candidate), osName); err != nil {
			return "", err
		}
	}
	broken, guest, err := b.deadConfig(result)
	if err != nil {
		return "", err
	}
	if broken {
		_ = os.Remove(b.VM.ConfPath(result))
		if guest == "windows" || guest == "windows-server" {
			return "", errors.New("Windows downloads are blocked by Microsoft on this network.\nDownload the ISO in a browser, then use Load ISO")
		}
		return "", errors.New("the install media did not download; try again or load an ISO from disk")
	}
	if waitErr != nil {
		return "", fmt.Errorf("download failed: %s", lastLine)
	}
	if guest == "windows" || guest == "windows-server" {
		if err := setFixedISO(b.VM.ConfPath(result)); err != nil {
			return "", err
		}
		_ = os.Remove(filepath.Join(b.VM.Dir(result), "virtio-win.iso"))
	}
	return result, nil
}

func confNames(root string) (map[string]bool, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool)
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".conf" {
			out[strings.TrimSuffix(entry.Name(), ".conf")] = true
		}
	}
	return out, nil
}

func (b *Builder) newConfigs(before map[string]bool, prefix string) ([]string, error) {
	after, err := confNames(b.VM.Root)
	if err != nil {
		return nil, err
	}
	var out []string
	for name := range after {
		if !before[name] && (name == prefix || strings.HasPrefix(name, prefix+"-")) {
			out = append(out, name)
		}
	}
	return out, nil
}

func stampOS(path, osName string) error {
	conf, err := qconf.Read(path)
	if err != nil {
		return err
	}
	if err := conf.Set("ryovm_os", osName); err != nil {
		return err
	}
	return conf.Write(path)
}

func setFixedISO(path string) error {
	conf, err := qconf.Read(path)
	if err != nil {
		return err
	}
	if err := conf.Set("fixed_iso", filepath.Join(xdg.ImagesDir(), "virtio-win.iso")); err != nil {
		return err
	}
	return conf.Write(path)
}

func (b *Builder) deadConfig(name string) (bool, string, error) {
	conf, err := qconf.Read(b.VM.ConfPath(name))
	if err != nil {
		return false, "", err
	}
	guest := conf.Get("guest_os")
	iso := conf.Get("iso")
	if iso == "" {
		return false, guest, nil
	}
	if !filepath.IsAbs(iso) {
		iso = filepath.Join(b.VM.Root, iso)
	}
	_, err = os.Stat(iso)
	if err == nil {
		return false, guest, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return true, guest, nil
	}
	return false, guest, err
}

func (b *Builder) cleanPartial(name string, created bool) {
	if !created || !vm.ValidName(name) {
		return
	}
	dir := b.VM.Dir(name)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".qcow2") {
			return
		}
	}
	_ = os.RemoveAll(dir)
}

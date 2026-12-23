package build

import (
	"bufio"
	"bytes"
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

// Size is what a new machine gets; a zero field leaves quickemu's own choice.
type Size struct {
	Cores, RAMGB, DiskGB int
}

type CreateOptions struct {
	OS, Release, Edition string
	// Name replaces the name quickget makes from the other three.
	Name string
	Size
}

// CatalogueName is the name quickget gives a download. It writes a language
// such as "English (United States)" without the spaces and brackets.
func CatalogueName(osName, release, edition string) string {
	name := osName + "-" + release
	if edition != "" {
		name += "-" + strings.NewReplacer(" ", "-", "(", "", ")", "").Replace(edition)
	}
	return name
}

// Create downloads and configures one quickget catalogue machine.
func (b *Builder) Create(ctx context.Context, options CreateOptions, emit func(Event)) (string, error) {
	osName, release, edition := options.OS, options.Release, options.Edition
	if osName == "" || release == "" {
		return "", failEvent(emit, errors.New("create needs <os> <release> [edition]"))
	}
	name := CatalogueName(osName, release, edition)
	for _, name := range []string{name, options.Name} {
		if name != "" && !vm.ValidName(name) {
			return "", failEvent(emit, fmt.Errorf("invalid machine name %q", name))
		}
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
	if options.Name != "" && options.Name != name {
		if _, err := os.Stat(b.VM.ConfPath(options.Name)); err == nil {
			return "", failEvent(emit, fmt.Errorf("%s already exists", options.Name))
		}
	}
	_, dirErr := os.Lstat(b.VM.Dir(name))
	newDir := errors.Is(dirErr, os.ErrNotExist)

	made, err := b.createWithQuickget(ctx, name, osName, release, edition, emit)
	if err != nil {
		b.cleanPartial(name, newDir)
		return "", failEvent(emit, err)
	}
	if err := finish(b.VM.ConfPath(made), options.Size); err != nil {
		return made, failEvent(emit, fmt.Errorf("created %s but could not apply its size: %w", made, err))
	}
	if options.Name != "" && options.Name != made {
		if err := b.VM.Rename(made, options.Name); err != nil {
			return made, failEvent(emit, fmt.Errorf("created %s but could not rename it: %w", made, err))
		}
		made = options.Name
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

// finish gives what quickget wrote the size that was asked for, and shares no
// folder: left out, quickemu hands the machine the reader's Public folder.
func finish(path string, size Size) error {
	conf, err := qconf.Read(path)
	if err != nil {
		return err
	}
	if conf.Get("public_dir") == "" {
		if err := conf.Set("public_dir", "none"); err != nil {
			return err
		}
	}
	if err := setSize(conf, size); err != nil {
		return err
	}
	return conf.Write(path)
}

func setSize(conf *qconf.Conf, size Size) error {
	for _, setting := range []struct {
		key, unit string
		amount    int
	}{{"cpu_cores", "", size.Cores}, {"ram", "G", size.RAMGB}, {"disk_size", "G", size.DiskGB}} {
		if setting.amount <= 0 {
			continue
		}
		if err := conf.Set(setting.key, strconv.Itoa(setting.amount)+setting.unit); err != nil {
			return err
		}
	}
	return nil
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
	scanner.Split(splitProgress)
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

// splitProgress ends a line at a carriage return too: a download redraws its
// bar with those, and would otherwise say nothing until it is done.
func splitProgress(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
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

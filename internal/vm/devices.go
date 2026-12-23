package vm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/qmp"
	"golang.org/x/sys/unix"
)

var (
	usbIDPattern   = regexp.MustCompile(`^[0-9a-f]{4}:[0-9a-f]{4}$`)
	lsusbPattern   = regexp.MustCompile(`Bus (\d+) Device (\d+): ID ([0-9a-f]{4}:[0-9a-f]{4}) ?(.*)$`)
	forwardPattern = regexp.MustCompile(`^[0-9]+:[0-9]+$`)
)

// USBDevice is one host USB device and whether the machine is to have it.
type USBDevice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Assigned bool   `json:"assigned"`
	// Barred is set when this account may not open the device, so a machine
	// that is given it sees nothing.
	Barred bool `json:"-"`
}

// USB lists assignable host USB devices.
func (m *Manager) USB(ctx context.Context, name string) ([]USBDevice, error) {
	conf, _, err := m.readConf(name)
	if err != nil {
		return nil, err
	}
	assigned := make(map[string]struct{})
	for _, id := range conf.List("usb_devices") {
		assigned[id] = struct{}{}
	}
	output, err := exec.CommandContext(ctx, "lsusb").Output()
	if err != nil {
		return []USBDevice{}, nil
	}
	devices := make([]USBDevice, 0)
	for line := range strings.SplitSeq(string(output), "\n") {
		match := lsusbPattern.FindStringSubmatch(line)
		if match == nil || strings.Contains(match[4], "root hub") {
			continue
		}
		label := strings.TrimSpace(match[4])
		if label == "" {
			label = "USB device"
		}
		_, on := assigned[match[3]]
		barred := errors.Is(unix.Access("/dev/bus/usb/"+match[1]+"/"+match[2], unix.R_OK|unix.W_OK), unix.EACCES)
		devices = append(devices, USBDevice{ID: match[3], Name: label, Assigned: on, Barred: barred})
	}
	return devices, nil
}

// SetUSB changes one USB assignment. A running machine gets or loses the device
// at once where it can, and otherwise when it next starts.
func (m *Manager) SetUSB(ctx context.Context, name, id string, on bool) error {
	if !usbIDPattern.MatchString(id) {
		return fmt.Errorf("bad device id: %s", id)
	}
	conf, confPath, err := m.readConf(name)
	if err != nil {
		return err
	}
	current := conf.List("usb_devices")
	updated := make([]string, 0, len(current)+1)
	for _, currentID := range current {
		if currentID != id {
			updated = append(updated, currentID)
		}
	}
	if on {
		updated = append(updated, id)
	}
	if err := conf.SetList("usb_devices", updated); err != nil {
		return err
	}
	monitor, _, pid := m.Sockets(name)
	if running(pid) && qmp.USB(ctx, monitor, id, on) == nil {
		defer keepModTime(confPath)()
	}
	return conf.Write(confPath)
}

// PortForward is one host-to-guest TCP port mapping.
type PortForward struct {
	Host  string `json:"host"`
	Guest string `json:"guest"`
}

// PortForwards returns the configured next-boot mappings.
func (m *Manager) PortForwards(name string) ([]PortForward, error) {
	conf, _, err := m.readConf(name)
	if err != nil {
		return nil, err
	}
	values := conf.List("port_forwards")
	forwards := make([]PortForward, 0, len(values))
	for _, value := range values {
		host, guest, ok := strings.Cut(value, ":")
		if !ok {
			guest = value
		}
		if index := strings.LastIndexByte(value, ':'); index >= 0 {
			guest = value[index+1:]
		}
		forwards = append(forwards, PortForward{Host: host, Guest: guest})
	}
	return forwards, nil
}

// AddPortForward adds a mapping, replacing any mapping on the same host port.
// A running machine gets it at once and keeps it for the next start.
func (m *Manager) AddPortForward(ctx context.Context, name, spec string) error {
	host, guest, err := validateForward(spec)
	if err != nil {
		return err
	}
	conf, confPath, err := m.readConf(name)
	if err != nil {
		return err
	}
	values := conf.List("port_forwards")
	updated := make([]string, 0, len(values)+1)
	for _, value := range values {
		currentHost, _, _ := strings.Cut(value, ":")
		if currentHost != host {
			updated = append(updated, value)
		}
	}
	monitor, _, pid := m.Sockets(name)
	if running(pid) {
		if len(updated) != len(values) {
			_ = qmp.Forward(ctx, monitor, host, "")
		}
		if err := qmp.Forward(ctx, monitor, host, guest); err != nil {
			return err
		}
		defer keepModTime(confPath)()
	}
	updated = append(updated, spec)
	if err := conf.SetList("port_forwards", updated); err != nil {
		return err
	}
	return conf.Write(confPath)
}

// RemovePortForward removes an exact mapping, at once on a running machine.
func (m *Manager) RemovePortForward(ctx context.Context, name, spec string) error {
	conf, confPath, err := m.readConf(name)
	if err != nil {
		return err
	}
	monitor, _, pid := m.Sockets(name)
	if host, _, err := validateForward(spec); err == nil && running(pid) {
		if err := qmp.Forward(ctx, monitor, host, ""); err != nil {
			return err
		}
		defer keepModTime(confPath)()
	}
	values := conf.List("port_forwards")
	updated := make([]string, 0, len(values))
	for _, value := range values {
		if value != spec {
			updated = append(updated, value)
		}
	}
	if err := conf.SetList("port_forwards", updated); err != nil {
		return err
	}
	return conf.Write(confPath)
}

// keepModTime puts the config's time back after a change the running machine
// already has, so it does not read as waiting for a restart.
func keepModTime(path string) func() {
	info, err := os.Stat(path)
	return func() {
		if err == nil {
			_ = os.Chtimes(path, info.ModTime(), info.ModTime())
		}
	}
}

func validateForward(spec string) (host, guest string, err error) {
	if !forwardPattern.MatchString(spec) {
		return "", "", fmt.Errorf("bad forward '%s' (want hostport:guestport)", spec)
	}
	host, guest, _ = strings.Cut(spec, ":")
	hostPort, _ := strconv.Atoi(host)
	guestPort, _ := strconv.Atoi(guest)
	if hostPort < 1 || hostPort > 65535 || guestPort < 1 || guestPort > 65535 {
		return "", "", fmt.Errorf("port out of range in '%s'", spec)
	}
	return host, guest, nil
}

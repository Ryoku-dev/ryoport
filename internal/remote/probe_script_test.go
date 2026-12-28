package remote

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func probeTestTools(t *testing.T, names ...string) string {
	t.Helper()
	bin := t.TempDir()
	for _, name := range names {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

func runProbeScript(t *testing.T, bin, script string) map[string]string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "/bin/sh", "-s")
	command.Env = []string{"PATH=" + bin}
	command.Stdin = strings.NewReader(script)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("probe failed: %v\n%s", err, output)
	}
	return parseKV(string(output))
}

func TestMacOSProbeUsesNativeMetrics(t *testing.T) {
	bin := probeTestTools(t, "awk", "sort", "wc")
	fixtures := map[string]string{
		"uname":   `case "$1" in -s) echo Darwin;; -n) echo test-mac;; -r) echo 25.0.0;; esac`,
		"sw_vers": "echo 26.0",
		"sysctl": `case "$2" in
kern.boottime) echo '{ sec = 1000, usec = 0 }';;
hw.logicalcpu) echo 8;;
vm.loadavg) echo '{ 1.25 0.50 0.25 }';;
hw.memsize) echo 17179869184;;
esac`,
		"date":    "echo 2000",
		"vm_stat": `printf 'Mach Virtual Memory Statistics: (page size of 16384 bytes)\nPages free: 100.\nPages inactive: 200.\nPages speculative: 10.\nPages purgeable: 20.\n'`,
		"top":     `printf 'CPU usage: 10.0%% user, 5.0%% sys, 85.0%% idle\nCPU usage: 2.5%% user, 3.0%% sys, 94.5%% idle\n'`,
		"df":      `printf 'Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/disk1s1 1000000 250000 750000 25%% /\n'`,
		"who":     "echo user",
		"ps":      "echo '3.5 /usr/bin/test'",
	}
	for name, body := range fixtures {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	values := runProbeScript(t, bin, buildProbeScript([]string{"example.service"}))
	for key, want := range map[string]string{
		"ok": "1", "host": "test-mac", "distro": "macOS 26.0", "uptime_s": "1000",
		"cpus": "8", "mem_total_kb": "16777216", "mem_avail_kb": "4960", "cpu_pct": "5.5",
		"load1": "1.25", "disk_pct": "25%", "volume.101": "1000000|250000|25%||/",
	} {
		if values[key] != want {
			t.Errorf("%s = %q; want %q", key, values[key], want)
		}
	}
	if _, ok := values["service.example.service"]; ok {
		t.Fatal("macOS ran a systemd service check")
	}
}

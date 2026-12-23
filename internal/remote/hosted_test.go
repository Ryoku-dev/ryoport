package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The list comes from a script a server runs from its standard input, so the
// tools it calls must leave that alone.
func TestHostedScriptListsWhatAnswers(t *testing.T) {
	bin := t.TempDir()
	tool := func(name, body string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\ncat >/dev/null\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	tool("docker", "echo 'permission denied' >&2; exit 1\n")
	tool("podman", "printf 'web|running|nginx:1.27|Up 3 hours (healthy)\\nold job|Exited|busybox|Exited (1) 2 days ago\\n'\n")
	tool("virsh", "case \"$*\" in *--state-running*) printf 'debian 13\\n\\n';; *--state-shutoff*) echo win11;; esac\n")
	command := exec.Command("sh", "-s")
	command.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH")}
	command.Stdin = strings.NewReader(hostedScript + "\necho \"after=1\"\n")
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	values := parseKV(string(output))
	if values["after"] != "1" {
		t.Fatalf("a tool read the rest of the script: %q", output)
	}
	want := []Hosted{
		{Libvirt, "debian 13", "running", ""},
		{Libvirt, "win11", "off", ""},
		{Podman, "old job", "failed", "busybox, exited (1) 2 days ago"},
		{Podman, "web", "running", "nginx:1.27, up 3 hours (healthy)"},
	}
	if got := hostedOf(values); !reflect.DeepEqual(got, want) {
		t.Fatalf("hostedOf() = %+v\nwant %+v", got, want)
	}
}

func TestVolumesAreEachDiskOnce(t *testing.T) {
	bin := t.TempDir()
	for name, body := range map[string]string{
		"df": `cat <<'END'
Filesystem 1024-blocks Used Available Capacity Mounted on
/dev/nvme0n1p2 247961600 219933744 20981872 92% /
/dev/nvme0n1p2 247961600 219933744 20981872 92% /home
tank/media 1000 10 990 1% /mnt/tank/media
tmpfs 4500052 5368 4494684 1% /run/user/1000
/dev/loop3 65536 65536 0 100% /snap/core/1
/dev/nvme0n1p1 2092024 591660 1500364 29% /boot
/dev/sdb1 1000 500 500 50% /srv/old backups
END
`,
		"zpool": "printf '24000000000\\t18000000000\\t75\\tDEGRADED\\ttank\\n'\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command("sh", "-s")
	command.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH")}
	command.Stdin = strings.NewReader(volumeScript)
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	want := []Volume{
		{"/", 247961600, 219933744, 92, ""},
		{"/srv/old backups", 1000, 500, 50, ""},
		{"tank", 23437500, 17578125, 75, "DEGRADED"},
	}
	if got := volumesOf(parseKV(string(output))); !reflect.DeepEqual(got, want) || !got[2].Failing() || got[0].Failing() {
		t.Fatalf("volumesOf() = %+v\nwant %+v\nfrom %s", got, want, output)
	}
}

func TestHostedCommandKeepsNamesWhole(t *testing.T) {
	for _, c := range []struct{ engine, name, action, want string }{
		{Docker, "web", "restart", "docker restart 'web'"},
		{Podman, "a'; reboot #", "stop", `podman stop 'a'\''; reboot #'`},
		{Libvirt, "win 11", "stop", "virsh -c qemu:///system shutdown 'win 11'"},
		{Libvirt, "win11", "logs", ""},
		{Docker, "--all", "stop", ""},
		{Docker, "web", "rm", ""},
		{"sh", "web", "start", ""},
	} {
		if got, err := HostedCommand(c.engine, c.name, c.action); got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("HostedCommand(%q, %q, %q) = %q, %v", c.engine, c.name, c.action, got, err)
		}
	}
}

func TestHostedLoadsReadsBothEngines(t *testing.T) {
	got := hostedLoads("web|12.50%|96.5MiB / 15.6GiB\nregistry|0.40%|48.2MB / 8.1GB\nidle|0.00%|0B / 0B\nbroken line\nodd|--|-- / --\n")
	want := []HostedLoad{{"web", 12.5, 101187584}, {"registry", .4, 48200000}, {"idle", 0, 0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("hostedLoads() = %+v, want %+v", got, want)
	}
}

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
		{Podman, "old job", "exited", "busybox, exited (1) 2 days ago"},
		{Podman, "web", "running", "nginx:1.27, up 3 hours (healthy)"},
	}
	if got := hostedOf(values); !reflect.DeepEqual(got, want) {
		t.Fatalf("hostedOf() = %+v\nwant %+v", got, want)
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

package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// What a server's libvirt says of its running machines, through the script it
// is asked with: two samples a second apart, then the screens.
func TestLooksReadsLoadAndScreen(t *testing.T) {
	bin := t.TempDir()
	virsh := `#!/bin/sh
case "$*" in
*domstats*) n=$(cat ` + bin + `/n 2>/dev/null || echo 0); echo $((n + 1)) >` + bin + `/n
printf "Domain: 'deb ian'\n  cpu.time=$((n * 1000000000))\n  vcpu.current=2\n  balloon.current=2048\n  balloon.rss=4096\n\n"
printf "Domain: 'win'\n  cpu.time=5\n  vcpu.current=1\n  balloon.current=4096\n  balloon.available=4000\n  balloon.unused=1000\n";;
*screenshot*win*) exit 1;;
*screenshot*) for last; do :; done; printf 'P6 2 1 255\nabcdef' >"$last";;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "virsh"), []byte(virsh), 0o755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("sh", "-s")
	command.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH")}
	command.Stdin = strings.NewReader(looksScript([]string{"deb ian", "win"}))
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	got := looksOf(string(output))
	if deb := got["deb ian"]; deb.CPU < .3 || deb.CPU > .51 || deb.MaxMem != 2<<20 || deb.Mem != 2<<20 || deb.Screen == nil || deb.Screen.Rect.Dx() != 2 {
		t.Errorf("deb ian = %+v out of %s", deb, output)
	}
	if win := got["win"]; win.CPU != 0 || win.Mem != 3000<<10 || win.Screen != nil {
		t.Errorf("win = %+v", win)
	}
}

func TestSettingsOfAMachine(t *testing.T) {
	virsh := "Id:             3\nName:           deb\nCPU(s):         4\nMax memory:     8388608 KiB\nAutostart:      enable\n\n Target   Source\n---------\n vda      /var/lib/libvirt/images/deb.qcow2\n\n Name       MAC address          Protocol     Address\n----\n vnet3      52:54:00:1f:9a:41    ipv4         192.168.122.41/24\n"
	if got, want := SettingsOf(Libvirt, virsh), [][2]string{{"Address", "192.168.122.41"}, {"Cores", "4"}, {"Memory", "8 GB"}, {"Starts itself", "Yes"}, {"Disk", "/var/lib/libvirt/images/deb.qcow2"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("libvirt: %q", got)
	}
	if got, want := SettingsOf("proxmox", "cores: 2\nmemory: 512\nonboot: 0\nnet0: virtio=BC:24,bridge=vmbr0\n"), [][2]string{{"Cores", "2"}, {"Memory", "512 MB"}, {"Starts itself", "No"}, {"Network", "virtio=BC:24,bridge=vmbr0"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("proxmox: %q", got)
	}
}

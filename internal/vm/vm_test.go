package vm

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ryoku-dev/ryoport/internal/control"
)

func TestListAndGetFixtures(t *testing.T) {
	root := t.TempDir()
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, "qemu-img"), `#!/bin/sh
if [ "$1" = info ]; then
cat <<'JSON'
{"snapshots":[{"name":"first","date-sec":10},{"name":"sealed","date-sec":20}]}
JSON
fi
`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("USER", "fixture-user")
	writeFile(t, filepath.Join(root, "alpha.conf"), `guest_os="linux"
disk_img="alpha/disk.qcow2"
ryovm_os="debian"
cpu_cores="4"
ram="8G"
disk_size="64G"
tpm="on"
secureboot="on"
`)
	if err := os.Mkdir(filepath.Join(root, "alpha"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "alpha", "disk.qcow2"), "disk")

	manager := &Manager{Root: root}
	machines, err := manager.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(machines) != 1 {
		t.Fatalf("List() returned %d machines", len(machines))
	}
	machine := machines[0]
	if machine.Name != "alpha" || machine.Guest != "linux" || machine.OS != "debian" || machine.Display != "gtk" {
		t.Fatalf("unexpected machine: %+v", machine)
	}
	if machine.Cores != "4" || machine.RAM != "8G" || machine.Disk != "64G" || !machine.Installed || !machine.TPM || !machine.SecureBoot || !machine.UEFI {
		t.Fatalf("unexpected machine facts: %+v", machine)
	}

	detail, err := manager.Get(context.Background(), "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if detail.SSHUser != "fixture-user" || detail.Conf != filepath.Join(root, "alpha.conf") || detail.Dir != filepath.Join(root, "alpha") {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	wantSnapshots := []Snapshot{
		{Name: "sealed", Date: "1970-01-01T00:00:20Z"},
		{Name: "first", Date: "1970-01-01T00:00:10Z"},
	}
	if !reflect.DeepEqual(detail.Snapshots, wantSnapshots) || !detail.Sealed {
		t.Fatalf("snapshots = %+v, sealed = %v", detail.Snapshots, detail.Sealed)
	}
}

func TestListDetectsMachineMarks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "cloud.conf"), `disk_img="cloud/disk.qcow2"
ryovm_tools="docker,git"
`)
	writeFile(t, filepath.Join(root, "burn.conf"), `disk_img="burn/disk.qcow2"
ryovm_burn="1"
`)
	writeFile(t, filepath.Join(root, "session.conf"), `disk_img="session/disk.qcow2"
`)
	sessionDir := filepath.Join(root, "session")
	if err := os.Mkdir(sessionDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(sessionDir, "session.pid"), processID())
	writeFile(t, filepath.Join(sessionDir, "session.disposable"), "")

	machines, err := (&Manager{Root: root}).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]Machine, len(machines))
	for _, machine := range machines {
		byName[machine.Name] = machine
	}
	if !byName["cloud"].Instant || byName["cloud"].Burn || byName["cloud"].Disposable {
		t.Fatalf("cloud marks = %+v", byName["cloud"])
	}
	if !byName["burn"].Burn || byName["burn"].Disposable || byName["burn"].Running {
		t.Fatalf("burn marks = %+v", byName["burn"])
	}
	if !byName["session"].Disposable || byName["session"].Burn || !byName["session"].Running {
		t.Fatalf("session marks = %+v", byName["session"])
	}
	data, err := json.Marshal(byName["burn"])
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"instant", "burn", "disposable", "sealed"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("machine JSON omitted stable key %q: %s", key, data)
		}
	}
}

func TestListKeepsGoodAndBrokenEntriesIndependent(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "good.conf"), `guest_os="linux"
disk_img="good/disk.qcow2"
cpu_cores="6"
`)
	if err := os.Mkdir(filepath.Join(root, "broken.conf"), 0o700); err != nil {
		t.Fatal(err)
	}

	machines, err := (&Manager{Root: root}).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var good, broken *Machine
	for i := range machines {
		switch machines[i].Name {
		case "good":
			good = &machines[i]
		case "broken":
			broken = &machines[i]
		}
	}
	if good == nil || good.Cores != "6" {
		t.Fatalf("good machine missing from List(): %+v", machines)
	}
	if broken == nil || broken.Guest != "linux" || broken.Cores != "auto" {
		t.Fatalf("broken machine did not get safe defaults: %+v", machines)
	}
}

func TestListShowsEscapingDiskButDeleteRefuses(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "escape.conf"), `disk_img="../outside.qcow2"
cpu_cores="2"
`)
	manager := &Manager{Root: root}
	machines, err := manager.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(machines) != 1 || machines[0].Name != "escape" || machines[0].Cores != "2" {
		t.Fatalf("List() = %+v", machines)
	}
	if err := manager.Delete(context.Background(), "escape", false); err == nil || !strings.Contains(err.Error(), "disk_img escapes the VM root") {
		t.Fatalf("Delete() error = %v", err)
	}
}

func TestLegacyMachineNameWorksOnManagePaths(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	name := "vm1+test"
	confPath := filepath.Join(root, name+".conf")
	writeFile(t, confPath, `disk_img="vm1+test/disk.qcow2"
`)
	manager := &Manager{Root: root}

	if ValidName(name) {
		t.Fatalf("ValidName(%q) = true; legacy names must remain creation-invalid", name)
	}
	if err := manager.SetConfig(name, "ram", "4G"); err != nil {
		t.Fatal(err)
	}
	detail, err := manager.Get(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Name != name || detail.RAM != "4G" {
		t.Fatalf("Get() = %+v", detail)
	}
	if err := manager.Delete(context.Background(), name, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(confPath); !os.IsNotExist(err) {
		t.Fatalf("config remains after Delete(): %v", err)
	}
}

func TestConfigUSBAndPortForwardRoundTrip(t *testing.T) {
	root := t.TempDir()
	manager := &Manager{Root: root}
	confPath := filepath.Join(root, "box.conf")
	writeFile(t, confPath, `guest_os="linux"
disk_img="box/disk.qcow2"
usb_devices=("1111:2222")
port_forwards=("2022:22" "8080:80")
`)

	if err := manager.SetConfig("box", "ram", "8G"); err != nil {
		t.Fatal(err)
	}
	if err := manager.SetUSB(context.Background(), "box", "abcd:1234", true); err != nil {
		t.Fatal(err)
	}
	if err := manager.SetUSB(context.Background(), "box", "1111:2222", false); err != nil {
		t.Fatal(err)
	}
	if err := manager.AddPortForward(context.Background(), "box", "2022:2222"); err != nil {
		t.Fatal(err)
	}
	if err := manager.RemovePortForward(context.Background(), "box", "8080:80"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, line := range []string{
		`ram="8G"`,
		`usb_devices=("abcd:1234")`,
		`port_forwards=("2022:2222")`,
	} {
		if !strings.Contains(text, line+"\n") {
			t.Fatalf("config missing %q:\n%s", line, text)
		}
	}
	forwards, err := manager.PortForwards("box")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(forwards, []PortForward{{Host: "2022", Guest: "2222"}}) {
		t.Fatalf("PortForwards() = %+v", forwards)
	}
}

func TestRenameMovesFilesAndRelativePaths(t *testing.T) {
	root := t.TempDir()
	manager := &Manager{Root: root}
	writeFile(t, filepath.Join(root, "old.conf"), `disk_img="old/disk.qcow2"
iso="old/install.iso"
fixed_iso="/shared/driver.iso"
`)
	oldDir := filepath.Join(root, "old")
	if err := os.Mkdir(oldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(oldDir, "disk.qcow2"), "disk")
	writeFile(t, filepath.Join(oldDir, "old.launch.log"), "log")
	writeFile(t, filepath.Join(oldDir, "old-monitor.socket"), "socket")

	if err := manager.Rename("old", "new"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "new.conf"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, `disk_img="new/disk.qcow2"`) || !strings.Contains(text, `iso="new/install.iso"`) || !strings.Contains(text, `fixed_iso="/shared/driver.iso"`) {
		t.Fatalf("renamed config =\n%s", text)
	}
	for _, path := range []string{
		filepath.Join(root, "new", "new.launch.log"),
		filepath.Join(root, "new", "new-monitor.socket"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing renamed runtime file %s: %v", path, err)
		}
	}
}

func TestSerialCommandNeedsAPort(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	writeFile(t, filepath.Join(bin, "socat"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(bin, "socat"), 0o700); err != nil {
		t.Fatal(err)
	}
	manager := &Manager{Root: root}
	writeFile(t, filepath.Join(root, "box.conf"), "disk_img=\"box/disk.qcow2\"\n")
	box := filepath.Join(root, "box")
	if err := os.Mkdir(box, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(box, "box.pid"), processID())
	if _, err := manager.SerialCommand("box"); err == nil {
		t.Fatal("opened a serial port that is not there")
	}
	socket := filepath.Join(box, "box-serial.socket")
	writeFile(t, socket, "")
	argv, err := manager.SerialCommand("box")
	if err != nil || argv[len(argv)-1] != socket {
		t.Fatalf("argv = %q, %v", argv, err)
	}
}

// socat cuts an address at 108 bytes, so a long machine name has to be
// reached from its own folder.
func TestSerialConsoleReachesALongName(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	writeFile(t, filepath.Join(bin, "socat"), "#!/bin/sh\nfor last; do :; done\ns=${last#UNIX-CONNECT:}\n[ ${#s} -le 107 ] && [ -e \"$s\" ] && echo reached\n")
	if err := os.Chmod(filepath.Join(bin, "socat"), 0o700); err != nil {
		t.Fatal(err)
	}
	name := strings.Repeat("windows-11-", 6)
	box := filepath.Join(root, name)
	if err := os.Mkdir(box, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, name+".conf"), "disk_img=\""+name+"/disk.qcow2\"\n")
	writeFile(t, filepath.Join(box, name+".pid"), processID())
	writeFile(t, filepath.Join(box, name+"-serial.socket"), "")
	argv, err := (&Manager{Root: root}).SerialCommand(name)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "reached") {
		t.Fatalf("%s, %v", out, err)
	}
}

func TestSSHCommandOrdinaryAndBurn(t *testing.T) {
	root := t.TempDir()
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("USER", "host-user")
	manager := &Manager{Root: root}
	writeFile(t, filepath.Join(root, "box.conf"), `disk_img="box/disk.qcow2"
ryovm_ssh_user="guest"
`)
	boxDir := filepath.Join(root, "box")
	if err := os.Mkdir(boxDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(boxDir, "box.pid"), processID())
	writeFile(t, filepath.Join(boxDir, "box.ports"), "ssh,2222\n")
	burnKey := filepath.Join(dataHome, "ryoku", "keys", "ryovm")
	if err := os.MkdirAll(filepath.Dir(burnKey), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, burnKey, "key")

	ordinary, err := manager.SSHCommand("box")
	if err != nil {
		t.Fatal(err)
	}
	wantOrdinary := []string{
		"env", "TERM=xterm-256color", "ssh",
		"-o", "UserKnownHostsFile=" + filepath.Join(boxDir, "box.known_hosts"),
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ConnectTimeout=8",
		"-i", burnKey,
		"-p", "2222", "guest@localhost",
	}
	if !reflect.DeepEqual(ordinary, wantOrdinary) {
		t.Fatalf("ordinary argv = %#v", ordinary)
	}

	writeFile(t, filepath.Join(root, "burn.conf"), `disk_img="burn/disk.qcow2"
ryovm_ssh_user="ryoku"
ryovm_burn="1"
`)
	burnDir := filepath.Join(root, "burn")
	if err := os.Mkdir(burnDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(burnDir, "burn.pid"), processID())
	writeFile(t, filepath.Join(burnDir, "burn.ports"), "ssh,2223\n")
	burn, err := manager.SSHCommand("burn")
	if err != nil {
		t.Fatal(err)
	}
	wantBurn := []string{
		"env", "TERM=xterm-256color", "ssh",
		"-o", "UserKnownHostsFile=/dev/null",
		"-o", "StrictHostKeyChecking=no",
		"-o", "LogLevel=ERROR",
		"-o", "ConnectTimeout=8",
		"-i", burnKey,
		"-p", "2223", "ryoku@localhost",
	}
	if !reflect.DeepEqual(burn, wantBurn) {
		t.Fatalf("burn argv = %#v", burn)
	}
}

func TestValidation(t *testing.T) {
	for _, name := range []string{"alpha", "ubuntu-24.04", "a_b"} {
		if !ValidName(name) {
			t.Errorf("ValidName(%q) = false", name)
		}
	}
	for _, name := range []string{"", ".", "..", "has space", "a/b", "-flag"} {
		if ValidName(name) {
			t.Errorf("ValidName(%q) = true", name)
		}
	}
	manager := &Manager{Root: t.TempDir()}
	if err := manager.Resize(context.Background(), "missing", "64GiB"); err == nil || err.Error() != "size must look like 64G or 4096M" {
		t.Fatalf("bad size error = %v", err)
	}
	if err := manager.AddPortForward(context.Background(), "missing", "0:22"); err == nil || err.Error() != "port out of range in '0:22'" {
		t.Fatalf("bad port error = %v", err)
	}
	if err := manager.AddPortForward(context.Background(), "missing", "host:22"); err == nil || err.Error() != "bad forward 'host:22' (want hostport:guestport)" {
		t.Fatalf("bad forward error = %v", err)
	}
}

func writeExecutable(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func processID() string {
	return strconv.Itoa(os.Getpid())
}

// fakeQuickemu puts a quickemu on PATH that keeps its pid file pointing at a
// real process while "running" and records every call.
func fakeQuickemu(t *testing.T, root string) string {
	t.Helper()
	bin, calls := t.TempDir(), filepath.Join(t.TempDir(), "calls")
	script := `#!/bin/sh
echo "$*" >>"` + calls + `"
name=${2%.conf}
case "$*" in
*--kill*) rm -f "` + root + `/$name/$name.pid" ;;
*) echo ` + processID() + ` >"` + root + `/$name/$name.pid" ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "quickemu"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	return calls
}

func TestCloneLeavesBehindWhatMachinesCannotShare(t *testing.T) {
	root := t.TempDir()
	manager := &Manager{Root: root}
	writeFile(t, filepath.Join(root, "box.conf"), `guest_os="linux"
disk_img="box/disk.qcow2"
iso="box/system.iso"
fixed_iso="box/seed.iso"
macaddr="52:54:00:00:00:01"
ssh_port="2222"
port_forwards=("8080:80")
ram="8G"
`)
	if err := os.Mkdir(filepath.Join(root, "box"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"disk.qcow2", "OVMF_VARS.fd", "seed.iso", "box.ports", "box.log"} {
		writeFile(t, filepath.Join(root, "box", name), name)
	}
	if err := manager.Clone(context.Background(), "box", "copy"); err != nil {
		t.Fatal(err)
	}
	conf, err := os.ReadFile(filepath.Join(root, "copy.conf"))
	if err != nil {
		t.Fatal(err)
	}
	want := `guest_os="linux"
disk_img="copy/disk.qcow2"
fixed_iso="copy/seed.iso"
ram="8G"
`
	if string(conf) != want {
		t.Fatalf("config:\n%s", conf)
	}
	entries, _ := os.ReadDir(filepath.Join(root, "copy"))
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if !reflect.DeepEqual(names, []string{"OVMF_VARS.fd", "disk.qcow2", "seed.iso"}) {
		t.Fatalf("files = %v", names)
	}
	if err := manager.Clone(context.Background(), "box", "copy"); err == nil {
		t.Fatal("a clone replaced an existing machine")
	}
	writeFile(t, filepath.Join(root, "box", "box.pid"), processID())
	if err := manager.Clone(context.Background(), "box", "other"); err == nil {
		t.Fatal("a running machine's disk was copied")
	}
}

func TestWhileOffStartsTheMachineTheWayItRan(t *testing.T) {
	root := t.TempDir()
	calls := fakeQuickemu(t, root)
	manager := &Manager{Root: root}
	writeFile(t, filepath.Join(root, "box.conf"), "disk_img=\"box/disk.qcow2\"\ndisplay=\"none\"\n")
	if err := os.Mkdir(filepath.Join(root, "box"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "box", "disk.qcow2"), "")
	ran := 0
	change := func() error {
		ran++
		if running(filepath.Join(root, "box", "box.pid")) {
			t.Fatal("changed while it runs")
		}
		return nil
	}
	if err := manager.WhileOff(context.Background(), "box", true, time.Second, change); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(calls); err == nil || ran != 1 {
		t.Fatal("a machine that was off got started")
	}
	writeFile(t, filepath.Join(root, "box", "box.pid"), processID())
	if err := manager.Allow("box", "Codex", "Started it"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ChangeControl("box", func(s *control.State) { s.Take(time.Now()) }); err != nil {
		t.Fatal(err)
	}
	if err := manager.WhileOff(context.Background(), "box", true, time.Second, change); err != nil {
		t.Fatal(err)
	}
	if state, err := manager.Control("box"); err != nil || state.Holder != control.Person || state.Agent != "Codex" {
		t.Fatalf("after the restart: %+v, %v", state, err)
	}
	if err := manager.Allow("box", "Codex", "Pressed A"); err == nil {
		t.Fatal("a restart took control from the person")
	}
	log, _ := os.ReadFile(calls)
	if want := "--vm box.conf --kill\n--vm box.conf --display none --viewer none --extra_args  -qmp unix:box/box-qmp.sock,server=on,wait=off\n"; string(log) != want || ran != 2 {
		t.Fatalf("calls:\n%s", log)
	}
}

func TestShutDownNeverKills(t *testing.T) {
	root := t.TempDir()
	calls := fakeQuickemu(t, root)
	manager := &Manager{Root: root}
	writeFile(t, filepath.Join(root, "box.conf"), "disk_img=\"box/disk.qcow2\"\n")
	if err := os.Mkdir(filepath.Join(root, "box"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "box", "box.pid"), processID())
	listener, err := net.Listen("unix", filepath.Join(root, "box", "box-monitor.socket"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("(qemu)"))
		_, _ = conn.Read(make([]byte, 64))
		_, _ = conn.Write([]byte("(qemu)"))
	}()
	if err := manager.ShutDown(context.Background(), "box", 300*time.Millisecond); err == nil || !strings.Contains(err.Error(), "hasn't shut down yet") {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Stat(calls); err == nil {
		t.Fatal("the machine was killed")
	}
}

func TestSettingsChangedWhileRunningWaitForARestart(t *testing.T) {
	root := t.TempDir()
	manager := &Manager{Root: root}
	conf := filepath.Join(root, "box.conf")
	writeFile(t, conf, "disk_img=\"box/disk.qcow2\"\n")
	if err := os.Mkdir(filepath.Join(root, "box"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "box", "disk.qcow2"), "")
	writeFile(t, filepath.Join(root, "box", "box.pid"), processID())
	past := time.Now().Add(-time.Minute)
	if err := os.Chtimes(conf, past, past); err != nil {
		t.Fatal(err)
	}
	waiting := func() bool {
		detail, err := manager.Get(context.Background(), "box")
		if err != nil {
			t.Fatal(err)
		}
		return detail.RestartToApply
	}
	if waiting() {
		t.Fatal("nothing changed yet")
	}
	if err := manager.SetConfig("box", "ram", "8G"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(root, "box", "box.pid"), past, past); err != nil {
		t.Fatal(err)
	}
	if !waiting() {
		t.Fatal("a change made while it runs is not reported")
	}
	if err := manager.SetConfig("box", "disk_size", "128G"); err == nil {
		t.Fatal("the size of an existing disk was only written down")
	}
}

// Giving control back closes the viewer the person had, and never another
// process that got its number since.
func TestGiveBackClosesTheViewer(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "box"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "box.conf"), "disk_img=\"box/disk.qcow2\"\n")
	writeFile(t, filepath.Join(root, "box", "box.pid"), processID())
	manager := &Manager{Root: root}
	for name, closes := range map[string]bool{"/usr/bin/spicy": true, "sleep": false} {
		command := exec.Command("sleep", "30")
		command.Args[0] = name
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan struct{})
		go func() { _ = command.Wait(); close(ended) }()
		if _, err := manager.ChangeControl("box", func(s *control.State) { s.Take(time.Now()); s.Viewer = command.Process.Pid }); err != nil {
			t.Fatal(err)
		}
		if err := manager.GiveBack("box"); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ended:
			if !closes {
				t.Errorf("%s was ended", name)
			}
		case <-time.After(300 * time.Millisecond):
			if closes {
				t.Errorf("%s still runs", name)
			}
			_ = command.Process.Kill()
			<-ended
		}
	}
}

package guard

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ryoku-dev/ryoport/internal/control"
)

// qemu is a pretend monitor that, like the real one, serves one caller at a
// time and echoes what is typed.
type qemu struct {
	mu   sync.Mutex
	done []string
}

func (q *qemu) did() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return strings.Join(q.done, "|")
}

func (q *qemu) serve(t *testing.T, socket string) {
	t.Helper()
	listener := listen(t, socket)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			fmt.Fprint(conn, "QEMU 11 monitor - type 'help' for more information\r\n(qemu) ")
			for lines := bufio.NewScanner(conn); lines.Scan(); {
				q.mu.Lock()
				q.done = append(q.done, lines.Text())
				q.mu.Unlock()
				fmt.Fprintf(conn, "\x1b[K%s\r\nreply to %s\r\n", lines.Text(), lines.Text())
				time.Sleep(5 * time.Millisecond) // an answer can come in two parts
				fmt.Fprint(conn, "(qemu) ")
			}
			conn.Close()
		}
	}()
}

// listen makes a socket at any path, also one too long to bind, the way QEMU
// does from its own folder.
func listen(t *testing.T, socket string) net.Listener {
	t.Helper()
	short, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(short) })
	listener, err := net.Listen("unix", filepath.Join(short, "s"))
	if err != nil {
		t.Fatal(err)
	}
	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	t.Cleanup(func() { listener.Close() })
	if err := os.Rename(filepath.Join(short, "s"), socket); err != nil {
		t.Fatal(err)
	}
	return listener
}

// longFolder is where a machine's sockets pass the 107 bytes of an address,
// with a short link to it for the test's own dialling.
func longFolder(t *testing.T) (dir, short string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), strings.Repeat("windows-11-", 10))
	short, err := os.MkdirTemp("", "l")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(short) })
	short = filepath.Join(short, "l")
	if err := errors.Join(os.Mkdir(dir, 0o700), os.Symlink(dir, short)); err != nil {
		t.Fatal(err)
	}
	return dir, short
}

func setUp(t *testing.T) (Machine, *qemu, *atomic.Value, func()) {
	t.Helper()
	return setUpIn(t, t.TempDir())
}

func setUpIn(t *testing.T, dir string) (Machine, *qemu, *atomic.Value, func()) {
	t.Helper()
	m := Machine{Name: "vm", Monitor: filepath.Join(dir, "vm-monitor.socket"), QMP: filepath.Join(dir, "vm-qmp.sock"), State: filepath.Join(dir, "vm.control.json"), PIDFile: filepath.Join(dir, "vm.pid"), Ports: filepath.Join(dir, "vm.ports")}
	if err := os.WriteFile(m.PIDFile, fmt.Append(nil, os.Getpid()), 0o600); err != nil {
		t.Fatal(err)
	}
	q := new(qemu)
	q.serve(t, m.Monitor)
	who, old := new(atomic.Value), callerOf
	who.Store("")
	callerOf = func(*net.UnixConn) string { return who.Load().(string) }
	t.Cleanup(func() { callerOf = old })
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- Run(ctx, m) }()
	for try := 0; !m.Standing(); try++ {
		if try == 200 {
			t.Fatal("no guard")
		}
		time.Sleep(10 * time.Millisecond)
	}
	leave := sync.OnceFunc(func() {
		cancel()
		if err := <-ended; err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(leave)
	return m, q, who, leave
}

// ask is how scripts use the monitor today: connect, send lines, leave.
func ask(t *testing.T, socket string, lines ...string) string {
	t.Helper()
	conn, err := net.Dial("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	all, part := "", make([]byte, 4096)
	for range len(lines) + 1 {
		for end := false; !end; end = strings.HasSuffix(all, "(qemu) ") {
			n, err := conn.Read(part)
			if err != nil {
				t.Fatalf("after %q: %v", all, err)
			}
			all += string(part[:n])
		}
		if len(lines) == 0 {
			break
		}
		fmt.Fprintln(conn, lines[0])
		lines = lines[1:]
	}
	return all
}

func TestPersonAndAgentShareAMachine(t *testing.T) {
	m, q, who, leave := setUp(t)
	if got := ask(t, m.Monitor, "info status"); !strings.Contains(got, "reply to info status") {
		t.Fatalf("the monitor does not come through: %q", got)
	}
	state := func() control.State { return control.Read(m.State, os.Getpid(), time.Now()) }
	if s := state(); s.Holder != control.Nobody {
		t.Fatalf("a person's look took control: %+v", s)
	}

	who.Store("Codex")
	ask(t, m.Monitor, "info status", "sendkey h", "sendkey i", "sendkey ret")
	if s := state(); s.Holder != control.Agent || s.Agent != "Codex" || len(s.Steps) != 2 {
		t.Fatalf("the agent is not seen: %+v", s)
	}

	if _, err := control.Change(m.State, os.Getpid(), time.Now(), func(s *control.State) { s.Take(time.Now()) }); err != nil {
		t.Fatal(err)
	}
	before := q.did()
	got := ask(t, m.Monitor, "sendkey x", "system_reset", "ryoport click 0.5 0.5 left")
	if strings.Count(got, "Error: the person at this computer has control of vm") != 3 || q.did() != before {
		t.Fatalf("the agent got through: %q, QEMU did %q", got, q.did())
	}
	if got := ask(t, m.Monitor, "info status"); !strings.Contains(got, "reply to info status") {
		t.Fatalf("the agent may no longer look: %q", got)
	}
	who.Store("")
	ask(t, m.Monitor, "sendkey p")
	if !strings.HasSuffix(q.did(), "sendkey p") {
		t.Fatal("the person cannot type")
	}

	who.Store("Codex")
	if _, err := control.Change(m.State, os.Getpid(), time.Now(), func(s *control.State) { s.GiveBack(time.Now()) }); err != nil {
		t.Fatal(err)
	}
	ask(t, m.Monitor, "sendkey y")
	if !strings.HasSuffix(q.did(), "sendkey y") {
		t.Fatal("the agent did not get it back")
	}

	leave()
	if got := ask(t, m.Monitor, "info version"); !strings.Contains(got, "reply to info version") {
		t.Fatalf("QEMU's own socket is not back: %q", got)
	}
}

// A guard that was killed leaves its dead socket in QEMU's place.
func TestTheNextGuardMendsWhatAKilledOneLeft(t *testing.T) {
	long, _ := longFolder(t)
	for _, dir := range []string{t.TempDir(), long} {
		m := Machine{Name: "vm", Monitor: filepath.Join(dir, "vm-monitor.socket")}
		new(qemu).serve(t, m.own())
		listen(t, m.Monitor).Close()
		m.heal()
		if !answers(m.Monitor) {
			t.Fatalf("not mended in %s", dir)
		}
	}
}

// A machine with a long name is guarded and pointed at like any other.
func TestLongNames(t *testing.T) {
	dir, short := longFolder(t)
	m, q, _, leave := setUpIn(t, dir)
	listener := listen(t, m.QMP)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		fmt.Fprintln(conn, `{"QMP": {}}`)
		for lines := bufio.NewScanner(conn); lines.Scan(); {
			fmt.Fprintln(conn, `{"return": {}}`)
		}
	}()
	monitor := filepath.Join(short, "vm-monitor.socket")
	if got := ask(t, monitor, "info status"); !strings.Contains(got, "reply to info status") {
		t.Fatalf("the monitor does not come through: %q", got)
	}
	if got := ask(t, monitor, "ryoport click 0.5 0.5 left 1"); strings.Contains(got, "Error") {
		t.Fatal(got)
	}
	leave()
	if q.did() != "info status" {
		t.Fatalf("QEMU was told %q", q.did())
	}
}

func TestPointer(t *testing.T) {
	m, _, _, _ := setUp(t)
	if got := ask(t, m.Monitor, "ryoport move 0.5 0.5"); !strings.Contains(got, "Restart it once") {
		t.Fatalf("a machine without that socket says %q", got)
	}
	listener, err := net.Listen("unix", m.QMP)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	sent := make(chan string, 100)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		fmt.Fprintln(conn, `{"QMP": {"version": {}, "capabilities": []}}`)
		for lines := bufio.NewScanner(conn); lines.Scan(); {
			sent <- lines.Text()
			fmt.Fprintln(conn, `{"event": "RESUME"}`)
			fmt.Fprintln(conn, `{"return": {}}`)
		}
	}()
	if got := ask(t, m.Monitor, "ryoport click 0.5 1 right 2"); strings.Contains(got, "Error") {
		t.Fatal(got)
	}
	close(sent)
	var all []string
	for line := range sent {
		if !json.Valid([]byte(line)) {
			t.Errorf("not JSON: %s", line)
		}
		all = append(all, line)
	}
	if len(all) != 6 || !strings.Contains(all[1], `"value":16384`) || !strings.Contains(all[1], `"value":32767`) || !strings.Contains(all[2], `"button":"right","down":true`) || !strings.Contains(all[5], `"down":false`) {
		t.Fatalf("sent %d:\n%s", len(all), strings.Join(all, "\n"))
	}
	if got := ask(t, m.Monitor, "ryoport click 1 1 fire"); !strings.Contains(got, "Error") {
		t.Fatal("any button goes")
	}
}

func TestClientsOf(t *testing.T) {
	dir := t.TempDir()
	const tcp = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
		"   0: 0100007F:9C40 0100007F:56CC 01 00000000:00000000 00:00000000 00000000  1000        0 111 1\n" + // to 22220
		"   1: 0100007F:56CC 0100007F:9C40 01 00000000:00000000 00:00000000 00000000  1000        0 222 1\n" + // QEMU's end
		"   2: 0100007F:9C41 0100007F:56CC 06 00000000:00000000 00:00000000 00000000  1000        0 333 1\n" // closing
	if err := os.WriteFile(filepath.Join(dir, "tcp"), []byte(tcp), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := clientsOf(dir, 22220); len(got) != 1 || got[0] != "111" {
		t.Fatalf("clients: %v", got)
	}
}

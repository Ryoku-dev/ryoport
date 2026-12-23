// Package guard stands between a running machine and whoever drives it. It
// takes the place of QEMU's monitor socket, so what already types into that
// socket goes through it unchanged. It knows from the kernel who is calling,
// notes what agents do, and lets them do nothing while the person has control.
package guard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ryoku-dev/ryoport/internal/control"
)

// Machine is where one machine keeps what the guard needs.
type Machine struct {
	Name    string
	Monitor string // the socket everyone knows
	QMP     string // QEMU's other monitor, which can move the pointer
	State   string // the control file
	PIDFile string
	Ports   string // quickemu's list of forwarded ports
}

func (m Machine) own() string  { return filepath.Join(filepath.Dir(m.Monitor), m.Name+"-guard.sock") }
func (m Machine) lock() string { return filepath.Join(filepath.Dir(m.Monitor), m.Name+".guard.lock") }

// PID is the running QEMU, or 0.
func (m Machine) PID() int {
	data, err := os.ReadFile(m.PIDFile)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 || unix.Kill(pid, 0) == unix.ESRCH {
		return 0
	}
	return pid
}

// Standing reports whether a guard stands before this run of the machine.
func (m Machine) Standing() bool {
	file, err := os.OpenFile(m.lock(), os.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer file.Close()
	if !errors.Is(unix.Flock(int(file.Fd()), unix.LOCK_SH|unix.LOCK_NB), unix.EWOULDBLOCK) {
		return false
	}
	// the guard of the run before leaves a moment after it
	data, _ := io.ReadAll(io.LimitReader(file, 32))
	return string(data) == strconv.Itoa(m.PID())
}

// Post puts a guard before the machine in a process of its own, which stays
// for as long as the machine runs, also when the window closes.
func Post(m Machine) error {
	if m.PID() == 0 || m.Standing() {
		return nil
	}
	self, err := os.Executable()
	if _, gone := os.Stat(self); err != nil || gone != nil { // it was updated since it started
		if self, err = exec.LookPath("ryoport"); err != nil {
			return err
		}
	}
	command := exec.Command(self, "guard", m.Name)
	command.Dir = "/"
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return err
	}
	go command.Wait()
	for range 160 {
		if m.Standing() {
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return fmt.Errorf("the guard of %s did not start", m.Name)
}

// Run stands before the machine until it stops. Another guard already there
// is no error.
func Run(ctx context.Context, m Machine) error {
	lock, err := os.OpenFile(m.lock(), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	for try := 0; unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil; try++ {
		if try == 30 || m.Standing() {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	pid := m.PID()
	if pid == 0 {
		return fmt.Errorf("%s is not running", m.Name)
	}
	m.heal()
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: m.own(), Net: "unix"})
	if err != nil {
		return err
	}
	defer listener.Close()
	listener.SetUnlinkOnClose(false)
	if err := os.Chmod(m.own(), 0o600); err != nil {
		return err
	}
	// from here QEMU's socket has the guard's name, and the guard QEMU's
	if err := swap(m.own(), m.Monitor); err != nil {
		_ = os.Remove(m.own())
		return err
	}
	defer m.leave(pid)
	if err := errors.Join(lock.Truncate(0), second(lock.WriteAt([]byte(strconv.Itoa(pid)), 0))); err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	context.AfterFunc(ctx, func() { listener.Close() })
	g := &guard{Machine: m, pid: pid, ready: make(chan struct{})}
	go func() {
		defer cancel()
		g.hold(ctx)
	}()
	go g.watchShells(ctx)
	for {
		conn, err := listener.AcceptUnix()
		if err != nil {
			break
		}
		go g.serve(ctx, conn, callerOf(conn))
	}
	return nil
}

func second(_ int, err error) error { return err }

// heal puts QEMU's socket back where a guard that was killed left it aside.
func (m Machine) heal() {
	if answers(m.own()) && !answers(m.Monitor) {
		_ = os.Rename(m.own(), m.Monitor)
		return
	}
	_ = os.Remove(m.own())
}

// leave gives QEMU its socket back, or clears up after it.
func (m Machine) leave(pid int) {
	if m.PID() == pid {
		_ = os.Rename(m.own(), m.Monitor)
		return
	}
	_ = os.Remove(m.own())
	// the next run may have its socket there by now
	if !answers(m.Monitor) {
		_ = os.Remove(m.Monitor)
	}
}

func answers(socket string) bool {
	conn, err := net.DialTimeout("unix", socket, time.Second)
	if err != nil {
		// QEMU serves one at a time, and a full queue is still a QEMU
		return errors.Is(err, unix.EAGAIN)
	}
	conn.Close()
	return true
}

func swap(a, b string) error {
	err := unix.Renameat2(unix.AT_FDCWD, a, unix.AT_FDCWD, b, unix.RENAME_EXCHANGE)
	if !errors.Is(err, unix.EINVAL) && !errors.Is(err, unix.ENOSYS) {
		return err
	}
	// not every file system can do it at once
	aside := a + ".aside"
	return errors.Join(os.Rename(b, aside), os.Rename(a, b), os.Rename(aside, a))
}

// callerOf names the agent at the other end. Tests stand in for it.
var callerOf = func(conn *net.UnixConn) string {
	raw, err := conn.SyscallConn()
	if err != nil {
		return ""
	}
	name := ""
	_ = raw.Control(func(fd uintptr) {
		if cred, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED); err == nil {
			name = control.Caller(int(cred.Pid))
		}
	})
	return name
}

type guard struct {
	Machine
	pid   int
	ready chan struct{}
	hello []byte

	mu  sync.Mutex // one command at a time, as QEMU takes them
	up  net.Conn
	qmp *pointerLine
}

var (
	prompt = []byte("(qemu) ")
	escape = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
)

// hold keeps the one connection QEMU serves, until QEMU is gone.
func (g *guard) hold(ctx context.Context) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", g.own())
	if err != nil {
		return
	}
	defer conn.Close()
	g.up = conn
	// whoever was there before the guard is let finish
	if g.hello, err = g.answer(ctx, 0); err != nil {
		return
	}
	close(g.ready)
	for ctx.Err() == nil && unix.Kill(g.pid, 0) != unix.ESRCH {
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

// answer reads until QEMU prompts for the next command. Zero waits for ever.
func (g *guard) answer(ctx context.Context, most time.Duration) ([]byte, error) {
	var until time.Time
	if most > 0 {
		until = time.Now().Add(most)
	}
	if err := g.up.SetReadDeadline(until); err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { g.up.SetReadDeadline(time.Now()) })
	defer stop()
	var all []byte
	part := make([]byte, 1<<15)
	for {
		n, err := g.up.Read(part)
		all = append(all, part[:n]...)
		if bytes.HasSuffix(escape.ReplaceAll(all, nil), prompt) {
			return all, nil
		}
		if err != nil {
			return all, err
		}
	}
}

// serve speaks QEMU's monitor to one caller. who is the agent it works for.
func (g *guard) serve(ctx context.Context, conn net.Conn, who string) {
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	select {
	case <-g.ready:
	case <-ctx.Done():
		return
	}
	if _, err := conn.Write(g.hello); err != nil {
		return
	}
	var held []byte
	part := make([]byte, 4096)
	for {
		at := bytes.IndexAny(held, "\r\n")
		if at < 0 {
			n, err := conn.Read(part)
			held = append(held, part[:n]...)
			if err != nil || len(held) > 1<<16 {
				return
			}
			continue
		}
		line := strings.TrimSpace(string(held[:at]))
		held = held[at+1:]
		if line == "" {
			continue
		}
		reply, err := g.command(ctx, line, who)
		if len(reply) > 0 {
			// a caller that has left still gets its command done
			_, _ = conn.Write(reply)
		}
		if err != nil {
			return
		}
	}
}

func (g *guard) command(ctx context.Context, line, who string) ([]byte, error) {
	if what, acts := control.Act(line); acts && who != "" {
		if err := g.allow(who, what); err != nil {
			return say(err), nil
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if rest, mine := strings.CutPrefix(line, control.Verb+" "); mine {
		return say(g.point(rest)), nil
	}
	if _, err := g.up.Write([]byte(line + "\n")); err != nil {
		return nil, err
	}
	// a snapshot of a machine's memory takes minutes
	return g.answer(ctx, 15*time.Minute)
}

func say(err error) []byte {
	if err == nil {
		return []byte("\r\n(qemu) ")
	}
	return []byte("\r\nError: " + err.Error() + "\r\n(qemu) ")
}

func (g *guard) allow(who, what string) error {
	may, now := true, time.Now()
	_, err := control.Change(g.State, g.pid, now, func(s *control.State) { may = s.Did(who, what, now) })
	if err != nil {
		return err
	}
	if !may {
		return control.Refusal(g.Name)
	}
	return nil
}

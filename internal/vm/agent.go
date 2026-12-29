package vm

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/guard"
	"github.com/ryoku-dev/ryoport/internal/qmp"
	"github.com/ryoku-dev/ryoport/internal/xdg"
)

// Guard is where the guard of that machine finds what it needs.
func (m *Manager) Guard(name string) (guard.Machine, error) {
	_, dir, pid, ports, err := m.runtimePaths(name)
	if err != nil {
		return guard.Machine{}, err
	}
	in := func(end string) string { return filepath.Join(dir, name+end) }
	return guard.Machine{Name: name, Monitor: in("-monitor.socket"), QMP: in("-qmp.sock"), State: in(".control.json"), PIDFile: pid, Ports: ports}, nil
}

// Protect sees to it that a guard stands before a running machine.
func (m *Manager) Protect(name string) error {
	if m.Post == nil {
		return nil
	}
	machine, err := m.Guard(name)
	if err != nil || machine.PID() == 0 {
		return err
	}
	if info, err := os.Stat(machine.Monitor); err != nil || info.Mode()&os.ModeSocket == 0 {
		return nil // it was set up without a monitor
	}
	return m.Post(machine)
}

// Control is who drives the machine now.
func (m *Manager) Control(name string) (control.State, error) {
	machine, err := m.Guard(name)
	if err != nil {
		return control.State{}, err
	}
	return control.Read(machine.State, machine.PID(), time.Now()), nil
}

// ChangeControl changes who drives it.
func (m *Manager) ChangeControl(name string, change func(*control.State)) (control.State, error) {
	machine, err := m.Guard(name)
	if err != nil {
		return control.State{}, err
	}
	pid := machine.PID()
	if pid == 0 {
		return control.State{}, fmt.Errorf("%s is not running", name)
	}
	return control.Change(machine.State, pid, time.Now(), change)
}

// GiveBack gives control back to the agent, and closes the window the person
// had the machine open in: with it they could still type.
func (m *Manager) GiveBack(name string) error {
	viewer := 0
	_, err := m.ChangeControl(name, func(s *control.State) {
		viewer, s.Viewer = s.Viewer, 0
		s.GiveBack(time.Now())
	})
	if viewer == 0 || err != nil {
		return err
	}
	line, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", viewer))
	program, _, _ := strings.Cut(string(line), "\x00")
	if base := filepath.Base(program); base == "spicy" || base == "remote-viewer" {
		_ = syscall.Kill(viewer, syscall.SIGTERM)
	}
	return nil
}

// Allow notes what agent does to a running machine, and refuses it while the
// person has control. A person may do anything, and so may anyone to a
// machine that is off.
func (m *Manager) Allow(name, agent, what string) error {
	if agent == "" {
		return nil
	}
	machine, err := m.Guard(name)
	if err != nil || machine.PID() == 0 {
		return nil // what comes next says what is wrong
	}
	may := true
	if _, err := m.ChangeControl(name, func(s *control.State) { may = s.Did(agent, what, time.Now()) }); err != nil {
		return err
	}
	if !may {
		return control.Refusal(name)
	}
	return nil
}

// WaitForControl returns once the person neither has control nor was asked to
// step in, or when most has passed.
func (m *Manager) WaitForControl(ctx context.Context, name string, most time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, most)
	defer cancel()
	for {
		state, err := m.Control(name)
		if err != nil || state.Holder != control.Person && state.Ask == "" {
			return err
		}
		select {
		case <-ctx.Done():
			if state.Ask != "" {
				return fmt.Errorf("the person has not taken control of %s yet. Wait again, or go on without them", name)
			}
			return fmt.Errorf("the person still has control of %s. Wait again, or do something else first", name)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Picture is the machine's screen as a PNG at its own size, blank or not.
func (m *Manager) Picture(ctx context.Context, name string) (picture []byte, width, height int, err error) {
	monitor, _, pid, err := m.livePaths(name)
	if err != nil {
		return nil, 0, 0, err
	}
	if !running(pid) {
		return nil, 0, 0, fmt.Errorf("%s is not running", name)
	}
	dir, err := os.MkdirTemp(xdg.RuntimeDir(), "ryoport-screen-")
	if err != nil {
		return nil, 0, 0, err
	}
	defer os.RemoveAll(dir)
	screen, err := qmp.FullScreen(ctx, monitor, filepath.Join(dir, "screen.ppm"))
	if err != nil {
		return nil, 0, 0, err
	}
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, screen); err != nil {
		return nil, 0, 0, err
	}
	return out.Bytes(), screen.Rect.Dx(), screen.Rect.Dy(), nil
}

// Press presses key combinations one after the other, as QEMU names them:
// ret, ctrl-alt-f2, meta_l-e.
func (m *Manager) Press(ctx context.Context, name string, combos ...string) error {
	lines := make([]string, len(combos))
	for i, combo := range combos {
		combo = plainCombo(combo)
		if combo == "" || strings.ContainsAny(combo, " \r\n\t") {
			return fmt.Errorf("%q is not a key", combo)
		}
		lines[i] = "sendkey " + combo
	}
	return m.tell(ctx, name, 60*time.Millisecond, lines...)
}

// plainCombo takes what people write for what QEMU knows: Ctrl+Enter.
func plainCombo(combo string) string {
	parts := strings.FieldsFunc(strings.ToLower(combo), func(r rune) bool { return r == '+' || r == '-' })
	for i, part := range parts {
		if known := map[string]string{
			"enter": "ret", "return": "ret", "escape": "esc", "space": "spc", "super": "meta_l", "win": "meta_l", "meta": "meta_l", "cmd": "meta_l",
			"control": "ctrl", "del": "delete", "pageup": "pgup", "pagedown": "pgdn", "page_up": "pgup", "page_down": "pgdn", "option": "alt",
		}[part]; known != "" {
			parts[i] = known
		}
	}
	return strings.Join(parts, "-")
}

// typed is every character of a US keyboard that is not a letter or a digit.
var typed = map[rune]string{
	' ': "spc", '\n': "ret", '\t': "tab", '-': "minus", '=': "equal", '[': "bracket_left", ']': "bracket_right", ';': "semicolon",
	'\'': "apostrophe", '`': "grave_accent", '\\': "backslash", ',': "comma", '.': "dot", '/': "slash",
	'_': "shift-minus", '+': "shift-equal", '{': "shift-bracket_left", '}': "shift-bracket_right", ':': "shift-semicolon",
	'"': "shift-apostrophe", '~': "shift-grave_accent", '|': "shift-backslash", '<': "shift-comma", '>': "shift-dot", '?': "shift-slash",
	'!': "shift-1", '@': "shift-2", '#': "shift-3", '$': "shift-4", '%': "shift-5", '^': "shift-6", '&': "shift-7", '*': "shift-8", '(': "shift-9", ')': "shift-0",
}

// Type types text on the machine's keyboard, which is a US one.
func (m *Manager) Type(ctx context.Context, name, text string) error {
	var lines []string
	for _, r := range strings.ReplaceAll(text, "\r\n", "\n") {
		combo := typed[r]
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			combo = string(r)
		case r >= 'A' && r <= 'Z':
			combo = "shift-" + strings.ToLower(string(r))
		}
		if combo == "" {
			return fmt.Errorf("%q is not on the machine's keyboard. Send it over SSH instead", r)
		}
		lines = append(lines, "sendkey "+combo+" 20")
	}
	return m.tell(ctx, name, 45*time.Millisecond, lines...)
}

// Pointer moves, clicks, drags and scrolls at places counted in the pixels of
// Picture.
func (m *Manager) Pointer(ctx context.Context, name, verb string, places []int, button string, times int) error {
	want := map[string]int{"move": 2, "click": 2, "drag": 4, "scroll": 2}[verb]
	if want == 0 || len(places) != want {
		return errors.New("the pointer can move X Y, click X Y, drag X Y X Y and scroll X Y NOTCHES")
	}
	_, width, height, err := m.Picture(ctx, name)
	if err != nil {
		return err
	}
	line := []string{control.Verb, verb}
	for i, place := range places {
		most := []int{width, height}[i%2]
		if place < 0 || place >= most {
			return fmt.Errorf("%d is outside the screen, which is %d by %d", place, width, height)
		}
		line = append(line, fmt.Sprintf("%.6f", float64(place)/float64(max(1, most-1))))
	}
	if times != 0 && (verb == "click" || verb == "scroll") {
		line = append(line, fmt.Sprint(times))
	}
	if button != "" && verb != "scroll" {
		line = append(line, button)
	}
	return m.tell(ctx, name, 0, strings.Join(line, " "))
}

func (m *Manager) tell(ctx context.Context, name string, gap time.Duration, lines ...string) error {
	monitor, _, pid, err := m.livePaths(name)
	if err != nil {
		return err
	}
	if !running(pid) {
		return fmt.Errorf("%s is not running", name)
	}
	if err := m.Protect(name); err != nil {
		return err
	}
	return qmp.Tell(ctx, monitor, gap, lines...)
}

// extraArgs asks QEMU for its other monitor, which can move the pointer, and
// for a window that scales. quickemu splits what it is given at spaces.
func (m *Manager) extraArgs(name, dir, window string) []string {
	var extra string
	relative, err := filepath.Rel(m.Root, dir)
	if err == nil && !strings.HasPrefix(relative, "..") && !slices.ContainsFunc([]rune(relative), func(r rune) bool { return strings.ContainsRune(" \t,*?[", r) }) {
		extra = " -qmp unix:" + filepath.Join(relative, name+"-qmp.sock") + ",server=on,wait=off"
	}
	if window != "" {
		extra += " -display " + window
	}
	if extra == "" {
		return nil
	}
	return []string{"--extra_args", extra}
}

// Run runs command in the machine over SSH, without a terminal, and returns
// what it said and its exit code.
func (m *Manager) Run(ctx context.Context, name, command string) (output string, code int, err error) {
	argv, err := m.SSHCommand(name)
	if err != nil {
		return "", 0, err
	}
	at := slices.Index(argv, "ssh") + 1
	argv = append(slices.Insert(slices.Clone(argv), at, "-o", "BatchMode=yes"), command)
	run := exec.CommandContext(ctx, argv[0], argv[1:]...)
	run.WaitDelay = time.Second
	var out tail
	run.Stdout, run.Stderr = &out, &out
	err = run.Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return out.String(), 0, fmt.Errorf("it took too long and was left: %w", ctx.Err())
	case errors.As(err, &exit) && exit.ExitCode() != 255:
		return out.String(), exit.ExitCode(), nil
	case err != nil:
		return "", 0, fmt.Errorf("SSH into %s failed: %s", name, cmp.Or(firstNonemptyLine(out.data), err.Error()))
	}
	return out.String(), 0, nil
}

// tail keeps the last of a long output.
type tail struct {
	data []byte
	cut  bool
}

const tailMost = 60_000

func (t *tail) Write(p []byte) (int, error) {
	t.data = append(t.data, p...)
	if over := len(t.data) - tailMost; over > 0 {
		t.data, t.cut = append([]byte(nil), t.data[over:]...), true
	}
	return len(p), nil
}

func (t *tail) String() string {
	if t.cut {
		return "[the start was left out]\n" + string(t.data)
	}
	return string(t.data)
}

// Ran is what running command is called in the list of what an agent did: the
// program, and none of its arguments, which can hold a password.
func Ran(command string) string {
	for word := range strings.FieldsSeq(command) {
		if word == "sudo" || word == "env" || strings.HasPrefix(word, "-") || strings.Contains(word, "=") {
			continue
		}
		word = strings.Trim(filepath.Base(word), "\"'();&|")
		if word != "" && len(word) <= 24 {
			return "Ran " + word
		}
		break
	}
	return "Ran a command"
}

// AskPerson asks the person to do something in the machine: a password, a
// choice, a look. The window shows it, and so does a notification.
func (m *Manager) AskPerson(name, agent, what string) error {
	what = strings.Join(strings.Fields(what), " ")
	if what == "" {
		return errors.New("say what the person should do")
	}
	if runes := []rune(what); len(runes) > 240 {
		what = string(runes[:239]) + "…"
	}
	agent = cmp.Or(agent, "An agent")
	if _, err := m.ChangeControl(name, func(s *control.State) {
		if s.Holder != control.Person {
			s.Did(agent, "Asked for your help", time.Now())
			s.Ask = what
		}
	}); err != nil {
		return err
	}
	if notify, err := exec.LookPath("notify-send"); err == nil {
		command := exec.Command(notify, "--app-name=Ryoport", "--icon=dev.ryoku.ryoport", agent+" needs you in "+name, "--", what)
		if command.Start() == nil {
			go command.Wait()
		}
	}
	return nil
}

package control

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestControlGoesRound(t *testing.T) {
	file, now := filepath.Join(t.TempDir(), "vm.control.json"), time.Now()
	change := func(f func(*State)) State {
		t.Helper()
		s, err := Change(file, 7, now, f)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	for range 3 {
		change(func(s *State) { s.Did("Codex", "Typed", now) })
	}
	if s := Read(file, 7, now); s.Holder != Agent || s.Agent != "Codex" || len(s.Steps) != 1 || s.Steps[0].Count != 3 {
		t.Fatalf("after typing: %+v", s)
	}
	change(func(s *State) { s.Take(now) })
	change(func(s *State) {
		if s.Did("Codex", "Typed", now) {
			t.Error("an agent may act while the person has control")
		}
	})
	if s := Read(file, 7, now.Add(24*time.Hour)); s.Holder != Person || s.Refused.IsZero() {
		t.Fatalf("the person lost control: %+v", s)
	}
	change(func(s *State) { s.GiveBack(now) })
	if s := Read(file, 7, now); s.Holder != Agent || !s.Refused.IsZero() {
		t.Fatalf("not given back: %+v", s)
	}
	if s := Read(file, 7, now.Add(time.Hour)); s.Holder != Nobody {
		t.Fatalf("an agent that left still has it: %+v", s)
	}
	if s := Read(file, 8, now); s.Holder != Nobody {
		t.Fatalf("a new run inherited its driver: %+v", s)
	}
}

func TestActNeverRepeatsWhatIsTyped(t *testing.T) {
	for line, want := range map[string]string{
		"sendkey h": "Typed", "sendkey shift-h": "Typed", "sendkey shift-minus": "Typed", "sendkey spc": "Typed", "sendkey 7": "Typed",
		"sendkey ret": "Pressed Return", "sendkey meta_l-ret 200": "Pressed Super+Return", "sendkey ctrl-alt-f2": "Pressed Ctrl+Alt+F2",
		"sendkey f12": "Pressed F12", "system_reset": "Restarted it", "ryoport click .5 .5 left": "Clicked", "device_del x": "Changed its hardware",
	} {
		if what, acts := Act(line); what != want || !acts {
			t.Errorf("Act(%q) = %q, %v; want %q", line, what, acts, want)
		}
	}
	for _, line := range []string{"", "info status", `screendump "/x"`, "help"} {
		if _, acts := Act(line); acts {
			t.Errorf("Act(%q) counts as doing something", line)
		}
	}
}

func TestCaller(t *testing.T) {
	proc := t.TempDir()
	add := func(pid, parent int, env string, args ...string) {
		dir := filepath.Join(proc, strconv.Itoa(pid))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for name, data := range map[string]string{
			"cmdline": strings.Join(args, "\x00") + "\x00", "environ": env,
			"stat": strconv.Itoa(pid) + " (a ) b) S " + strconv.Itoa(parent) + " 1 1",
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	add(10, 1, "", "/usr/bin/kitty")
	add(11, 10, "", "fish")
	add(12, 11, "", "socat", "-")
	add(20, 10, "", "/home/x/.local/bin/claude", "--verbose")
	add(21, 20, "", "bash", "-c", "x")
	add(22, 21, "", "socat", "-")
	add(30, 11, "", "node", "/opt/codex/bin/codex.js")
	add(31, 30, "", "ryovm", "ssh", "box")
	add(40, 1, "A=b\x00CLAUDECODE=1\x00", "socat", "-")
	add(50, 21, "", "/usr/bin/ryoport", "--page", "machines")
	add(51, 21, "", "/usr/bin/ryoport", "mcp")
	add(55, 1, "", "/usr/bin/ryoport", "mcp")
	add(60, 11, "", "vim", "codex")
	add(70, 1, "RYOPORT_AGENT=Robbie\x00", "sh")
	for pid, want := range map[int]string{12: "", 22: "Claude Code", 31: "Codex", 40: "Claude Code", 50: "", 51: "Claude Code", 55: "An agent", 60: "", 70: "Robbie", 99: ""} {
		if got := callerIn(proc, pid); got != want {
			t.Errorf("process %d works for %q, want %q", pid, got, want)
		}
	}
}

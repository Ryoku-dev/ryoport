package control

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// agents are the programs that act for a person, by the name they run under.
var agents = map[string]string{
	"claude": "Claude Code", "claude-code": "Claude Code", "codex": "Codex", "omp": "Oh My Pi", "pi": "Pi",
	"opencode": "OpenCode", "gemini": "Gemini CLI", "cursor-agent": "Cursor", "goose": "Goose", "aider": "Aider",
	"amp": "Amp", "crush": "Crush", "copilot": "Copilot", "droid": "Droid", "qwen": "Qwen Code",
}

// marks are what agents set for the commands they run. It finds a command
// that has left its agent's process tree.
var marks = []struct{ key, name string }{
	{"CLAUDECODE", "Claude Code"}, {"CODEX_SANDBOX", "Codex"}, {"CODEX_THREAD_ID", "Codex"}, {"GEMINI_CLI", "Gemini CLI"},
	{"OPENCODE", "OpenCode"}, {"CURSOR_AGENT", "Cursor"}, {"OMPCODE", "Oh My Pi"}, {"PI_CODING_AGENT", "Pi"},
}

// runners start a program that is their first argument.
var runners = []string{"node", "bun", "deno", "python", "python3"}

// Caller names the agent a process works for, and is empty for a person's.
func Caller(pid int) string { return callerIn("/proc", pid) }

func callerIn(proc string, pid int) string {
	unknown := ""
	for p, hops := pid, 0; p > 1 && hops < 64; hops++ {
		dir := filepath.Join(proc, strconv.Itoa(p))
		line, err := os.ReadFile(filepath.Join(dir, "cmdline"))
		if err != nil {
			break
		}
		args := strings.Split(strings.TrimRight(string(line), "\x00"), "\x00")
		if name := agentOf(args); name != "" {
			return name
		}
		if base(args[0]) == "ryoport" && len(args) == 2 && args[1] == "mcp" {
			unknown = "An agent" // only agents speak that
		}
		if isWindow(args) {
			return "" // the person's own click, whoever opened the window
		}
		p = parentOf(dir)
	}
	if name := markedIn(filepath.Join(proc, strconv.Itoa(pid), "environ")); name != "" {
		return name
	}
	return unknown
}

// Self names the agent this process works for.
func Self() string { return Caller(os.Getpid()) }

func agentOf(args []string) string {
	name := base(args[0])
	if slices.Contains(runners, name) && len(args) > 1 {
		name = base(args[1])
	}
	return agents[name]
}

func base(path string) string {
	name := filepath.Base(path)
	for _, end := range []string{".js", ".mjs", ".cjs", ".py", ".exe"} {
		name = strings.TrimSuffix(name, end)
	}
	return name
}

// isWindow reports Ryoport's own window: run without a verb.
func isWindow(args []string) bool {
	return base(args[0]) == "ryoport" && (len(args) == 1 || args[1] == "" || strings.HasPrefix(args[1], "--"))
}

func parentOf(dir string) int {
	stat, err := os.ReadFile(filepath.Join(dir, "stat"))
	if err != nil {
		return 0
	}
	// the name in brackets can hold anything, also a bracket
	fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	if len(fields) < 2 {
		return 0
	}
	parent, _ := strconv.Atoi(fields[1])
	return parent
}

func markedIn(environ string) string {
	data, err := os.ReadFile(environ)
	if err != nil {
		return ""
	}
	set := make(map[string]string)
	for entry := range strings.SplitSeq(string(data), "\x00") {
		key, value, _ := strings.Cut(entry, "=")
		set[key] = value
	}
	// for an agent this list does not know
	if name := set["RYOPORT_AGENT"]; name != "" {
		return name
	}
	for _, mark := range marks {
		if set[mark.key] != "" {
			return mark.name
		}
	}
	if set["AI_AGENT"] != "" {
		return "An agent"
	}
	return ""
}

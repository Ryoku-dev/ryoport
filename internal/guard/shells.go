package guard

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/control"
)

// shellEvery is how often the guard looks for SSH connections agents opened
// without asking Ryoport for the way in.
const shellEvery = 3 * time.Second

func (g *guard) watchShells(ctx context.Context) {
	known, open := map[string]string{}, false
	for tick := time.NewTicker(shellEvery); ; {
		select {
		case <-ctx.Done():
			tick.Stop()
			return
		case <-tick.C:
		}
		port := sshPort(g.Ports)
		if port == 0 {
			continue
		}
		now, seen, agent, fresh := time.Now(), map[string]string{}, "", false
		for _, inode := range clientsOf("/proc/net", port) {
			who, ok := known[inode]
			if !ok {
				who = ownerOf("/proc", inode)
				fresh = fresh || who != ""
			}
			seen[inode] = who
			if who != "" {
				agent = who
			}
		}
		known = seen
		if agent == "" && !open {
			continue
		}
		open = agent != ""
		_, _ = control.Change(g.State, g.pid, now, func(s *control.State) {
			s.Shell = open
			switch {
			case !open || s.Holder == control.Person:
			case fresh:
				s.Did(agent, "Used its shell", now)
			default:
				s.Last = now
			}
		})
	}
}

func sshPort(ports string) int {
	data, err := os.ReadFile(ports)
	if err != nil {
		return 0
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if value, ok := strings.CutPrefix(line, "ssh,"); ok {
			port, _ := strconv.Atoi(strings.TrimSpace(value))
			return port
		}
	}
	return 0
}

// clientsOf are the open connections from here to that port of this computer.
func clientsOf(dir string, port int) []string {
	var inodes []string
	end := fmt.Sprintf(":%04X", port)
	for _, name := range []string{"tcp", "tcp6"} {
		file, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		for lines := bufio.NewScanner(file); lines.Scan(); {
			f := strings.Fields(lines.Text())
			// 01 is an open connection
			if len(f) > 9 && f[3] == "01" && strings.HasSuffix(f[2], end) {
				inodes = append(inodes, f[9])
			}
		}
		file.Close()
	}
	return inodes
}

// ownerOf is the agent whose process has that socket open.
func ownerOf(proc, inode string) string {
	open, _ := filepath.Glob(filepath.Join(proc, "[0-9]*", "fd", "*"))
	for _, fd := range open {
		if to, err := os.Readlink(fd); err == nil && to == "socket:["+inode+"]" {
			pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(filepath.Dir(fd))))
			return control.Caller(pid)
		}
	}
	return ""
}

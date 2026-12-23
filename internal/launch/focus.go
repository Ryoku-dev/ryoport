package launch

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
)

// sessions are the handle each compositor leaves in the environment, and
// Ryoku's own command for talking to it.
var sessions = [...]struct{ handle, command string }{
	{"NIRI_SOCKET", "ryoku-wm-niri"},
	{"HYPRLAND_INSTANCE_SIGNATURE", "ryoku-wm-hyprland"},
	{"UMBRIEL_SOCKET", "ryoku-wm-umbriel"},
}

// FocusProcess brings the window of a process to the front.
func FocusProcess(pid int) error {
	for _, s := range sessions {
		if os.Getenv(s.handle) == "" {
			continue
		}
		out, err := exec.Command(s.command, "state").Output()
		if err != nil {
			continue
		}
		if id := windowOf(out, pid); id != "" {
			return exec.Command(s.command, "act", "window.focus", id).Run()
		}
	}
	return errors.New("its window could not be found")
}

func windowOf(state []byte, pid int) string {
	var got struct {
		Windows []struct {
			ID  string `json:"id"`
			Pid int    `json:"pid"`
		} `json:"windows"`
	}
	if json.Unmarshal(state, &got) != nil || pid <= 0 {
		return ""
	}
	for _, w := range got.Windows {
		if w.Pid == pid {
			return w.ID
		}
	}
	return ""
}

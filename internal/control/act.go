package control

import "strings"

// reads are the monitor's commands that change nothing.
var reads = []string{"info", "help", "?", "screendump", "print", "p", "x", "xp", "sync-profile"}

var keyNames = map[string]string{
	"ret": "Return", "kp_enter": "Enter", "esc": "Escape", "tab": "Tab", "spc": "Space", "backspace": "Backspace", "delete": "Delete",
	"up": "Up", "down": "Down", "left": "Left", "right": "Right", "home": "Home", "end": "End", "pgup": "Page Up", "pgdn": "Page Down",
	"meta_l": "Super", "meta_r": "Super", "ctrl": "Ctrl", "ctrl_r": "Ctrl", "alt": "Alt", "alt_r": "Alt Gr", "shift": "Shift", "shift_r": "Shift",
	"insert": "Insert", "print": "Print", "menu": "Menu",
}

// Typed is a character on the keyboard, whichever it was.
const Typed = "Typed"

// Act says in words what a line to a machine's monitor does, and whether it
// does anything to the machine. What is typed is never repeated: it can be a
// password.
func Act(line string) (what string, acts bool) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return "", false
	}
	for _, read := range reads {
		if fields[0] == read {
			return "", false
		}
	}
	switch fields[0] {
	case "sendkey":
		if len(fields) > 1 {
			return keys(fields[1]), true
		}
	case "mouse_move", "mouse_set":
		return "Moved the pointer", true
	case "mouse_button":
		return "Clicked", true
	case Verb:
		if len(fields) > 1 {
			return pointed[fields[1]], true
		}
	case "system_reset":
		return "Restarted it", true
	case "system_powerdown", "quit", "q":
		return "Shut it down", true
	case "stop":
		return "Paused it", true
	case "cont", "c":
		return "Let it run on", true
	case "savevm":
		return "Took a snapshot", true
	case "loadvm":
		return "Went back to a snapshot", true
	}
	return "Changed its hardware", true
}

// Verb starts the lines the guard answers itself, which QEMU's own monitor
// has no command for.
const Verb = "ryoport"

var pointed = map[string]string{"move": "Moved the pointer", "click": "Clicked", "drag": "Dragged", "scroll": "Scrolled"}

func keys(combo string) string {
	parts := strings.Split(combo, "-")
	last := parts[len(parts)-1]
	named := keyNames[last] != "" || len(last) > 1 && last[0] == 'f' && strings.Trim(last[1:], "0123456789") == ""
	if len(parts) == 1 && !named || len(parts) == 2 && parts[0] == "shift" && !named || last == "spc" && len(parts) == 1 {
		return Typed
	}
	for i, part := range parts {
		if name := keyNames[part]; name != "" {
			parts[i] = name
		} else {
			parts[i] = strings.ToUpper(part)
		}
	}
	return "Pressed " + strings.Join(parts, "+")
}

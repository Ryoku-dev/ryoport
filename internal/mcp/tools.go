package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/vm"
)

// arguments are every argument a tool here takes.
type arguments struct {
	Machine  string   `json:"machine"`
	Keys     []string `json:"keys"`
	Text     string   `json:"text"`
	Action   string   `json:"action"`
	X        int      `json:"x"`
	Y        int      `json:"y"`
	ToX      int      `json:"to_x"`
	ToY      int      `json:"to_y"`
	Button   string   `json:"button"`
	Times    int      `json:"times"`
	Command  string   `json:"command"`
	Seconds  int      `json:"seconds"`
	Snapshot string   `json:"snapshot"`
}

type tool struct {
	name, title, says string
	// takes are its arguments, the needed ones first.
	takes  []string
	needed int
	looks  bool
	do     func(context.Context, *server, arguments) ([]any, error)
}

var schemas = map[string]map[string]any{
	"machine":  {"type": "string", "description": "The machine's name, from list_machines"},
	"keys":     {"type": "array", "items": map[string]any{"type": "string"}, "description": "Pressed one after the other, like \"ctrl+alt+f2\", \"super+return\", \"esc\", \"f5\", \"a\""},
	"text":     {"type": "string", "description": "Characters of a US keyboard. A line break presses Return"},
	"action":   {"type": "string", "enum": []string{"move", "click", "drag", "scroll"}},
	"x":        {"type": "integer", "description": "In pixels of the last picture of its screen"},
	"y":        {"type": "integer"},
	"to_x":     {"type": "integer", "description": "Where a drag ends"},
	"to_y":     {"type": "integer"},
	"button":   {"type": "string", "enum": []string{"left", "right", "middle"}},
	"times":    {"type": "integer", "description": "2 for a double click. For scroll, the notches: more than 0 is down, less is up"},
	"command":  {"type": "string", "description": "A shell command"},
	"seconds":  {"type": "integer", "description": "How long to wait at most"},
	"snapshot": {"type": "string", "description": "The snapshot's name"},
}

func (t tool) schema() map[string]any {
	properties := make(map[string]any, len(t.takes))
	for _, name := range t.takes {
		properties[name] = schemas[name]
	}
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if t.needed > 0 {
		schema["required"] = t.takes[:t.needed]
	}
	return schema
}

func text(format string, values ...any) []any {
	return []any{map[string]any{"type": "text", "text": fmt.Sprintf(format, values...)}}
}

var tools []tool

func init() {
	tools = []tool{
		{name: "list_machines", title: "List machines", looks: true, says: "Every virtual machine on this computer, whether it runs, and who drives it.", do: list},
		{name: "start_machine", title: "Start a machine", says: "Starts a machine without a window. The person can watch its screen in Ryoport.", takes: []string{"machine"}, needed: 1, do: start},
		{name: "stop_machine", title: "Shut a machine down", says: "Asks the system in the machine to shut down.", takes: []string{"machine"}, needed: 1, do: stop},
		{name: "look", title: "Look at the screen", looks: true, says: "A picture of the machine's screen now, and who has control.", takes: []string{"machine"}, needed: 1, do: look},
		{name: "press_keys", title: "Press keys", says: "Presses key combinations on the machine's keyboard.", takes: []string{"machine", "keys"}, needed: 2, do: press},
		{name: "type_text", title: "Type text", says: "Types on the machine's keyboard. For long text or other scripts use run_command.", takes: []string{"machine", "text"}, needed: 2, do: write},
		{name: "pointer", title: "Use the pointer", says: "Moves, clicks, drags or scrolls at a place on the screen.", takes: []string{"machine", "action", "x", "y", "to_x", "to_y", "button", "times"}, needed: 4, do: point},
		{name: "run_command", title: "Run a command", says: "Runs a command in the machine over SSH and returns what it said and its exit code. It waits 2 minutes unless seconds says otherwise.", takes: []string{"machine", "command", "seconds"}, needed: 2, do: run},
		{name: "take_snapshot", title: "Take a snapshot", says: "Keeps the machine's disk as it is now, to go back to. A running machine is switched off for about a minute.", takes: []string{"machine", "snapshot"}, needed: 2, do: keep},
		{name: "wait_for_control", title: "Wait for control", looks: true, says: "Waits until the person gives control back. It waits 50 seconds unless seconds says otherwise. Call it again when they still have it.", takes: []string{"machine", "seconds"}, needed: 1, do: wait},
		{name: "ask_person", title: "Ask the person to step in", says: "Asks the person to do something in the machine that only they can, such as enter a password. Then use wait_for_control: they take control and give it back.", takes: []string{"machine", "text"}, needed: 2, do: ask},
	}
}

func (s *server) call(ctx context.Context, raw json.RawMessage) (any, *problem) {
	var params struct {
		Name      string
		Arguments json.RawMessage
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, &problem{Code: -32602, Message: err.Error()}
	}
	at := slices.IndexFunc(tools, func(t tool) bool { return t.name == params.Name })
	if at < 0 {
		return nil, &problem{Code: -32602, Message: "there is no tool " + params.Name}
	}
	content, err := s.use(ctx, tools[at], params.Arguments)
	if err != nil {
		return complete(map[string]any{"content": text("%v", err), "isError": true}), nil
	}
	return complete(map[string]any{"content": content}), nil
}

func (s *server) use(ctx context.Context, t tool, raw json.RawMessage) ([]any, error) {
	var given map[string]json.RawMessage
	var a arguments
	if len(raw) > 0 {
		if err := errors.Join(json.Unmarshal(raw, &given), json.Unmarshal(raw, &a)); err != nil {
			return nil, fmt.Errorf("the arguments of %s do not fit: %w", t.name, err)
		}
	}
	for _, name := range t.takes[:t.needed] {
		if _, ok := given[name]; !ok {
			return nil, fmt.Errorf("%s needs %s", t.name, strings.Join(t.takes[:t.needed], ", "))
		}
	}
	return t.do(ctx, s, a)
}

// whose says who has control, for the agent that asks.
func whose(state control.State, agent string) string {
	switch {
	case state.Holder == control.Person:
		return "The person has control. You can look, and nothing else"
	case state.Holder == control.Agent && state.Agent != agent:
		return state.Agent + " drives it too"
	case state.Holder == control.Agent:
		return "You have control"
	}
	return "Nobody drives it. You do from your first act"
}

func list(ctx context.Context, s *server, _ arguments) ([]any, error) {
	machines, err := s.machines.List(ctx)
	if err != nil {
		return nil, err
	}
	type row struct {
		Name    string `json:"name"`
		System  string `json:"system,omitempty"`
		Running bool   `json:"running"`
		SSH     bool   `json:"ssh"`
		Control string `json:"control,omitempty"`
	}
	rows := make([]row, len(machines))
	for i, m := range machines {
		rows[i] = row{Name: m.Name, System: m.OS, Running: m.Running, SSH: m.SSH != ""}
		if m.Running {
			if state, err := s.machines.Control(m.Name); err == nil {
				rows[i].Control = whose(state, s.agent)
			}
		}
	}
	data, err := json.Marshal(rows)
	return text("%s", data), err
}

func start(ctx context.Context, s *server, a arguments) ([]any, error) {
	if err := s.machines.Launch(ctx, a.Machine, vm.DisplayHeadless, false); err != nil {
		return nil, err
	}
	if err := s.machines.Allow(a.Machine, s.agent, "Started it"); err != nil {
		return nil, err
	}
	return text("%s runs. It takes a moment before its screen shows its system.", a.Machine), nil
}

func stop(ctx context.Context, s *server, a arguments) ([]any, error) {
	if err := s.machines.Allow(a.Machine, s.agent, "Shut it down"); err != nil {
		return nil, err
	}
	if err := s.machines.ShutDown(ctx, a.Machine, time.Minute); err != nil {
		return nil, err
	}
	return text("%s is off.", a.Machine), nil
}

func look(ctx context.Context, s *server, a arguments) ([]any, error) {
	picture, width, height, err := s.machines.Picture(ctx, a.Machine)
	if err != nil {
		return nil, err
	}
	state, err := s.machines.Control(a.Machine)
	if err != nil {
		return nil, err
	}
	return append([]any{map[string]any{"type": "image", "data": base64.StdEncoding.EncodeToString(picture), "mimeType": "image/png"}},
		text("%s, %d by %d pixels. %s.", a.Machine, width, height, whose(state, s.agent))...), nil
}

func press(ctx context.Context, s *server, a arguments) ([]any, error) {
	if len(a.Keys) == 0 {
		return nil, errors.New("press_keys needs at least one key")
	}
	return text("Done."), s.machines.Press(ctx, a.Machine, a.Keys...)
}

func write(ctx context.Context, s *server, a arguments) ([]any, error) {
	return text("Done."), s.machines.Type(ctx, a.Machine, a.Text)
}

func point(ctx context.Context, s *server, a arguments) ([]any, error) {
	places := []int{a.X, a.Y}
	if a.Action == "drag" {
		places = append(places, a.ToX, a.ToY)
	}
	if a.Action == "scroll" && a.Times == 0 {
		a.Times = 3
	}
	return text("Done."), s.machines.Pointer(ctx, a.Machine, a.Action, places, a.Button, a.Times)
}

func run(ctx context.Context, s *server, a arguments) ([]any, error) {
	if err := s.machines.Allow(a.Machine, s.agent, vm.Ran(a.Command)); err != nil {
		return nil, err
	}
	most := 2 * time.Minute
	if a.Seconds > 0 {
		most = time.Duration(min(a.Seconds, 3600)) * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, most)
	defer cancel()
	output, code, err := s.machines.Run(ctx, a.Machine, a.Command)
	if err != nil {
		if output != "" {
			err = fmt.Errorf("%w. It had said:\n%s", err, output)
		}
		return nil, err
	}
	return text("Exit code %d\n%s", code, output), nil
}

func keep(ctx context.Context, s *server, a arguments) ([]any, error) {
	if err := s.machines.Allow(a.Machine, s.agent, "Took a snapshot"); err != nil {
		return nil, err
	}
	err := s.machines.WhileOff(ctx, a.Machine, false, time.Minute, func() error { return s.machines.CreateSnapshot(ctx, a.Machine, a.Snapshot) })
	return text("Kept as %s.", a.Snapshot), err
}

func wait(ctx context.Context, s *server, a arguments) ([]any, error) {
	most := 50 * time.Second
	if a.Seconds > 0 {
		most = time.Duration(min(a.Seconds, 3600)) * time.Second
	}
	if err := s.machines.WaitForControl(ctx, a.Machine, most); err != nil {
		return nil, err
	}
	return text("You may go on. Look at the screen first: it may have changed."), nil
}

func ask(_ context.Context, s *server, a arguments) ([]any, error) {
	return text("The person was asked. Call wait_for_control: it returns once they took over and gave it back."), s.machines.AskPerson(a.Machine, s.agent, a.Text)
}

package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/vm"
)

type reply struct {
	ID     json.RawMessage
	Result map[string]any
	Error  *problem
}

// client speaks to a server with one running machine called box, which is
// this test's own process.
func client(t *testing.T) (*vm.Manager, func(string) reply, func(string)) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "box"), 0o700); err != nil {
		t.Fatal(err)
	}
	for file, words := range map[string]string{"box.conf": "guest_os=\"linux\"\ndisk_img=\"box/disk.qcow2\"\n", "box/disk.qcow2": "", "box/box.pid": fmt.Sprint(os.Getpid())} {
		if err := os.WriteFile(filepath.Join(root, file), []byte(words), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	machines := &vm.Manager{Root: root}
	in, write := io.Pipe()
	read, out := io.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- Serve(context.Background(), in, out, machines, "Codex"); out.Close() }()
	lines := bufio.NewScanner(read)
	lines.Buffer(nil, 1<<20)
	t.Cleanup(func() {
		write.Close()
		go io.Copy(io.Discard, read)
		if err := <-ended; err != nil {
			t.Error(err)
		}
	})
	send := func(line string) { fmt.Fprintln(write, line) }
	return machines, func(line string) reply {
		t.Helper()
		send(line)
		if !lines.Scan() {
			t.Fatal("no answer")
		}
		var r reply
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}, send
}

func said(r reply) (string, bool) {
	content, _ := r.Result["content"].([]any)
	words := ""
	for _, part := range content {
		words += fmt.Sprint(part.(map[string]any)["text"])
	}
	failed, _ := r.Result["isError"].(bool)
	return words, failed
}

func TestBothProtocolsAreSpoken(t *testing.T) {
	_, ask, send := client(t)
	old := ask(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`)
	if old.Result["protocolVersion"] != "2025-06-18" || old.Result["serverInfo"] == nil {
		t.Fatalf("initialize: %+v", old)
	}
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	found := ask(`{"jsonrpc":"2.0","id":"a","method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`)
	if string(found.ID) != `"a"` || !slices.Contains(found.Result["supportedVersions"].([]any), any(modern)) || found.Result["resultType"] != "complete" {
		t.Fatalf("server/discover: %+v", found)
	}
	if r := ask(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2031-01-01"}}}`); r.Error == nil || r.Error.Code != -32022 {
		t.Fatalf("a version nobody knows: %+v", r)
	}
	if r := ask(`{"jsonrpc":"2.0","id":3,"method":"resources/list"}`); r.Error == nil || r.Error.Code != -32601 {
		t.Fatalf("a method nobody knows: %+v", r)
	}
	if r := ask(`{nonsense`); r.Error == nil || r.Error.Code != -32700 || string(r.ID) != "null" {
		t.Fatalf("nonsense: %+v", r)
	}
	for _, shown := range ask(`{"jsonrpc":"2.0","id":4,"method":"tools/list"}`).Result["tools"].([]any) {
		tool := shown.(map[string]any)
		schema := tool["inputSchema"].(map[string]any)
		for name, property := range schema["properties"].(map[string]any) {
			if property == nil {
				t.Errorf("%s: %s has no schema", tool["name"], name)
			}
		}
		if schema["type"] != "object" || tool["description"] == "" {
			t.Errorf("%v", tool)
		}
	}
}

func TestAnAgentWaitsWhileThePersonHasControl(t *testing.T) {
	machines, ask, send := client(t)
	call := func(id int, name, arguments string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, id, name, arguments)
	}
	if words, failed := said(ask(call(1, "press_keys", `{"machine":"box"}`))); !failed || !strings.Contains(words, "keys") {
		t.Errorf("without keys: %q", words)
	}
	if r := ask(call(2, "fly", `{}`)); r.Error == nil {
		t.Errorf("a tool nobody has: %+v", r)
	}
	if words, failed := said(ask(call(3, "ask_person", `{"machine":"box","text":"Enter  the disk password"}`))); failed {
		t.Error(words)
	}
	if state, _ := machines.Control("box"); state.Agent != "Codex" || state.Ask != "Enter the disk password" {
		t.Errorf("%+v", state)
	}
	if words, failed := said(ask(call(11, "wait_for_control", `{"machine":"box","seconds":1}`))); !failed || !strings.Contains(words, "not taken control") {
		t.Errorf("it went on before the person came: %q", words)
	}
	take := func(change func(*control.State)) {
		if _, err := machines.ChangeControl("box", change); err != nil {
			t.Fatal(err)
		}
	}
	take(func(s *control.State) { s.Take(time.Now()) })
	for _, act := range []string{call(4, "run_command", `{"machine":"box","command":"ls"}`), call(5, "stop_machine", `{"machine":"box"}`), call(6, "take_snapshot", `{"machine":"box","snapshot":"x"}`)} {
		if words, failed := said(ask(act)); !failed || !strings.Contains(words, "has control") {
			t.Errorf("done while the person has control: %q", words)
		}
	}
	if words, _ := said(ask(call(7, "list_machines", `{}`))); !strings.Contains(words, "The person has control") {
		t.Error(words)
	}
	// a wait can be left, and does not hold up the rest
	send(call(8, "wait_for_control", `{"machine":"box","seconds":60}`))
	if r := ask(`{"jsonrpc":"2.0","id":9,"method":"ping"}`); string(r.ID) != "9" {
		t.Errorf("held up: %+v", r)
	}
	send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":8}}`)
	time.AfterFunc(200*time.Millisecond, func() { take(func(s *control.State) { s.GiveBack(time.Now()) }) })
	if r := ask(call(10, "wait_for_control", `{"machine":"box"}`)); string(r.ID) != "10" {
		t.Errorf("a cancelled call was answered: %+v", r)
	} else if words, failed := said(r); failed {
		t.Error(words)
	}
}

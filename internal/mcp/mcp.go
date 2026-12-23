// Package mcp lets agents drive machines through Ryoport over the Model
// Context Protocol: one JSON message a line on stdin and stdout. It answers
// the stateless protocol of 2026-07-28 and the handshake of the ones before.
package mcp

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"slices"
	"sync"

	"github.com/ryoku-dev/ryoport/internal/version"
	"github.com/ryoku-dev/ryoport/internal/vm"
)

const modern = "2026-07-28"

var legacy = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

type request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type problem struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type server struct {
	machines *vm.Manager
	// agent is who the process tree says is calling.
	agent string

	mu  sync.Mutex
	out *json.Encoder
	// running are the calls a client can still cancel.
	running map[string]context.CancelFunc
}

// Serve answers one agent until its end of the line closes.
func Serve(ctx context.Context, in io.Reader, out io.Writer, machines *vm.Manager, agent string) error {
	s := &server{machines: machines, agent: cmp.Or(agent, "An agent"), out: json.NewEncoder(out), running: make(map[string]context.CancelFunc)}
	s.out.SetEscapeHTML(false)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var calls sync.WaitGroup
	defer calls.Wait()
	lines := bufio.NewScanner(in)
	lines.Buffer(nil, 8<<20)
	for lines.Scan() {
		var r request
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
			s.reply(json.RawMessage("null"), nil, &problem{Code: -32700, Message: "this is not JSON"})
			continue
		}
		if len(r.ID) == 0 {
			s.note(r)
			continue
		}
		if r.Method != "tools/call" {
			result, failed := s.answer(r)
			s.reply(r.ID, result, failed)
			continue
		}
		// one that waits for the person must not hold up the rest
		callCtx, done := context.WithCancel(ctx)
		s.mu.Lock()
		s.running[string(r.ID)] = done
		s.mu.Unlock()
		calls.Go(func() {
			result, failed := s.call(callCtx, r.Params)
			s.mu.Lock()
			delete(s.running, string(r.ID))
			s.mu.Unlock()
			if callCtx.Err() == nil {
				s.reply(r.ID, result, failed)
			}
			done()
		})
	}
	cancel()
	return lines.Err()
}

func (s *server) reply(id json.RawMessage, result any, failed *problem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	message := map[string]any{"jsonrpc": "2.0", "id": id}
	if failed != nil {
		message["error"] = failed
	} else {
		message["result"] = result
	}
	_ = s.out.Encode(message)
}

func (s *server) note(r request) {
	if r.Method != "notifications/cancelled" {
		return
	}
	var params struct{ RequestID json.RawMessage }
	if json.Unmarshal(r.Params, &params) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if stop := s.running[string(params.RequestID)]; stop != nil {
		stop()
	}
}

var about = map[string]any{"name": "ryoport", "title": "Ryoport", "version": version.Version}

const instructions = "Ryoport runs the virtual machines on this computer. Drive them only with these tools, never through QEMU's sockets or a raw ssh: " +
	"the person watches what you do and can take control at any moment. Look at the screen before you act and after. " +
	"When a tool says the person has control, call wait_for_control, then look again: they may have changed things. " +
	"When only a person can go on, such as at a password or a choice, call ask_person."

func (s *server) answer(r request) (any, *problem) {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
		Meta            struct {
			Version string `json:"io.modelcontextprotocol/protocolVersion"`
		} `json:"_meta"`
	}
	_ = json.Unmarshal(r.Params, &params)
	if asked := params.Meta.Version; asked != "" && asked != modern && !slices.Contains(legacy, asked) {
		return nil, unsupported(asked)
	}
	capabilities := map[string]any{"tools": map[string]any{}}
	switch r.Method {
	case "initialize":
		speak := legacy[0]
		if slices.Contains(legacy, params.ProtocolVersion) {
			speak = params.ProtocolVersion
		}
		return map[string]any{"protocolVersion": speak, "capabilities": capabilities, "serverInfo": about, "instructions": instructions}, nil
	case "server/discover":
		return listed(map[string]any{"supportedVersions": []string{modern}, "capabilities": capabilities, "instructions": instructions}), nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		shown := make([]map[string]any, len(tools))
		for i, t := range tools {
			shown[i] = map[string]any{"name": t.name, "title": t.title, "description": t.says, "inputSchema": t.schema(), "annotations": map[string]any{"readOnlyHint": t.looks}}
		}
		return listed(map[string]any{"tools": shown}), nil
	}
	return nil, &problem{Code: -32601, Message: "there is no method " + r.Method}
}

func unsupported(asked string) *problem {
	return &problem{Code: -32022, Message: "Unsupported protocol version", Data: map[string]any{"supported": []string{modern}, "requested": asked}}
}

// complete marks a result the way the stateless protocol wants it. The ones
// before leave alone what they do not know.
func complete(result map[string]any) map[string]any {
	result["resultType"] = "complete"
	result["_meta"] = map[string]any{"io.modelcontextprotocol/serverInfo": about}
	return result
}

func listed(result map[string]any) map[string]any {
	result["ttlMs"], result["cacheScope"] = 3_600_000, "public"
	return complete(result)
}

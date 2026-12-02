package docker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Event is one container event. Only the name and the action are kept:
// the engine's attributes carry every label, which can hold secrets.
type Event struct {
	Action string
	ID     string
	Name   string
	Time   time.Time
}

// Changes reports whether the event can change what the container list
// shows. Health checks run as exec sessions, so exec, attach and resize
// events arrive every few seconds and change nothing.
func (e Event) Changes() bool {
	action, _, _ := strings.Cut(e.Action, ":")
	switch strings.TrimSpace(action) {
	case "create", "start", "restart", "stop", "die", "kill", "pause", "unpause",
		"destroy", "remove", "rename", "oom", "health_status", "update", "died", "cleanup", "init":
		return true
	}
	return false
}

// EventStream is an open /events request. Close it to stop listening.
type EventStream struct {
	response *http.Response
	decoder  *json.Decoder
	cancel   context.CancelFunc
}

// Events opens the engine's event stream filtered to containers. It returns
// once the engine has answered, so a caller can read the list afterwards
// without missing a change in between.
func (c *Client) Events(ctx context.Context) (*EventStream, error) {
	filters, _ := json.Marshal(map[string][]string{"type": {"container"}})
	ctx, cancel := context.WithCancel(ctx)
	openCtx, openCancel := context.WithTimeout(ctx, requestTimeout)
	type opened struct {
		response *http.Response
		err      error
	}
	done := make(chan opened, 1)
	go func() {
		response, err := c.send(ctx, http.MethodGet, "/events", url.Values{"filters": {string(filters)}})
		done <- opened{response, err}
	}()
	var result opened
	select {
	case result = <-done:
		openCancel()
	case <-openCtx.Done():
		openCancel()
		cancel()
		result = <-done
		if result.err == nil {
			result.response.Body.Close()
		}
		return nil, openCtx.Err()
	}
	if result.err != nil {
		cancel()
		return nil, result.err
	}
	if err := checkStatus(result.response); err != nil {
		result.response.Body.Close()
		cancel()
		return nil, err
	}
	return &EventStream{response: result.response, decoder: json.NewDecoder(result.response.Body), cancel: cancel}, nil
}

// Next blocks until the next event, the stream ends or its context is done.
func (s *EventStream) Next() (Event, error) {
	type answer struct {
		Type   string
		Action string
		Status string
		ID     string `json:"id"`
		Actor  struct {
			ID         string
			Attributes map[string]string
		}
		Time     int64 `json:"time"`
		TimeNano int64 `json:"timeNano"`
	}
	for {
		var raw answer
		if err := s.decoder.Decode(&raw); err != nil {
			return Event{}, err
		}
		if raw.Type != "" && raw.Type != "container" {
			continue
		}
		event := Event{Action: raw.Action, ID: raw.Actor.ID, Name: raw.Actor.Attributes["name"]}
		if event.Action == "" {
			event.Action = raw.Status
		}
		if event.ID == "" {
			event.ID = raw.ID
		}
		switch {
		case raw.TimeNano > 0:
			event.Time = time.Unix(0, raw.TimeNano)
		case raw.Time > 0:
			event.Time = time.Unix(raw.Time, 0)
		}
		return event, nil
	}
}

func (s *EventStream) Close() error {
	s.cancel()
	return s.response.Body.Close()
}

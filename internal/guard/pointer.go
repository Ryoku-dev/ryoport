package guard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/unixsock"
)

// pointerLine is QEMU's machine protocol, which puts the pointer at a place on
// the screen. The other monitor can only push it about, and not even that on
// a machine whose pointer is a tablet.
type pointerLine struct {
	conn net.Conn
	in   *json.Decoder
}

var errNoPointer = errors.New("this machine started before Ryoport could move its pointer. Restart it once")

func dialPointer(socket string) (*pointerLine, error) {
	conn, err := unixsock.Dial(context.Background(), socket, time.Second)
	if err != nil {
		return nil, errNoPointer
	}
	l := &pointerLine{conn: conn, in: json.NewDecoder(conn)}
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	var hello struct{ QMP any }
	if err := l.in.Decode(&hello); err != nil {
		conn.Close()
		return nil, fmt.Errorf("the pointer does not answer: %w", err)
	}
	if err := l.do("qmp_capabilities", nil); err != nil {
		conn.Close()
		return nil, err
	}
	return l, nil
}

func (l *pointerLine) do(command string, arguments any) error {
	_ = l.conn.SetDeadline(time.Now().Add(2 * time.Second))
	ask := map[string]any{"execute": command}
	if arguments != nil {
		ask["arguments"] = arguments
	}
	if err := json.NewEncoder(l.conn).Encode(ask); err != nil {
		return err
	}
	for {
		var reply struct {
			Return any
			Error  *struct{ Desc string }
			Event  string
		}
		if err := l.in.Decode(&reply); err != nil {
			return err
		}
		if reply.Error != nil {
			return errors.New(reply.Error.Desc)
		}
		if reply.Event == "" {
			return nil
		}
	}
}

func (l *pointerLine) send(events ...any) error {
	return l.do("input-send-event", map[string]any{"events": events})
}

func at(x, y float64) []any {
	axis := func(name string, share float64) any {
		return map[string]any{"type": "abs", "data": map[string]any{"axis": name, "value": int(math.Round(max(0, min(1, share)) * 0x7fff))}}
	}
	return []any{axis("x", x), axis("y", y)}
}

func button(name string, down bool) any {
	return map[string]any{"type": "btn", "data": map[string]any{"button": name, "down": down}}
}

// tap is long enough for a desktop to see a press, and short enough for two of
// them to be a double click.
const tap = 40 * time.Millisecond

func (l *pointerLine) press(name string, times int) error {
	for i := range times {
		if i > 0 {
			time.Sleep(tap)
		}
		if err := l.send(button(name, true)); err != nil {
			return err
		}
		time.Sleep(tap)
		if err := l.send(button(name, false)); err != nil {
			return err
		}
	}
	return nil
}

// point does one line about the pointer. Places are shares of the screen:
//
//	move X Y | click X Y BUTTON TIMES | drag X Y X Y BUTTON | scroll X Y NOTCHES
func (g *guard) point(line string) error {
	fields := strings.Fields(line)
	n, words := make([]float64, 0, 4), []string{}
	for _, field := range fields[1:] {
		if value, err := strconv.ParseFloat(field, 64); err == nil && !math.IsNaN(value) {
			n = append(n, value)
		} else {
			words = append(words, field)
		}
	}
	name := "left"
	if len(words) > 0 {
		name = words[0]
	}
	if name != "left" && name != "right" && name != "middle" {
		return fmt.Errorf("a button is left, right or middle, not %q", name)
	}
	if len(n) < 2 {
		return errors.New("the pointer needs a place")
	}
	if g.qmp == nil {
		l, err := dialPointer(g.QMP)
		if err != nil {
			return err
		}
		g.qmp = l
	}
	err := g.qmp.act(fields[0], name, n)
	if err != nil {
		g.qmp.conn.Close()
		g.qmp = nil
	}
	return err
}

func (l *pointerLine) act(verb, name string, n []float64) error {
	if err := l.send(at(n[0], n[1])...); err != nil {
		return err
	}
	switch {
	case verb == "move":
		return nil
	case verb == "click":
		times := 1
		if len(n) > 2 {
			times = max(1, min(3, int(n[2])))
		}
		time.Sleep(tap)
		return l.press(name, times)
	case verb == "drag" && len(n) == 4:
		time.Sleep(tap)
		if err := l.send(button(name, true)); err != nil {
			return err
		}
		const steps = 12
		var err error
		for i := 1; i <= steps && err == nil; i++ {
			time.Sleep(tap / 2)
			share := float64(i) / steps
			err = l.send(at(n[0]+(n[2]-n[0])*share, n[1]+(n[3]-n[1])*share)...)
		}
		time.Sleep(tap)
		// a button must never stay down
		return errors.Join(err, l.send(button(name, false)))
	case verb == "scroll" && len(n) == 3:
		wheel := "wheel-down"
		if n[2] < 0 {
			wheel = "wheel-up"
		}
		return l.press(wheel, max(1, min(50, int(math.Abs(n[2])))))
	}
	return fmt.Errorf("the pointer cannot %q", verb)
}

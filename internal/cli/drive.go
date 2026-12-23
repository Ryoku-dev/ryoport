package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/mcp"
	"github.com/ryoku-dev/ryoport/internal/vm"
)

// touches is what a verb does to a machine that may be running, in the words
// the person reads, or empty when it only looks. What goes through the
// machine's monitor is not here: the guard sees that itself.
func touches(verb string, rest []string) string {
	if len(rest) == 0 {
		return ""
	}
	second := ""
	if len(rest) > 1 {
		second = rest[1]
	}
	switch verb {
	case "stop":
		return "Shut it down"
	case "ssh":
		return "Used its shell"
	case "run":
		return vm.Ran(strings.Join(rest[1:], " "))
	case "restore-seal":
		return "Went back to a snapshot"
	case "delete":
		return "Deleted it"
	case "snapshot":
		return map[string]string{"create": "Took a snapshot", "restore": "Went back to a snapshot", "delete": "Deleted a snapshot"}[second]
	}
	return ""
}

func driveCommand(ctx context.Context, manager *vm.Manager, agent, verb, name string, args []string, stdout, stderr io.Writer) int {
	var err error
	switch verb {
	case "screen":
		picture, width, height, shotErr := manager.Picture(ctx, name)
		if shotErr != nil {
			return fail(stderr, "", shotErr)
		}
		if len(args) == 0 {
			_, err = stdout.Write(picture)
			break
		}
		if err = os.WriteFile(args[0], picture, 0o600); err == nil {
			fmt.Fprintf(stdout, "%s (%d by %d)\n", args[0], width, height)
		}
	case "press":
		if len(args) == 0 {
			err = errors.New("press needs keys, like ctrl+alt+f2 or ret")
			break
		}
		err = manager.Press(ctx, name, args...)
	case "type":
		err = manager.Type(ctx, name, strings.Join(args, " "))
	case "pointer":
		err = pointerCommand(ctx, manager, name, args)
	case "run":
		if len(args) == 0 {
			err = errors.New("run needs a command")
			break
		}
		output, code, runErr := manager.Run(ctx, name, strings.Join(args, " "))
		fmt.Fprint(stdout, output)
		if runErr != nil {
			return fail(stderr, "", runErr)
		}
		return code
	case "control":
		return controlCommand(ctx, manager, agent, name, args, stdout, stderr)
	}
	if err != nil {
		return fail(stderr, "", err)
	}
	return 0
}

func pointerCommand(ctx context.Context, manager *vm.Manager, name string, args []string) error {
	if len(args) == 0 {
		return errors.New("pointer needs move X Y | click X Y [left|right|middle] [TIMES] | drag X Y X Y [BUTTON] | scroll X Y NOTCHES")
	}
	var numbers []int
	button := ""
	for _, arg := range args[1:] {
		if n, err := strconv.Atoi(arg); err == nil {
			numbers = append(numbers, n)
		} else {
			button = arg
		}
	}
	places, times := numbers, 0
	if (args[0] == "click" || args[0] == "scroll") && len(numbers) == 3 {
		places, times = numbers[:2], numbers[2]
	}
	return manager.Pointer(ctx, name, args[0], places, button, times)
}

func controlCommand(ctx context.Context, manager *vm.Manager, agent, name string, args []string, stdout, stderr io.Writer) int {
	action := "status"
	if len(args) > 0 {
		action = args[0]
	}
	mine := func(change func() error) error {
		if agent != "" {
			return errors.New("only the person at this computer takes control or gives it back. Use 'wait' or 'ask'")
		}
		return change()
	}
	var err error
	switch action {
	case "status":
		state, err := manager.Control(name)
		return encodeResult(stdout, stderr, state, err, "")
	case "take":
		err = mine(func() error {
			_, err := manager.ChangeControl(name, func(s *control.State) { s.Take(time.Now()) })
			return err
		})
	case "give":
		err = mine(func() error { return manager.GiveBack(name) })
	case "wait":
		most := 10 * time.Minute
		if len(args) > 1 {
			seconds, convErr := strconv.Atoi(args[1])
			if convErr != nil || seconds < 1 {
				return fail(stderr, "", errors.New("wait needs a number of seconds"))
			}
			most = time.Duration(seconds) * time.Second
		}
		err = manager.WaitForControl(ctx, name, most)
	case "ask":
		err = manager.AskPerson(name, agent, strings.Join(args[1:], " "))
	default:
		err = errors.New("control can be status, take, give, wait [SECONDS] or ask TEXT")
	}
	if err != nil {
		return fail(stderr, "", err)
	}
	return 0
}

func mainMCP(stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := mcp.Serve(ctx, stdin, stdout, vm.Guarded(), control.Self()); err != nil {
		return fail(stderr, "", err)
	}
	return 0
}

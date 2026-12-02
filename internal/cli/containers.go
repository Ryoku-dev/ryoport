package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/ryoku-dev/ryoport/internal/docker"
)

// mainContainers prints every container the engine knows as JSON, inspected,
// so scripts read the same facts the window shows.
func mainContainers(stdout, stderr io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	caps, client := docker.Detect(ctx)
	if client == nil {
		return fail(stderr, "ryoport", containerProblem(caps))
	}
	list, err := client.List(ctx)
	if err != nil {
		return fail(stderr, "ryoport", err)
	}
	out := make([]docker.Container, 0, len(list))
	for _, item := range list {
		detail, err := client.Inspect(ctx, item.Name)
		if docker.NotFound(err) {
			continue
		}
		if err != nil {
			return fail(stderr, "ryoport", err)
		}
		out = append(out, detail)
	}
	if err := writeJSON(stdout, out); err != nil {
		return fail(stderr, "ryoport", err)
	}
	return 0
}

func containerProblem(caps docker.Caps) error {
	switch caps.Problem {
	case docker.ProblemNotInstalled:
		return errors.New("no container engine is installed")
	case docker.ProblemPermission:
		return fmt.Errorf("permission denied on %s; join the docker group and log in again", caps.Socket)
	default:
		return fmt.Errorf("%s isn't running", caps.Engine.Label())
	}
}

package cli

import (
	"context"
	"io"
	"os/signal"
	"syscall"

	"github.com/ryoku-dev/ryoport/internal/guard"
	"github.com/ryoku-dev/ryoport/internal/vm"
)

// mainGuard stands before one running machine until it stops.
func mainGuard(name string, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	machine, err := vm.New().Guard(name)
	if err != nil {
		return fail(stderr, "", err)
	}
	if err := guard.Run(ctx, machine); err != nil {
		return fail(stderr, "", err)
	}
	return 0
}

// Package unixsock reaches unix sockets by paths longer than the 107 bytes an
// address holds, which a long machine name makes. QEMU binds them from the VM
// root by a relative name, so only Ryoport's side has to shorten them.
package unixsock

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
)

const most = 107

// held opens path without reading it and names it by that descriptor.
func held(path string, flags int) (string, func(), error) {
	fd, err := unix.Open(path, flags|unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return "/proc/self/fd/" + strconv.Itoa(fd), func() { _ = unix.Close(fd) }, nil
}

// Dial connects to the socket at path. A zero timeout leaves it to ctx.
func Dial(ctx context.Context, path string, timeout time.Duration) (net.Conn, error) {
	if len(path) > most {
		short, done, err := held(path, 0)
		if err != nil {
			return nil, err
		}
		defer done()
		path = short
	}
	d := net.Dialer{Timeout: timeout}
	return d.DialContext(ctx, "unix", path)
}

// Listen makes the socket at path. Closing the listener leaves the file.
func Listen(path string) (*net.UnixListener, error) {
	if len(path) > most {
		dir, done, err := held(filepath.Dir(path), unix.O_DIRECTORY)
		if err != nil {
			return nil, err
		}
		defer done()
		path = dir + "/" + filepath.Base(path)
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	// the short name is gone by the time it closes
	listener.SetUnlinkOnClose(false)
	return listener, nil
}

package vm

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// quickemu runs in the VM root and lists the SPICE socket relative to it. Open
// joined it to the machine's folder instead, and the viewer got a dead path.
func TestOpenFindsTheSocketQuickemuMade(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	called := filepath.Join(bin, "called")
	writeExecutable(t, filepath.Join(bin, "spicy"), "#!/bin/sh\necho \"$PWD $*\" >"+called+".part && mv "+called+".part "+called+"\n")
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if err := os.Mkdir(filepath.Join(root, "box"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "box.conf"), "disk_img=\"box/disk.qcow2\"\n")
	writeFile(t, filepath.Join(root, "box", "box.pid"), processID())
	manager := &Manager{Root: root}
	for _, c := range []struct{ name, ports, listed, opened string }{
		// opened as quickemu does: a unix socket's path holds only 107 bytes
		{"as quickemu writes it", "unix,box/box.sock", "unix:" + root + "/box/box.sock", "--title box --uri=spice+unix://box/box.sock"},
		{"an absolute path", "unix,/elsewhere/box.sock", "unix:/elsewhere/box.sock", "--title box --uri=spice+unix:///elsewhere/box.sock"},
		{"a port", "spice,5930", "5930", "--title box --port 5930"},
	} {
		t.Run(c.name, func(t *testing.T) {
			writeFile(t, filepath.Join(root, "box", "box.ports"), c.ports+"\n")
			machines, err := manager.List(context.Background())
			if err != nil || len(machines) != 1 {
				t.Fatal(machines, err)
			}
			if got := machines[0].Spice; got != c.listed {
				t.Errorf("listed %q, want %q", got, c.listed)
			}
			_ = os.Remove(called)
			if err := manager.OpenViewer("box"); err != nil {
				t.Fatal(err)
			}
			var got []byte
			for range 100 {
				if got, err = os.ReadFile(called); err == nil {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			if want := root + " " + c.opened; strings.TrimSpace(string(got)) != want {
				t.Errorf("viewer = %q, want %q", strings.TrimSpace(string(got)), want)
			}
		})
	}
}

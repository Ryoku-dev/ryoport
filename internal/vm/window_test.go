package vm

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// quickemu gives the window zoom-to-fit=off, which made the guest's size the
// smallest the window could be: tiled or fullscreen, the bottom was cut off.
func TestAWindowScalesTheGuestToFit(t *testing.T) {
	const (
		gtk  = "none\ngtk\nsdl"
		fits = "-display gtk,grab-on-hover=on,zoom-to-fit=on,"
	)
	for _, c := range []struct {
		name, conf, help, glxinfo, want string
		display                         Display
		stuck                           bool
	}{
		{name: "a window", help: gtk, want: fits + "gl=on"},
		{name: "3D off in the conf", conf: `gl="off"`, help: gtk, want: fits + "gl=off"},
		{name: "3D the host cannot do", help: gtk, glxinfo: "OpenGL ES GLSL ES version string: OpenGL ES GLSL ES 1.00", want: fits + "gl=off"},
		{name: "no GTK, quickemu uses SDL", help: "none\nsdl"},
		{name: "gl in single quotes", conf: `gl='off'`, help: gtk, want: fits + "gl=off"},
		{name: "gl with a comment", conf: "gl=off # no 3D here", help: gtk, want: fits + "gl=off"},
		{name: "gl bare", conf: "gl=off", help: gtk, want: fits + "gl=off"},
		{name: "gl exported", conf: `export gl="off";`, help: gtk, want: fits + "gl=off"},
		{name: "gl twice, the last wins", conf: "gl=\"on\"\ngl='off'", help: gtk, want: fits + "gl=off"},
		{name: "gl es", conf: `gl="es"`, help: gtk, want: fits + "gl=es"},
		{name: "gl left empty", conf: `gl=""`, help: gtk, want: fits + "gl=on"},
		{name: "gl QEMU would refuse", conf: `gl="yes"`, help: gtk},
		{name: "gl from a variable", conf: `gl="$HOST_GL"`, help: gtk},
		{name: "gl and a command", conf: "gl=off true", help: gtk},
		// bash leaves gl unset here, and quickemu picks 3D itself
		{name: "gl after a space", conf: "gl= off", help: gtk},
		{name: "gl after a tab", conf: "gl=\toff", help: gtk},
		{name: "arch quoted", conf: "arch='x86_64' # the usual", help: gtk, want: fits + "gl=on"},
		{name: "arch that is no name", conf: `arch="x86_64 -x"`, help: gtk},
		{name: "arch that is a path", conf: `arch="/../../sh"`, help: gtk},
		{name: "gtk only inside a line", help: "none\nno gtk here"},
		{name: "a stuck graphics driver", help: gtk, stuck: true},
		{name: "braille, quickemu uses SDL", conf: `BRAILLE="on"`, help: gtk},
		{name: "a key quickemu does not read", conf: `braille="on"`, help: gtk, want: fits + "gl=on"},
		{name: "no window", help: gtk, display: DisplayHeadless},
		{name: "SPICE", help: gtk, display: DisplaySpice},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			calls := fakeQuickemu(t, root)
			bin := t.TempDir()
			writeExecutable(t, filepath.Join(bin, "qemu-system-x86_64"), "#!/bin/sh\necho 'Available display backend types:'\nprintf '%b\\n' '"+strings.ReplaceAll(c.help, "\n", "\\n")+"'\n")
			glxinfo := "#!/bin/sh\necho '" + c.glxinfo + "'\n"
			child := filepath.Join(bin, "child")
			if c.stuck { // a wrapper waiting on a helper of its own
				glxinfo = "#!/bin/sh\nsleep 8 &\necho $! >'" + child + "'\nwait\n"
			}
			writeExecutable(t, filepath.Join(bin, "glxinfo"), glxinfo)
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			t.Setenv("gl", "")
			writeFile(t, filepath.Join(root, "box.conf"), "disk_img=\"box/disk.qcow2\"\n"+c.conf+"\n")
			if err := os.Mkdir(filepath.Join(root, "box"), 0o700); err != nil {
				t.Fatal(err)
			}
			started := time.Now()
			if err := (&Manager{Root: root}).Launch(context.Background(), "box", c.display, false); err != nil {
				t.Fatal(err)
			}
			if took := time.Since(started); took > 6*time.Second {
				t.Errorf("Start waited %s for the graphics driver", took)
			}
			if c.stuck {
				data, err := os.ReadFile(child)
				pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
				if err != nil || pid <= 0 {
					t.Fatalf("the helper never started: %q, %v", data, err)
				}
				for end := time.Now().Add(2 * time.Second); syscall.Kill(pid, 0) != syscall.ESRCH; time.Sleep(20 * time.Millisecond) {
					if time.Now().After(end) {
						t.Fatalf("the helper %d was left running", pid)
					}
				}
			}
			log, err := os.ReadFile(calls)
			if err != nil {
				t.Fatal(err)
			}
			// quickemu's own option is --display, so this is only QEMU's
			_, got, found := strings.Cut(strings.TrimSpace(string(log)), " -display ")
			if found {
				got = "-display " + got
			}
			if got != c.want {
				t.Fatalf("window display = %q, want %q\n%s", got, c.want, log)
			}
			if !strings.Contains(string(log), "-qmp unix:box/box-qmp.sock") {
				t.Fatalf("the pointer's monitor was lost:\n%s", log)
			}
		})
	}
}

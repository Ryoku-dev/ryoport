package vm

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	}{
		{name: "a window", help: gtk, want: fits + "gl=on"},
		{name: "3D off in the conf", conf: `gl="off"`, help: gtk, want: fits + "gl=off"},
		{name: "3D the host cannot do", help: gtk, glxinfo: "OpenGL ES GLSL ES version string: OpenGL ES GLSL ES 1.00", want: fits + "gl=off"},
		{name: "no GTK, quickemu uses SDL", help: "none\nsdl"},
		{name: "braille, quickemu uses SDL", conf: `braille="on"`, help: gtk},
		{name: "no window", help: gtk, display: DisplayHeadless},
		{name: "SPICE", help: gtk, display: DisplaySpice},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			calls := fakeQuickemu(t, root)
			bin := t.TempDir()
			writeExecutable(t, filepath.Join(bin, "qemu-system-x86_64"), "#!/bin/sh\necho 'Available display backend types:'\nprintf '%b\\n' '"+strings.ReplaceAll(c.help, "\n", "\\n")+"'\n")
			writeExecutable(t, filepath.Join(bin, "glxinfo"), "#!/bin/sh\necho '"+c.glxinfo+"'\n")
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			t.Setenv("gl", "")
			writeFile(t, filepath.Join(root, "box.conf"), "disk_img=\"box/disk.qcow2\"\n"+c.conf+"\n")
			if err := os.Mkdir(filepath.Join(root, "box"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := (&Manager{Root: root}).Launch(context.Background(), "box", c.display, false); err != nil {
				t.Fatal(err)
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

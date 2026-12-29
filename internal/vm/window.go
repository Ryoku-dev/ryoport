package vm

import (
	"cmp"
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/qconf"
)

// windowDisplay replaces quickemu's window settings, or is "" to leave them.
// quickemu turns zoom-to-fit off, which makes the guest's size the smallest
// the window can be: a tile, fullscreen or small screen cut the bottom off.
func windowDisplay(ctx context.Context, conf *qconf.Conf) string {
	qemu := "qemu-system-" + cmp.Or(conf.Get("arch"), "x86_64")
	// quickemu uses SDL for braille and where QEMU has no GTK window
	help, err := exec.CommandContext(ctx, qemu, "-display", "help").Output()
	if err != nil || !slices.Contains(strings.Fields(string(help)), "gtk") || conf.Get("braille") != "" {
		return ""
	}
	return "gtk,grab-on-hover=on,zoom-to-fit=on,gl=" + windowGL(ctx, conf)
}

// windowGL is quickemu's own choice of 3D, which the window has to match: it
// has already picked the guest's graphics card by it.
func windowGL(ctx context.Context, conf *qconf.Conf) string {
	if gl := cmp.Or(conf.Get("gl"), os.Getenv("gl")); gl != "" {
		return gl
	}
	info, _ := exec.CommandContext(ctx, "glxinfo").Output()
	for line := range strings.Lines(string(info)) {
		if fields := strings.Fields(line); strings.Contains(line, "OpenGL ES GLSL") && len(fields) > 0 {
			if version := fields[len(fields)-1]; version[0] == '1' || version[0] == '2' {
				return "off"
			}
			break
		}
	}
	return "on"
}

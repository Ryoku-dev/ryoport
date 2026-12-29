package vm

import (
	"cmp"
	"context"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/qconf"
)

var plainName = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// windowDisplay replaces quickemu's window settings, or is "" to leave them.
// quickemu turns zoom-to-fit off, which makes the guest's size the smallest
// the window can be: a tile, fullscreen or small screen cut the bottom off.
func windowDisplay(ctx context.Context, conf *qconf.Conf) string {
	// a stuck graphics driver must not hold up Start, even where the
	// process asking it cannot be killed
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	found := make(chan string, 1)
	go func() { found <- scalingWindow(ctx, conf) }()
	select {
	case window := <-found:
		if ctx.Err() == nil {
			return window
		}
	case <-ctx.Done():
	}
	return ""
}

func scalingWindow(ctx context.Context, conf *qconf.Conf) string {
	arch := cmp.Or(setting(conf, "arch"), "x86_64")
	// braille makes quickemu use SDL; it clears the variable before the conf
	braille, _ := conf.Shell("BRAILLE")
	if !plainName.MatchString(arch) || braille != "" {
		return ""
	}
	// quickemu also uses SDL where QEMU has no GTK window
	help, err := exec.CommandContext(ctx, "qemu-system-"+arch, "-display", "help").Output()
	if err != nil || !slices.Contains(strings.Split(string(help), "\n"), "gtk") {
		return ""
	}
	// anything else QEMU may refuse, and then the machine does not start
	gl := windowGL(ctx, conf)
	if gl != "on" && gl != "off" && gl != "es" {
		return ""
	}
	return "gtk,grab-on-hover=on,zoom-to-fit=on,gl=" + gl
}

// setting is what quickemu ends up with for key: the conf it sources wins
// over what it inherits.
func setting(conf *qconf.Conf, key string) string {
	if value, set := conf.Shell(key); set {
		return value
	}
	return os.Getenv(key)
}

// windowGL is quickemu's own choice of 3D, which the window has to match: it
// has already picked the guest's graphics card by it.
func windowGL(ctx context.Context, conf *qconf.Conf) string {
	if gl := setting(conf, "gl"); gl != "" {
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

package launch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFocusProcess(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
case "$1" in
state) echo '{"windows":[{"id":"4","pid":10},{"id":"7","pid":42}]}' ;;
act) echo "$2 $3" > "` + dir + `/asked" ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "ryoku-wm-niri"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	t.Setenv("NIRI_SOCKET", "x")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	t.Setenv("UMBRIEL_SOCKET", "")
	if err := FocusProcess(42); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "asked")); string(got) != "window.focus 7\n" {
		t.Errorf("asked for %q", got)
	}
	if FocusProcess(43) == nil {
		t.Error("a process with no window was brought to the front")
	}
}

package qconf

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const sample = `#!/usr/bin/quickemu --vm
guest_os="linux"
disk_img="ubuntu-24.04/disk.qcow2"
iso=ubuntu-24.04/ubuntu.iso
# a comment the user wrote
usb_devices=("046d:c52b" "1234:5678")
extra_args="-device foo"
`

func TestGetKeepsUnquotedAndQuotedValues(t *testing.T) {
	c := Parse([]byte(sample))
	if got := c.Get("guest_os"); got != "linux" {
		t.Fatalf("guest_os = %q", got)
	}
	if got := c.Get("iso"); got != "ubuntu-24.04/ubuntu.iso" {
		t.Fatalf("iso = %q", got)
	}
	if got := c.Get("missing"); got != "" || c.Has("missing") {
		t.Fatalf("missing key read as %q", got)
	}
}

func TestListReadsBashArrays(t *testing.T) {
	c := Parse([]byte(sample))
	if got := c.List("usb_devices"); !slices.Equal(got, []string{"046d:c52b", "1234:5678"}) {
		t.Fatalf("usb_devices = %v", got)
	}
	if got := c.List("guest_os"); !slices.Equal(got, []string{"linux"}) {
		t.Fatalf("scalar as list = %v", got)
	}
}

func TestListRoundTripPreservesSpaces(t *testing.T) {
	values := []string{"USB keyboard", "two words", "plain"}
	c := Parse([]byte(`usb_names=("already spaced" "plain")`))
	if got := c.List("usb_names"); !slices.Equal(got, []string{"already spaced", "plain"}) {
		t.Fatalf("parsed list = %#v", got)
	}
	if err := c.SetList("usb_names", values); err != nil {
		t.Fatal(err)
	}
	roundTrip := Parse(c.Bytes())
	if got := roundTrip.List("usb_names"); !slices.Equal(got, values) {
		t.Fatalf("round-trip list = %#v, want %#v", got, values)
	}
}

func TestEditsPreserveEverythingElse(t *testing.T) {
	c := Parse([]byte(sample + "guest_os=\"windows\"\n"))
	if err := c.Set("guest_os", "macos"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetList("port_forwards", []string{"8080:80"}); err != nil {
		t.Fatal(err)
	}
	if err := c.SetList("usb_devices", nil); err != nil {
		t.Fatal(err)
	}
	want := `#!/usr/bin/quickemu --vm
guest_os="macos"
disk_img="ubuntu-24.04/disk.qcow2"
iso=ubuntu-24.04/ubuntu.iso
# a comment the user wrote
extra_args="-device foo"
port_forwards=("8080:80")
`
	if got := string(c.Bytes()); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestRejectsValuesTheShellWouldExpand(t *testing.T) {
	c := Parse(nil)
	for _, v := range []string{`a"b`, "a$(id)", "a`id`", `a\b`, "a\nb"} {
		if err := c.Set("iso", v); !errors.Is(err, ErrUnsafe) {
			t.Fatalf("Set(%q) = %v, want ErrUnsafe", v, err)
		}
	}
	for _, v := range []string{`a"b`, "a\nb"} {
		if err := c.SetList("usb_devices", []string{v}); !errors.Is(err, ErrUnsafe) {
			t.Fatalf("SetList(%q) = %v, want ErrUnsafe", v, err)
		}
	}
	if err := c.Set("bad-key", "x"); err == nil {
		t.Fatal("bad key accepted")
	}
}

func TestWriteKeepsModeAndReplacesAtomically(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vm.conf")
	if err := os.WriteFile(path, []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Set("disk_size", "64G"); err != nil {
		t.Fatal(err)
	}
	if err := c.Write(path); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", fi.Mode().Perm())
	}
	back, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if back.Get("disk_size") != "64G" || back.Get("guest_os") != "linux" {
		t.Fatalf("round trip lost data: %s", back.Bytes())
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("temp file left behind: %v", entries)
	}
}

// What goes onto QEMU's command line has to be what quickemu reads when it
// sources the file, or the machine does not start.
func TestShellReadsAsSourcingDoes(t *testing.T) {
	for conf, want := range map[string]string{
		`gl="off"`:             "off",
		`gl='off'`:             "off",
		`gl=off`:               "off",
		`gl=off # comment`:     "off",
		"gl='off'\t# comment":  "off",
		`  export gl="off";`:   "off",
		"gl=on\ngl=off":        "off",
		`gl=`:                  "",
		`gl=""`:                "",
		`gl=off#not-a-comment`: "off#not-a-comment",
		`gl="$HOST_GL"`:        `"$HOST_GL"`,
		`gl=off true`:          "off true",
		`gl= off`:              " off",
		"gl=\toff":             "\toff",
		"gl=off\nglass=\"on\"": "off",
	} {
		if got, set := Parse([]byte(conf)).Shell("gl"); !set || got != want {
			t.Errorf("Shell(%q) = %q, %v, want %q", conf, got, set, want)
		}
	}
	if _, set := Parse([]byte("# gl=off\nglass=1\n")).Shell("gl"); set {
		t.Error("a comment or another key set gl")
	}
}

package version

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Releases only tag, so the version reaches the binary through -ldflags -X or
// through the source archive's constants. -X silently does nothing once its
// target stops being a plain string variable, so build a copy and ask it.
func TestReleaseStamps(t *testing.T) {
	skipStamped(t)
	gotool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is not on PATH")
	}
	makefile, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	const pkg = "github.com/ryoku-dev/ryoport/internal/version"
	for _, flag := range []string{pkg + ".stampedVersion=$(RYOPORT_VERSION)", pkg + ".stampedPrerelease=$(RYOPORT_PRERELEASE)"} {
		if !strings.Contains(string(makefile), "-X "+flag) {
			t.Fatalf("Makefile does not stamp -X %s", flag)
		}
	}

	tests := []struct {
		name    string
		ldflags string
		archive []string
		want    string
	}{
		{name: "unstamped", want: Latest().Version + " true false"},
		{name: "linker stable", ldflags: "-X " + pkg + ".stampedVersion=2.4.5 -X " + pkg + ".stampedPrerelease=false", want: "2.4.5 false true"},
		{name: "linker prerelease", ldflags: "-X " + pkg + ".stampedVersion=2.4.6 -X " + pkg + ".stampedPrerelease=true", want: "2.4.6 true true"},
		{name: "source archive", archive: []string{"2.4.7", "false"}, want: "2.4.7 false true"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := stampModule(t)
			if test.archive != nil {
				args := append([]string{"../../scripts/stamp-source.sh", dir}, test.archive...)
				if out, err := exec.Command("bash", args...).CombinedOutput(); err != nil {
					t.Fatalf("stamp-source.sh: %v\n%s", err, out)
				}
				// the desktop's Fedora fetch and Void template grep for this exact line
				data, err := os.ReadFile(filepath.Join(dir, "internal/version/version.go"))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(data), "\nconst Version = \""+test.archive[0]+"\"\n") {
					t.Fatalf("stamped version.go lacks the constant line:\n%s", data)
				}
			}
			cmd := exec.Command(gotool, "run", "-ldflags="+test.ldflags, ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOTOOLCHAIN=local", "CGO_ENABLED=0")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("go run: %v\n%s", err, out)
			}
			if got := strings.TrimSpace(string(out)); got != test.want {
				t.Fatalf("stamped build reports %q, want %q", got, test.want)
			}
		})
	}
}

// stampModule copies this package into a module of the same path with a main
// that prints Version, Prerelease and Released.
func stampModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gomod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	var goLine string
	for line := range strings.Lines(string(gomod)) {
		if strings.HasPrefix(line, "go ") {
			goLine = line
		}
	}
	files := map[string]string{
		"go.mod":  "module github.com/ryoku-dev/ryoport\n\n" + goLine,
		"main.go": "package main\n\nimport (\n\t\"fmt\"\n\n\t\"github.com/ryoku-dev/ryoport/internal/version\"\n)\n\nfunc main() { fmt.Println(version.Version, version.Prerelease, version.Released) }\n",
	}
	for _, name := range []string{"version.go", "CHANGELOG.md"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		files["internal/version/"+name] = string(data)
	}
	for name, data := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// The release source archive is stamped already, so its Version is the tag's,
// which the hand-written changelog may lack, and it cannot be stamped again.
func skipStamped(t *testing.T) {
	t.Helper()
	if Released {
		t.Skip("stamped build")
	}
}

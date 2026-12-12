package build

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ryoku-dev/ryoport/internal/vm"
)

func TestCreateFailedDownloadCleansOnlyNewPartial(t *testing.T) {
	for _, test := range []struct {
		name     string
		existing bool
		disk     bool
		config   bool
		redirect bool
	}{
		{name: "new"},
		{name: "existing", existing: true},
		{name: "new disk", disk: true},
		{name: "new dead config", config: true},
		{name: "existing dead config", existing: true, config: true},
		{name: "other generated name", config: true, redirect: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			testEnvironment(t)
			builder := New(vm.New())
			const requested = "windows-11"
			made := requested
			if test.redirect {
				made += "-other"
			}
			if test.existing {
				if err := os.MkdirAll(builder.VM.Dir(requested), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			body := "#!/bin/sh\nmkdir -p " + made + "\nprintf partial > " + made + "/partial.iso\n"
			if test.disk {
				body += "printf disk > " + made + "/disk.qcow2\n"
			}
			if test.config {
				body += "printf 'guest_os=\"windows\"\niso=\"missing.iso\"\n' > " + made + ".conf\n"
			}
			body += "echo blocked\nexit 1\n"
			writeExecutable(t, "quickget", body)
			if _, err := builder.Create(context.Background(), CreateOptions{OS: "windows", Release: "11"}, nil); err == nil {
				t.Fatal("failed download succeeded")
			}
			_, err := os.Stat(builder.VM.Dir(made))
			keep := test.existing || test.disk || test.redirect
			if keep && err != nil {
				t.Fatalf("removed a folder not owned by the failed download: %v", err)
			}
			if !keep && !os.IsNotExist(err) {
				t.Fatalf("new partial folder remains: %v", err)
			}
		})
	}
}

func TestCleanPartialPreservesSymlinksAndDisks(t *testing.T) {
	testEnvironment(t)
	builder := New(vm.New())
	if err := os.MkdirAll(builder.VM.Root, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	link := builder.VM.Dir("linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	builder.cleanPartial("linked", true)
	if _, err := os.Lstat(link); err != nil {
		t.Fatal("removed symbolic link", err)
	}
	dir := builder.VM.Dir("disk")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "missing"), filepath.Join(dir, "disk.qcow2")); err != nil {
		t.Fatal(err)
	}
	builder.cleanPartial("disk", true)
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("removed folder with a disk symlink", err)
	}
}

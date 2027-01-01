package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ryoku-dev/ryoport/internal/remote"
)

// The terminal writes the key a server took, so the app has to read it again:
// saving what it knew before would take the key out.
func TestAKeyPutOnAServerIsRead(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	t.Setenv("TERMINAL", "kitty")
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	for name, script := range map[string]string{
		"ssh":         `echo hostname box.home; grep -i identityfile ~/.ssh/config.d/ryoport`,
		"kitty":       `shift 3; exec "$@"`,
		"ssh-copy-id": `sleep 0.2`,
		"ryossh":      `echo "    IdentityFile $3" >> ~/.ssh/config.d/ryoport`,
	} {
		if err := os.WriteFile(filepath.Join(home, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	manager := remote.New()
	if err := manager.Save(remote.HostInput{Alias: "box", HostName: "box.home"}); err != nil {
		t.Fatal(err)
	}
	s := New(Options{Remote: manager})
	s.ctx = t.Context()
	s.refreshServers()
	s.DeployKey("box", "~/.ssh/made.pub")
	waitFor(t, "the key", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.servers["box"] != nil && s.servers["box"].IdentityFile != ""
	})
}

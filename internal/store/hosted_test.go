package store

import (
	"testing"
	"time"

	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
)

func TestWhatServersRunIsListed(t *testing.T) {
	up := &remote.Reach{Up: true, SSHUp: true}
	guests := []remote.Hosted{
		{Engine: remote.Docker, Name: "web", State: "running", Detail: "nginx:1.27, up 3 days"},
		{Engine: remote.Docker, Name: "borg", State: "failed", Detail: "borg:1, exited (2) 9 hours ago"},
		{Engine: remote.Libvirt, Name: "debian 13", State: "off"},
	}
	snap := &Snapshot{Servers: map[string]*Server{
		"nas":  {Host: remote.Host{Alias: "nas"}, Reach: up, Probe: &remote.Probe{OK: true, Guests: guests}},
		"pve":  {Host: remote.Host{Alias: "pve"}, Reach: up, Probe: &remote.Probe{OK: true}, Guests: []remote.Guest{{VMID: 101, Name: "dns", Type: "lxc", Status: "running", Uptime: 86400 * 3}, {VMID: 100, Name: "win", Type: "qemu", Status: "stopped"}}},
		"gone": {Host: remote.Host{Alias: "gone"}, Reach: &remote.Reach{}, Probe: &remote.Probe{OK: true, Guests: guests}},
	}}
	got := make(map[model.ID]model.Resource)
	for _, r := range HostedResources(snap) {
		got[r.ID] = r
	}
	for id, want := range map[model.ID]model.State{
		"container-on:nas/docker/web": model.StateRunning, "container-on:nas/docker/borg": model.StateError, "machine-on:nas/libvirt/debian 13": model.StateStopped,
		"container-on:pve/proxmox/101": model.StateRunning, "machine-on:pve/proxmox/100": model.StateStopped,
	} {
		if r, ok := got[id]; !ok || r.State != want || r.Host != id.Host() {
			t.Errorf("%s = %+v, want %s on %s", id, r, want, id.Host())
		}
	}
	if len(got) != 5 {
		t.Errorf("%d rows, want 5: one that does not answer lists nothing", len(got))
	}
	snap.Resources = HostedResources(snap)
	if name := snap.NameOf("container-on:pve/proxmox/101"); name != "dns on pve" {
		t.Errorf("name = %q", name)
	}
	h, _ := snap.Hosted("container-on:pve/proxmox/101")
	if command, err := h.Command("shell"); err != nil || command != "pct enter 101" || h.Since() != "Up 3 days" {
		t.Errorf("shell = %q, %v; since %q", command, err, h.Since())
	}
	if h, _ := snap.Hosted("container-on:nas/docker/web"); h.About() != "nginx:1.27" || h.Since() != "Up 3 days" {
		t.Errorf("about %q, since %q", h.About(), h.Since())
	}
}

func TestAFailedContainerSaysWhenOnce(t *testing.T) {
	ended := time.Now().Add(-9 * time.Hour)
	server := &Server{Host: remote.Host{Alias: "nas"}, Reach: &remote.Reach{Up: true, SSHUp: true}, Probe: &remote.Probe{OK: true, Guests: []remote.Hosted{
		{Engine: remote.Docker, Name: "borg", State: "failed", Exit: 137, OOM: true, Ended: ended, Detail: "borg:1, exited (137) 9 hours ago"},
	}}}
	got := troublesOf(server)
	if len(got) != 1 || got[0].Body != "Ran out of memory, exit code 137" || !got[0].Since.Equal(ended) {
		t.Errorf("got %+v", got)
	}
}

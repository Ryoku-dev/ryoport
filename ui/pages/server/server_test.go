package server

import (
	"strings"
	"testing"
	"time"

	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
)

func TestProofSentenceOnline(t *testing.T) {
	ally := &store.Server{
		Host:  remote.Host{Alias: "ally", HostName: "192.168.110.8", User: "neur0map"},
		Reach: &remote.Reach{Alias: "ally", Up: true, SSHUp: true, RTTMs: 23},
		Probe: &remote.Probe{Alias: "ally", OK: true, UptimeS: 12 * 24 * 60 * 60, Distro: "Ubuntu 24.04"},
	}
	peers := map[string]*store.Server{
		"ally":  ally,
		"prowl": &store.Server{Host: remote.Host{Alias: "prowl", HostName: "192.168.110.8"}},
		"other": &store.Server{Host: remote.Host{Alias: "other", HostName: "10.0.0.5"}},
	}
	spans := proofSentence(ally, peers, model.StateOnline, time.Time{}, time.Time{})
	if len(spans) != 1 {
		t.Fatalf("proofSentence returned %d spans, want 1", len(spans))
	}
	want := "Online for 12 days. On the same box as prowl."
	if spans[0].Text != want {
		t.Fatalf("proofSentence() = %q, want %q", spans[0].Text, want)
	}
}

func TestProofSentenceNeedsAuth(t *testing.T) {
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	server := &store.Server{
		Host:  remote.Host{Alias: "mika-server", HostName: "203.0.113.70", User: "root"},
		Reach: &remote.Reach{Alias: "mika-server", Up: true, RTTMs: 68},
		Probe: &remote.Probe{Alias: "mika-server", NeedAuth: true},
	}
	spans := proofSentence(server, nil, model.StateNeedsAuth, now.Add(-2*time.Minute), now)
	want := "Sign-in as root failed 2 min ago."
	if len(spans) != 1 || spans[0].Text != want {
		t.Fatalf("proofSentence() = %#v, want %q", spans, want)
	}
}

func TestProofSentenceFailedUnits(t *testing.T) {
	for _, test := range []struct {
		count int
		want  string
	}{
		{count: 1, want: "Online. 1 failed unit."},
		{count: 3, want: "Online. 3 failed units."},
	} {
		server := &store.Server{
			Host:  remote.Host{Alias: "ally", HostName: "192.168.110.8"},
			Reach: &remote.Reach{Alias: "ally", Up: true, SSHUp: true, RTTMs: -1},
			Probe: &remote.Probe{Alias: "ally", OK: true, FailedUnits: test.count},
		}
		spans := proofSentence(server, nil, model.StateDegraded, time.Time{}, time.Time{})
		if len(spans) != 1 || spans[0].Text != test.want {
			t.Errorf("proofSentence() with %d failed units = %#v, want %q", test.count, spans, test.want)
		}
	}
}

func TestServerDraftPreviewFollowsHostFields(t *testing.T) {
	got := serverDraftPreview(remote.HostInput{
		Alias:        "build",
		HostName:     "build.example.com",
		User:         "builder",
		Port:         2222,
		IdentityFile: "~/.ssh/id_build",
		ProxyJump:    "bastion",
	})
	for _, want := range []string{
		"Host build",
		"    HostName build.example.com",
		"    User builder",
		"    Port 2222",
		"    ControlMaster auto",
		"    ControlPersist 60",
		"    IdentityFile ~/.ssh/id_build",
		"    ProxyJump bastion",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("serverDraftPreview() = %q, missing %q", got, want)
		}
	}
}

func TestValidateDraft(t *testing.T) {
	tests := []struct {
		name  string
		input validationInput
		want  validationErrors
	}{
		{
			name:  "valid",
			input: validationInput{Alias: "build_01", Host: "build.example.com", Port: "2222"},
		},
		{
			name:  "missing required fields",
			input: validationInput{},
			want: validationErrors{
				Alias: "Enter an address or a name.",
				Host:  "Enter a host name or address.",
				Port:  "Port must be from 1 to 65535.",
			},
		},
		{
			name:  "bad alias",
			input: validationInput{Alias: "-bad alias", Host: "host", Port: "22"},
			want:  validationErrors{Alias: "Use letters, numbers, dots, underscores, or hyphens."},
		},
		{
			name:  "bad host",
			input: validationInput{Alias: "host", Host: "-bad host", Port: "22"},
			want:  validationErrors{Host: "Host names cannot contain spaces or start with a hyphen."},
		},
		{
			name:  "port above range",
			input: validationInput{Alias: "host", Host: "host", Port: "65536"},
			want:  validationErrors{Port: "Port must be from 1 to 65535."},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := validateDraft(test.input)
			if got != test.want {
				t.Fatalf("validateDraft(%#v) = %#v, want %#v", test.input, got, test.want)
			}
		})
	}
}

func TestDraftFieldErrorWaitsForEditedBlur(t *testing.T) {
	var state fieldValidation
	state.reset("")
	errText := validateDraft(validationInput{Host: "host", Port: "22"}).Alias
	if got := state.visible(errText); got != "" {
		t.Fatalf("fresh field error = %q, want none", got)
	}

	state.observe("", true)
	state.observe("-bad alias", true)
	errText = validateDraft(validationInput{Alias: "-bad alias", Host: "host", Port: "22"}).Alias
	if got := state.visible(errText); got != "" {
		t.Fatalf("focused edited field error = %q, want none", got)
	}
	state.observe("-bad alias", false)
	if got := state.visible(errText); got == "" {
		t.Fatal("edited field did not show its error after losing focus")
	}
}

func TestTunnelSpec(t *testing.T) {
	for _, test := range []struct {
		kind             int
		port, host, dest string
		want             string
	}{
		{tunnelHere, "8080", "127.0.0.1", "80", "L:8080:127.0.0.1:80"},
		{tunnelHere, "5432", "", "", "L:5432:localhost:5432"},
		{tunnelThere, "9000", "localhost", "3000", "R:9000:localhost:3000"},
		{tunnelProxy, "1080", "", "", "D:1080"},
		{tunnelProxy, "70000", "", "", ""},
		{tunnelHere, "80", "bad host", "80", ""},
		{tunnelHere, "", "db", "5432", ""},
	} {
		spec, problem := tunnelSpec(test.kind, test.port, test.host, test.dest)
		if spec != test.want || (problem == "") != (test.want != "") {
			t.Errorf("tunnelSpec(%d, %q, %q, %q) = %q, %q", test.kind, test.port, test.host, test.dest, spec, problem)
		}
	}
}

// A tunnel that could not be opened keeps what was typed and says why.
func TestTunnelFailureKeepsTheFields(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	server := &store.Server{Host: remote.Host{Alias: "atlas"}}
	tab := tunnelsTab{asked: "L:8080:localhost:80", askedAt: now}
	tab.port.SetText("8080")
	snap := &store.Snapshot{Events: []model.Event{{At: now.Add(time.Second), Target: "server:atlas", Level: model.EventError, Text: "Couldn't open tunnel to atlas: port 8080 is taken", Detail: "port 8080 is taken"}}}
	tab.settle(&env.Env{Snap: snap, Now: now.Add(2 * time.Second)}, server)
	if tab.asked != "" || tab.err != "port 8080 is taken" || tab.port.Text() != "8080" {
		t.Fatalf("after a failure: asked %q, err %q, port %q", tab.asked, tab.err, tab.port.Text())
	}
	tab.asked = "L:8080:localhost:80"
	server.Tunnels = []remote.Tunnel{{ID: "t", Kind: "local", Spec: "8080:localhost:80"}}
	tab.settle(&env.Env{Snap: snap, Now: now}, server)
	if tab.asked != "" || tab.err != "" || tab.port.Text() != "" {
		t.Fatalf("after it opened: asked %q, err %q, port %q", tab.asked, tab.err, tab.port.Text())
	}
}

func TestAppFrom(t *testing.T) {
	have := []remote.App{{Name: "Photos", URL: "https://p.example"}}
	if app, problem := appFrom("", "grafana.lan:3000", have); problem != "" || app.Name != "grafana.lan" || app.URL != "https://grafana.lan:3000" {
		t.Errorf("a bare address gave %#v, %q", app, problem)
	}
	for _, bad := range [][2]string{{"Photos", "https://x.example"}, {"x", ""}, {"x", "ftp://x"}, {"x", "javascript:alert(1)"}} {
		if _, problem := appFrom(bad[0], bad[1], have); problem == "" {
			t.Errorf("appFrom(%q, %q) was accepted", bad[0], bad[1])
		}
	}
}

func TestRestartCommandQuotesAndSkipsSudoForRoot(t *testing.T) {
	if got := restartCommand("root", `dev-x\x2d.mount`); !strings.HasPrefix(got, `systemctl restart 'dev-x\x2d.mount'; `) {
		t.Errorf("root: %s", got)
	}
	if got := restartCommand("sam", "nginx"); !strings.HasPrefix(got, "sudo systemctl restart 'nginx'; ") {
		t.Errorf("sam: %s", got)
	}
}

func TestProcessShareReadsTheProbeFormat(t *testing.T) {
	if name, share := processShare("kworker/0:1:3.2"); name != "kworker/0:1" || share != "3.2%" {
		t.Fatalf("got %q %q", name, share)
	}
}

func TestLatestRunKeepsTheLogWhileItIsReadAgain(t *testing.T) {
	run := func(id uint64, command string, done bool) store.Run {
		return store.Run{ID: id, Command: command, Results: []store.RunResult{{Alias: "nas", Done: done}}}
	}
	for _, other := range [][2]string{{"nas", "logs"}, {"web", "uptime"}} {
		if _, ok := latestRun([]store.Run{run(1, "uptime", true)}, other[0], other[1]); ok {
			t.Fatalf("found the answer of another server or to another command for %v", other)
		}
	}
	if got, ok := latestRun([]store.Run{run(4, "logs", false), run(3, "uptime", true), run(2, "logs", true)}, "nas", "logs"); !ok || got.ID != 2 {
		t.Fatalf("got %d, want the one that is done", got.ID)
	}
	if got, ok := latestRun([]store.Run{run(4, "logs", false)}, "nas", "logs"); !ok || got.ID != 4 {
		t.Fatalf("got %d, want the one under way", got.ID)
	}
}

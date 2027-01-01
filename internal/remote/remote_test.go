package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ryoku-dev/ryoport/internal/xdg"
)

func TestCheckApp(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer ok.Close()
	if status := checkApp(context.Background(), "h", App{Name: "svc", URL: ok.URL}); status.State != "up" || status.Code != 200 {
		t.Fatalf("reachable 200: want up/200, got %s/%d", status.State, status.Code)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(503) }))
	defer bad.Close()
	if status := checkApp(context.Background(), "h", App{Name: "svc", URL: bad.URL}); status.State != "warn" || status.Code != 503 {
		t.Fatalf("answering 503: want warn/503, got %s/%d", status.State, status.Code)
	}
	gone := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := gone.URL
	gone.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if status := checkApp(ctx, "h", App{Name: "svc", URL: url}); status.State != "down" {
		t.Fatalf("unreachable: want down, got %s", status.State)
	}
}

// Each check has a client of its own, so a connection it leaves open is never
// used again and stays on the server.
func TestChecksCloseTheirConnections(t *testing.T) {
	var mutex sync.Mutex
	opened, open := 0, 0
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(`{"data":[]}`))
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		mutex.Lock()
		defer mutex.Unlock()
		switch state {
		case http.StateNew:
			opened++
			open++
		case http.StateClosed:
			open--
		}
	}
	server.Start()
	defer server.Close()
	for name, check := range map[string]func() error{
		"web app": func() error {
			if status := checkApp(context.Background(), "h", App{Name: "svc", URL: server.URL}); status.State != "up" {
				return fmt.Errorf("state %s", status.State)
			}
			return nil
		},
		"proxmox": func() error {
			_, err := pveDo(context.Background(), PVE{URL: server.URL, Token: "t"}, http.MethodGet, "/")
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutex.Lock()
			opened, open = 0, 0
			mutex.Unlock()
			if err := check(); err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
				mutex.Lock()
				total, left := opened, open
				mutex.Unlock()
				if total == 1 && left == 0 {
					return
				}
				if time.Now().After(deadline) {
					t.Fatalf("opened %d connections, %d still open", total, left)
				}
			}
		})
	}
}

func TestPVEGuests(t *testing.T) {
	const body = `{"data":[
		{"vmid":200,"name":"ct","status":"running","node":"pve","type":"lxc","cpu":0.1,"mem":100,"maxmem":1000,"uptime":50},
		{"vmid":100,"name":"vm","status":"stopped","node":"pve","type":"qemu","maxmem":2000},
		{"id":"node/pve","node":"pve","type":"node"},
		{"id":"storage/local","type":"storage"}
	]}`
	var gotAuth, gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		gotAuth, gotPath = request.Header.Get("Authorization"), request.URL.Path
		_, _ = writer.Write([]byte(body))
	}))
	defer server.Close()
	setTestHome(t)
	if err := writeSidecar(map[string]meta{"lab": {Pve: &PVE{URL: server.URL, Token: "ryoport@pve!hub=secret"}}}); err != nil {
		t.Fatal(err)
	}
	guests, err := New().PVEGuests(context.Background(), "lab")
	if err != nil {
		t.Fatal(err)
	}
	if len(guests) != 2 || guests[0].VMID != 100 || guests[1].VMID != 200 {
		t.Fatalf("filtered guests = %+v", guests)
	}
	if guests[0].Type != "qemu" || guests[1].Type != "lxc" {
		t.Fatalf("types wrong: %s,%s", guests[0].Type, guests[1].Type)
	}
	if gotAuth != "PVEAPIToken=ryoport@pve!hub=secret" {
		t.Fatalf("auth header wrong: %q", gotAuth)
	}
	if gotPath != "/api2/json/cluster/resources" {
		t.Fatalf("path wrong: %q", gotPath)
	}
}

func TestPVEAction(t *testing.T) {
	var gotMethod, gotPath, gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		gotMethod, gotPath, gotAuth = request.Method, request.URL.Path, request.Header.Get("Authorization")
		_, _ = writer.Write([]byte(`{"data":"UPID:pve:0"}`))
	}))
	defer server.Close()
	setTestHome(t)
	if err := writeSidecar(map[string]meta{"lab": {Pve: &PVE{URL: server.URL, Token: "u@pam!t=s"}}}); err != nil {
		t.Fatal(err)
	}
	if err := New().PVEAction(context.Background(), "lab", "pve", "qemu", 100, "start"); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost || gotPath != "/api2/json/nodes/pve/qemu/100/status/start" || gotAuth != "PVEAPIToken=u@pam!t=s" {
		t.Fatalf("request = %s %s %q", gotMethod, gotPath, gotAuth)
	}
}

func TestPVEValidNode(t *testing.T) {
	for _, value := range []string{"pve", "pve-1", "node.dc1", "n_2"} {
		if !validHost(value) {
			t.Fatalf("%q should be valid", value)
		}
	}
	for _, value := range []string{"", "pve/..", "a b", "n;rm", "../x"} {
		if validHost(value) {
			t.Fatalf("%q should be rejected", value)
		}
	}
}

func TestProbeErrorNeedAuth(t *testing.T) {
	cases := []struct {
		stderr      string
		usePassword bool
		wantMessage string
		wantAuth    bool
	}{
		{"Permission denied (publickey,password).", false, "authentication required", true},
		{"Too many authentication failures", false, "authentication required", true},
		{"Permission denied, please try again.", true, "saved password rejected", false},
		{"Host key verification failed.", false, "host key changed (known_hosts)", false},
		{"ssh: connect to host 10.0.0.1 port 22: No route to host", false, "ssh: connect to host 10.0.0.1 port 22: No route to host", false},
		{"no such identity: /home/u/.ssh/id_rsa: No such file or directory\r\n", false, "exit status 255", false},
		{"ssh: connect to host box port 22: Connection refused\nWarning: Permanently added 'box' (ED25519) to the list of known hosts.\n", false, "ssh: connect to host box port 22: Connection refused", false},
	}
	for _, test := range cases {
		message, auth := probeError(context.Background(), errors.New("exit status 255"), test.stderr, test.usePassword)
		if message != test.wantMessage || auth != test.wantAuth {
			t.Errorf("probeError(%q, %v) = (%q, %v), want (%q, %v)", test.stderr, test.usePassword, message, auth, test.wantMessage, test.wantAuth)
		}
	}
}

// The ssh that stays behind for the next connections can hold the output of a
// check that is over, and a stuck server must not hold up the others.
func TestProbeEndsWhenItsTimeIsUp(t *testing.T) {
	bin := filepath.Join(setTestHome(t), "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	ssh := "#!/bin/sh\necho 'no such identity: /home/u/.ssh/id_rsa: No such file or directory' >&2\nsleep 8 &\nexec sleep 8\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(ssh), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	checks := map[string]func(context.Context) string{
		"probe": func(ctx context.Context) string { return probeOne(ctx, "stuck", nil, "").Error },
		"files": func(ctx context.Context) string { return establishControl(ctx, connectionPlan{alias: "stuck"}).Error() },
	}
	for name, check := range checks {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			defer cancel()
			start := time.Now()
			if message := check(ctx); message != "timed out" {
				t.Errorf("error = %q, want timed out", message)
			}
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("returned after %s", took)
			}
		})
	}
}

// ssh passes on how the script ended, and its last line may be about a tool the
// server does not have. That is not a failed sign-in.
func TestProbeTakesAServerWithoutOptionalTools(t *testing.T) {
	bin := filepath.Join(setTestHome(t), "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\nPATH=/nonexistent exec /bin/sh -s\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if probe := probeOne(context.Background(), "bare", nil, ""); !probe.OK {
		t.Fatalf("probe failed: %q", probe.Error)
	}
}

func TestSharedAliasPasswordPlanningAndProbeGroups(t *testing.T) {
	aliases := []string{"ally", "prowl", "other"}
	endpoints := map[string]sshEndpoint{
		"ally":  {User: "neur0map", Host: "192.168.110.8", Port: 22},
		"prowl": {User: "neur0map", Host: "192.168.110.8", Port: 22},
		"other": {User: "nero", Host: "192.168.110.9", Port: 22},
	}
	plans := buildConnectionPlans(aliases, endpoints, map[string]bool{"ally": true})
	if plans[0].passwordAlias != "ally" || plans[1].passwordAlias != "ally" {
		t.Fatalf("shared password plans = %#v", plans)
	}
	if plans[2].passwordAlias != "" {
		t.Fatalf("unrelated alias borrowed password from %q", plans[2].passwordAlias)
	}
	groups := connectionGroups(plans)
	if len(groups) != 2 || len(groups[0]) != 2 || groups[0][0] != 0 || groups[0][1] != 1 {
		t.Fatalf("connection groups = %#v", groups)
	}
	setTestHome(t)
	wrapped, err := withPasswordAlias(plans[1].passwordAlias, []string{"ssh", "prowl"})
	if err != nil {
		t.Fatal(err)
	}
	if len(wrapped) < 6 || wrapped[3] != "RYOPORT_ALIAS=ally" {
		t.Fatalf("shared password environment = %#v", wrapped)
	}
}

func TestParseTunnelSpec(t *testing.T) {
	valid := map[string][2]string{
		"L:15432:127.0.0.1:22":         {"local", "15432:127.0.0.1:22"},
		"R:localhost:8080:web.home:80": {"remote", "localhost:8080:web.home:80"},
		"D:1080":                       {"dynamic", "1080"},
		"D:127.0.0.1:1080":             {"dynamic", "127.0.0.1:1080"},
	}
	for spec, want := range valid {
		kind, arg, err := ParseTunnelSpec(spec)
		if err != nil || kind != want[0] || arg != want[1] {
			t.Errorf("ParseTunnelSpec(%q) = %q, %q, %v", spec, kind, arg, err)
		}
	}
	for _, spec := range []string{"", "X:22", "L:22:host", "L:0:host:22", "L:22:bad;host:80", "D:65536", "D:host:1:2"} {
		if _, _, err := ParseTunnelSpec(spec); err == nil {
			t.Errorf("ParseTunnelSpec(%q) accepted", spec)
		}
	}
}

func TestAliasWithPlusCanBeSavedListedAndRemoved(t *testing.T) {
	home := setTestHome(t)
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	ssh := "#!/bin/sh\nprintf 'hostname mail.example\\nuser tester\\nport 22\\n'\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(ssh), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	manager := New()
	const alias = "mail+work"
	if err := manager.Save(HostInput{Alias: alias, HostName: "mail.example", User: "tester", Port: 22}); err != nil {
		t.Fatal(err)
	}
	hosts, err := manager.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 1 || hosts[0].Alias != alias {
		t.Fatalf("hosts = %#v, want alias %q", hosts, alias)
	}
	if err := manager.Remove(alias); err != nil {
		t.Fatal(err)
	}
	hosts, err = manager.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 0 {
		t.Fatalf("hosts after remove = %#v, want none", hosts)
	}
}

// This asks the real client, which lists the keys it tries by itself as if they
// were chosen.
func TestOnlyAChosenKeyIsSavedAndUsed(t *testing.T) {
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("no ssh here")
	}
	home := setTestHome(t)
	bin := filepath.Join(home, "bin")
	for _, dir := range []string{bin, xdg.SSHDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// ssh reads the account's own config whatever $HOME says
	wrapper := fmt.Sprintf("#!/bin/sh\nexec %s -F %s \"$@\"\n", ssh, xdg.SSHManaged())
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(wrapper), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, name := range []string{"made", "other"} {
		if err := os.WriteFile(filepath.Join(xdg.SSHDir(), name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	manager := New()
	save := func(key string) {
		t.Helper()
		if err := manager.Save(HostInput{Alias: "box", HostName: "box.home", User: "tester", Port: 2222, IdentityFile: key}); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct{ saved, put, want string }{
		{"", "", ""},
		{"~/.ssh/other", "", "~/.ssh/other"},
		{"", "~/.ssh/made.pub", "~/.ssh/made"},
		{"~/.ssh/gone", "~/.ssh/made.pub", "~/.ssh/made"},
		{"~/.ssh/other", "~/.ssh/made.pub", "~/.ssh/other"},
		{"~/.ssh/%h", "~/.ssh/made.pub", "~/.ssh/%h"},
		{"", "~/.ssh/agent-only.pub", ""},
	} {
		save(test.saved)
		if test.put != "" {
			if err := manager.UseKey("box", test.put); err != nil {
				t.Fatal(err)
			}
		}
		host := buildHost(context.Background(), "box", nil)
		if host.IdentityFile != test.want || host.HostName != "box.home" || host.User != "tester" || host.Port != 2222 {
			t.Errorf("saved with %q, then put %q: %+v, want key %q", test.saved, test.put, host, test.want)
		}
	}
	if err := manager.UseKey("box", "~/.ssh/a b.pub"); err == nil {
		t.Error("a name that breaks the SSH config was taken")
	}
	before, _ := os.ReadFile(xdg.SSHManaged())
	if err := manager.UseKey("elsewhere", "~/.ssh/made.pub"); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(xdg.SSHManaged()); string(after) != string(before) {
		t.Errorf("a server Ryoport does not manage was written:\n%s", after)
	}
}

func TestConnectCommandUsesResolvedTerminal(t *testing.T) {
	tests := []struct {
		name        string
		executables []string
		want        string
	}{
		{name: "kitty direct", executables: []string{"kitty"}, want: "kitten"},
		{name: "xdg terminal exec", executables: []string{"xdg-terminal-exec", "kitty"}, want: "ssh"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			home := setTestHome(t)
			bin := filepath.Join(home, "bin")
			if err := os.MkdirAll(bin, 0o700); err != nil {
				t.Fatal(err)
			}
			for _, name := range test.executables {
				if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", bin)
			t.Setenv("TERMINAL", "")
			command := New().ConnectCommand("mail+work")
			if len(command) == 0 || command[0] != test.want {
				t.Fatalf("ConnectCommand = %v, want %s command", command, test.want)
			}
		})
	}
}

func TestTunnelWritesAndPruningDoNotLoseRecords(t *testing.T) {
	setTestHome(t)
	manager := New()
	manager.tunnelAlive = func(pid int) bool { return pid > 0 }
	if err := writeTunnels([]Tunnel{{ID: "dead", Alias: "old", Pid: 0}}); err != nil {
		t.Fatal(err)
	}

	const count = 64
	start := make(chan struct{})
	errs := make(chan error, count+1)
	var workers sync.WaitGroup
	workers.Add(count + 1)
	for i := 1; i <= count; i++ {
		go func(pid int) {
			defer workers.Done()
			<-start
			errs <- manager.recordTunnel(Tunnel{ID: fmt.Sprintf("tunnel-%d", pid), Alias: "mail+work", Pid: pid})
		}(i)
	}
	go func() {
		defer workers.Done()
		<-start
		for range count {
			_, err := manager.Tunnels("")
			if err != nil {
				errs <- err
				return
			}
		}
		errs <- nil
	}()
	close(start)
	workers.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	tunnels, err := manager.Tunnels("")
	if err != nil {
		t.Fatal(err)
	}
	if len(tunnels) != count {
		t.Fatalf("tunnel count = %d, want %d", len(tunnels), count)
	}
	seen := make(map[string]bool, count)
	for _, tunnel := range tunnels {
		seen[tunnel.ID] = true
	}
	for i := 1; i <= count; i++ {
		id := fmt.Sprintf("tunnel-%d", i)
		if !seen[id] {
			t.Errorf("missing %s", id)
		}
	}
}

func TestSaveRemoveManagedInclude(t *testing.T) {
	setTestHome(t)
	manager := New()
	input := HostInput{Alias: "alpha", HostName: "alpha.home", User: "nero", Port: 2222, IdentityFile: "~/.ssh/id_alpha", ProxyJump: "jump", Group: "Lab", Tags: []string{}, Notes: "note", Pinned: true, Watch: []string{"sshd.service"}}
	wantStanza := "Host alpha\n    HostName alpha.home\n    User nero\n    Port 2222\n    ControlMaster auto\n    ControlPath " + xdg.SSHControlPath() + "\n    ControlPersist 60\n    IdentityFile ~/.ssh/id_alpha\n    ProxyJump jump"
	if got := strings.Join(HostStanzaLines(input), "\n"); got != wantStanza {
		t.Fatalf("HostStanzaLines() = %q, want %q", got, wantStanza)
	}
	if err := manager.Save(input); err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(xdg.SSHConfig())
	if err != nil {
		t.Fatal(err)
	}
	if string(config) != "Include config.d/*\n" {
		t.Fatalf("config = %q", config)
	}
	managed, err := os.ReadFile(xdg.SSHManaged())
	if err != nil {
		t.Fatal(err)
	}
	wantManaged := "# Managed by ryoport. Do not edit; use the ryoport app or `ryossh add`/`ryossh remove`.\n\n" + wantStanza + "\n\n"
	if string(managed) != wantManaged {
		t.Fatalf("managed include:\n%s\nwant:\n%s", managed, wantManaged)
	}
	remoteBytes, err := os.ReadFile(xdg.RemotesFile())
	if err != nil {
		t.Fatal(err)
	}
	wantSidecar := "{\n  \"alpha\": {\n    \"group\": \"Lab\",\n    \"tags\": [],\n    \"notes\": \"note\",\n    \"pinned\": true,\n    \"watch\": [\n      \"sshd.service\"\n    ],\n    \"apps\": null\n  }\n}\n"
	if string(remoteBytes) != wantSidecar {
		t.Fatalf("remotes.json:\n%s\nwant:\n%s", remoteBytes, wantSidecar)
	}
	if err := manager.Remove("alpha"); err != nil {
		t.Fatal(err)
	}
	managed, _ = os.ReadFile(xdg.SSHManaged())
	if string(managed) != "# Managed by ryoport. Do not edit; use the ryoport app or `ryossh add`/`ryossh remove`.\n\n" {
		t.Fatalf("managed after remove = %q", managed)
	}
	remoteBytes, _ = os.ReadFile(xdg.RemotesFile())
	if string(remoteBytes) != "{}\n" {
		t.Fatalf("remotes after remove = %q", remoteBytes)
	}
}

func TestProbeJSONShapes(t *testing.T) {
	success, err := json.Marshal(Probe{Alias: "h", OK: true, TopProcs: []string{}, Services: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"cpuPercent":0`, `"memTotalKb":0`, `"topProcs":[]`, `"services":{}`} {
		if !strings.Contains(string(success), field) {
			t.Errorf("success JSON %s lacks %s", success, field)
		}
	}
	failure, err := json.Marshal(Probe{Alias: "h", Error: "down"})
	if err != nil {
		t.Fatal(err)
	}
	if string(failure) != `{"alias":"h","ok":false,"error":"down","needAuth":false}` {
		t.Fatalf("failure JSON = %s", failure)
	}
}

func setTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	return home
}

// What ssh says about a tunnel it can't open has to reach the reader. This asks
// the real client, about a port of this computer that nothing listens on.
func TestOpenTunnelSaysWhatSSHSaid(t *testing.T) {
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("no ssh here")
	}
	setTestHome(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	dir := t.TempDir()
	config := fmt.Sprintf("Host box\n  HostName 127.0.0.1\n  Port %d\n", port)
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	// ssh reads the account's own config whatever $HOME says
	wrapper := fmt.Sprintf("#!/bin/sh\nexec %s -F %s/config \"$@\"\n", ssh, dir)
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(wrapper), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	_, err = New().OpenTunnel("box", "L:15432:127.0.0.1:5432")
	if err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("error = %v, want ssh's own words", err)
	}
}

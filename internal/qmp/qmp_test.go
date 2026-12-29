package qmp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestHMPParsers(t *testing.T) {
	reply := "\x1b[2KVM status: paused\r\n(qemu)"
	clean := ansi.ReplaceAllString(reply, "")
	if got := parseStatus(clean); got != "paused" {
		t.Fatalf("parseStatus() = %q", got)
	}
	if got, ok := parseBalloon("balloon: actual=4096"); !ok || got != 4096 {
		t.Fatalf("parseBalloon() = %d, %v", got, ok)
	}
	want := []int{411, 412}
	if got := parseCPUs("CPU #0: thread_id=411\nCPU #1: thread_id=412"); !reflect.DeepEqual(got, want) {
		t.Fatalf("parseCPUs() = %v, want %v", got, want)
	}
}

func TestCollectFakeMonitor(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "monitor.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	served := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			served <- err
			return
		}
		defer conn.Close()
		if _, err = conn.Write([]byte("QEMU 9.0 monitor\r\n(qemu)")); err != nil {
			served <- err
			return
		}
		scanner := bufio.NewScanner(conn)
		for scanner.Scan() {
			var response string
			switch scanner.Text() {
			case "info status":
				response = "\x1b[2KVM status: running\r\n(qemu)"
			case "info balloon":
				response = "balloon: actual=2048\r\n(qemu)"
			case "info cpus":
				response = "CPU #0: thread_id=101\r\nCPU #1: thread_id=102\r\n(qemu)"
			default:
				response = "unknown command\r\n(qemu)"
			}
			if _, err = conn.Write([]byte(response)); err != nil {
				served <- err
				return
			}
			if scanner.Text() == "info cpus" {
				served <- nil
				return
			}
		}
		served <- scanner.Err()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stats, err := Collect(ctx, socket, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !stats.Running || stats.Status != "running" {
		t.Fatalf("unexpected status: %+v", stats)
	}
	if stats.BalloonMB == nil || *stats.BalloonMB != 2048 {
		t.Fatalf("balloon = %v", stats.BalloonMB)
	}
	if stats.VCPUs == nil || *stats.VCPUs != 2 || stats.VCPUTIDs == nil || !reflect.DeepEqual(*stats.VCPUTIDs, []int{101, 102}) {
		t.Fatalf("unexpected cpu data: %+v", stats)
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
}

func TestCollectMissingMonitorCompatibilityJSON(t *testing.T) {
	stats, err := Collect(context.Background(), filepath.Join(t.TempDir(), "missing.sock"), "", "")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"running":false}` {
		t.Fatalf("JSON = %s", data)
	}
}

// A machine without quickemu's first controller for USB still gets the device
// on the second, and one with neither says why.
func TestUSBFindsAController(t *testing.T) {
	for _, c := range []struct {
		bus string
		ok  bool
	}{{"hostpass", true}, {"spicepass", true}, {"none", false}} {
		socket := filepath.Join(t.TempDir(), "m.sock")
		listener, err := net.Listen("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
			_, _ = conn.Write([]byte("QEMU 11 monitor\r\n(qemu) "))
			for scanner := bufio.NewScanner(conn); scanner.Scan(); {
				reply := "Error: Bus '" + c.bus + "' not found\r\n(qemu) "
				if scanner.Text() == "device_add usb-host,bus="+c.bus+".0,vendorid=0x1050,productid=0x0407,id=ryoport-1050-0407" {
					reply = "\r\n(qemu) "
				}
				_, _ = conn.Write([]byte(reply))
			}
		}()
		if err := USB(context.Background(), socket, "1050:0407", true); (err == nil) != c.ok {
			t.Errorf("%s: %v", c.bus, err)
		}
		listener.Close()
	}
}

// A long machine name puts its sockets past the 107 bytes an address holds.
func TestLongSocketPaths(t *testing.T) {
	long := filepath.Join(t.TempDir(), strings.Repeat("windows-11-", 10))
	short, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(short)
	if err := os.Mkdir(long, 0o700); err != nil {
		t.Fatal(err)
	}
	// QEMU binds them from its own folder; a test moves them there
	serve := func(name, hello string, reply func(line string) string) string {
		t.Helper()
		listener, err := net.Listen("unix", filepath.Join(short, name))
		if err != nil {
			t.Fatal(err)
		}
		listener.(*net.UnixListener).SetUnlinkOnClose(false)
		t.Cleanup(func() { listener.Close() })
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
			fmt.Fprint(conn, hello)
			for lines := bufio.NewScanner(conn); lines.Scan(); {
				fmt.Fprint(conn, reply(lines.Text()))
			}
		}()
		if err := os.Rename(filepath.Join(short, name), filepath.Join(long, name)); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(long, name)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	monitor := serve("monitor", "(qemu) ", func(string) string { return "(qemu) " })
	if err := Tell(ctx, monitor, 0, "sendkey ret"); err != nil {
		t.Fatal(err)
	}
	agent := serve("agent", "", func(line string) string {
		var asked struct {
			Arguments struct{ ID int }
		}
		_ = json.Unmarshal([]byte(line), &asked)
		if strings.Contains(line, "guest-sync") {
			return fmt.Sprintf("{\"return\": %d}\n", asked.Arguments.ID)
		}
		return `{"return": {"pretty-name": "Guest OS"}}` + "\n"
	})
	if _, name := qgaInfo(ctx, agent); name != "Guest OS" {
		t.Fatalf("the agent said %q", name)
	}
}

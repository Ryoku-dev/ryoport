package qmp

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func ppm(width, height int, at func(x, y int) byte) string {
	var b strings.Builder
	fmt.Fprintf(&b, "P6\n%d %d\n255\n", width, height)
	for y := range height {
		for x := range width {
			b.Write([]byte{at(x, y), 0, 9})
		}
	}
	return b.String()
}

func TestDecodeScreen(t *testing.T) {
	picture, err := DecodeScreen(strings.NewReader(ppm(3, 2, func(x, y int) byte { return byte(10*x + y) })))
	if err != nil || picture.Rect.Dx() != 3 || picture.Rect.Dy() != 2 {
		t.Fatalf("picture = %v, %v", picture, err)
	}
	if got := picture.RGBAAt(2, 1); got.R != 21 || got.B != 9 || got.A != 255 {
		t.Fatalf("pixel = %v", got)
	}
	if picture, err := DecodeScreen(strings.NewReader(ppm(4, 4, func(int, int) byte { return 0 }))); err != nil || picture != nil {
		t.Fatalf("a blank screen gives %v, %v", picture, err)
	}
	if picture, err := DecodeScreen(strings.NewReader(ppm(2560, 4, func(x, _ int) byte { return byte(x) }))); err != nil || picture.Rect.Dx() != screenWidth {
		t.Fatalf("a wide screen gives %v, %v", picture.Rect, err)
	}
	for _, bad := range []string{"", "P5\n1 1\n255\n0", "P6\n9 9\n255\nshort", "P6\n99999 1\n255\n"} {
		if _, err := DecodeScreen(strings.NewReader(bad)); err == nil {
			t.Fatalf("%q read as a screen", bad)
		}
	}
}

func TestScreenReadsWhatTheMonitorWrites(t *testing.T) {
	dir := t.TempDir()
	socket, file := filepath.Join(dir, "m.sock"), filepath.Join(dir, "a b.ppm")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		fmt.Fprint(conn, "QEMU 10 monitor\r\n(qemu) ")
		line, _ := bufio.NewReader(conn).ReadString('\n')
		if strings.TrimSpace(line) == `screendump "`+file+`"` {
			_ = os.WriteFile(file, []byte(ppm(4, 4, func(x, y int) byte { return byte(x * y) })), 0o600)
		}
		fmt.Fprint(conn, "\r\n(qemu) ")
	}()
	picture, err := Screen(context.Background(), socket, file)
	if err != nil || picture == nil {
		t.Fatalf("Screen = %v, %v", picture, err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("the picture of the screen stays on disk")
	}
}

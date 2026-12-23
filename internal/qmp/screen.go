package qmp

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

// screenWidth is as wide as a picture of a screen is kept.
const screenWidth = 1280

// Screen takes a picture of what the machine shows. QEMU writes it to file,
// which is read and removed. It is nil while the screen is one flat colour: a
// blanked screen says nothing.
func Screen(ctx context.Context, monitorSock, file string) (*image.RGBA, error) {
	return shoot(ctx, monitorSock, file, DecodeScreen)
}

// FullScreen is Screen at its own size, also when it is blank.
func FullScreen(ctx context.Context, monitorSock, file string) (*image.RGBA, error) {
	return shoot(ctx, monitorSock, file, func(r io.Reader) (*image.RGBA, error) {
		picture, _, err := decodePPM(r)
		return picture, err
	})
}

func shoot(ctx context.Context, monitorSock, file string, decode func(io.Reader) (*image.RGBA, error)) (*image.RGBA, error) {
	if strings.ContainsAny(file, "\"\n") {
		return nil, errors.New("bad file name for a screen")
	}
	m, err := dialMonitor(ctx, monitorSock)
	if err != nil {
		return nil, fmt.Errorf("monitor: %w", err)
	}
	defer m.close()
	defer os.Remove(file)
	if _, err := m.cmd(ctx, `screendump "`+file+`"`); err != nil {
		return nil, fmt.Errorf("monitor: %w", err)
	}
	// the prompt can come back before the last of the file is written
	for try := 0; ; try++ {
		picture, err := readScreen(file, decode)
		if err == nil || try == 5 {
			return picture, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(60 * time.Millisecond):
		}
	}
}

func readScreen(file string, decode func(io.Reader) (*image.RGBA, error)) (*image.RGBA, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return decode(bufio.NewReaderSize(f, 1<<16))
}

// screenMost is more than any screen has: a picture from elsewhere must not
// claim all of the memory.
const screenMost = 7680 * 4320

// DecodeScreen reads a picture of a screen as QEMU writes it, or the PNG some
// make of it. It is nil for one flat colour.
func DecodeScreen(from io.Reader) (*image.RGBA, error) {
	r := bufio.NewReaderSize(from, 1<<16)
	if magic, _ := r.Peek(4); string(magic) != "\x89PNG" {
		picture, flat, err := decodePPM(r)
		if err != nil {
			return nil, err
		}
		return fitting(picture, flat), nil
	}
	head, _ := r.Peek(1 << 12)
	if size, err := png.DecodeConfig(bytes.NewReader(head)); err != nil || size.Width*size.Height > screenMost {
		return nil, errors.New("not a screen")
	}
	shown, err := png.Decode(r)
	if err != nil {
		return nil, err
	}
	picture := image.NewRGBA(shown.Bounds().Sub(shown.Bounds().Min))
	draw.Copy(picture, image.Point{}, shown, shown.Bounds(), draw.Src, nil)
	flat := true
	for i := 4; i < len(picture.Pix) && flat; i += 4 {
		flat = [4]byte(picture.Pix[i:i+4]) == [4]byte(picture.Pix[:4])
	}
	return fitting(picture, flat), nil
}

// fitting is picture made smaller when it is wide, and nil when it is flat.
func fitting(picture *image.RGBA, flat bool) *image.RGBA {
	size := picture.Rect.Size()
	switch {
	case flat:
		return nil
	case size.X <= screenWidth:
		return picture
	}
	small := image.NewRGBA(image.Rect(0, 0, screenWidth, max(1, size.Y*screenWidth/size.X)))
	draw.ApproxBiLinear.Scale(small, small.Rect, picture, picture.Rect, draw.Src, nil)
	return small
}

// decodePPM reads QEMU's plain P6 picture, and says whether it is one flat
// colour.
func decodePPM(r io.Reader) (*image.RGBA, bool, error) {
	var magic string
	var width, height, most int
	if _, err := fmt.Fscan(r, &magic, &width, &height, &most); err != nil {
		return nil, false, err
	}
	if magic != "P6" || most != 255 || width < 1 || height < 1 || width > 16384 || height > 16384 || width*height > screenMost {
		return nil, false, fmt.Errorf("not a screen: %s %dx%d", magic, width, height)
	}
	if _, err := io.ReadFull(r, make([]byte, 1)); err != nil {
		return nil, false, err
	}
	row, picture, flat := make([]byte, 3*width), image.NewRGBA(image.Rect(0, 0, width, height)), true
	var first [3]byte
	for y := range height {
		if _, err := io.ReadFull(r, row); err != nil {
			return nil, false, err
		}
		if y == 0 {
			first = [3]byte(row[:3])
		}
		out := picture.Pix[y*picture.Stride:]
		for x := range width {
			px := [3]byte(row[3*x : 3*x+3])
			flat = flat && px == first
			out[4*x], out[4*x+1], out[4*x+2], out[4*x+3] = px[0], px[1], px[2], 255
		}
	}
	return picture, flat, nil
}

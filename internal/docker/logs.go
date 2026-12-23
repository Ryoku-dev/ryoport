package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// LogLine is one line a container wrote.
type LogLine struct {
	Time   time.Time `json:"time"`
	Stderr bool      `json:"stderr,omitempty"`
	Text   string    `json:"text"`
}

const (
	logsTimeout  = 15 * time.Second
	maxLogTail   = 5000
	maxLineBytes = 64 << 10
)

// Logs returns the last tail lines with their timestamps. tty must match the
// container's own setting: without a terminal the engine frames every write
// with an 8 byte header naming its stream; with one the bytes come raw.
//
// since asks only for lines written after it, so a poll does not read the
// whole tail again; the zero time reads the tail.
func (c *Client) Logs(ctx context.Context, name string, tail int, tty bool, since time.Time) ([]LogLine, error) {
	if tail <= 0 || tail > maxLogTail {
		tail = maxLogTail
	}
	query := url.Values{"stdout": {"1"}, "stderr": {"1"}, "timestamps": {"1"}, "tail": {strconv.Itoa(tail)}}
	if !since.IsZero() {
		query.Set("since", fmt.Sprintf("%d.%09d", since.Unix(), since.Nanosecond()))
	}
	ctx, cancel := context.WithTimeout(ctx, logsTimeout)
	defer cancel()
	response, err := c.send(ctx, http.MethodGet, containerPath(name, "/logs"), query)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if err := checkStatus(response); err != nil {
		return nil, err
	}
	body := io.LimitReader(response.Body, readLimit)
	var lines []LogLine
	if tty {
		lines, err = rawLines(body, false)
	} else {
		lines, err = demuxLines(body)
	}
	if err != nil {
		return nil, err
	}
	// The engine's since includes the instant itself, and some releases
	// round it down to the second.
	lines = slices.DeleteFunc(lines, func(line LogLine) bool { return !since.IsZero() && !line.Time.After(since) })
	if len(lines) > tail {
		lines = lines[len(lines)-tail:]
	}
	return lines, nil
}

func rawLines(r io.Reader, stderr bool) ([]LogLine, error) {
	var out []LogLine
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 4096), maxLineBytes)
	for scanner.Scan() {
		out = append(out, parseLogLine(scanner.Text(), stderr))
	}
	return out, scanner.Err()
}

// demuxLines splits the engine's multiplexed stream. A frame is one write,
// not one line: a line can span frames and a frame can hold several lines,
// so each stream keeps its own unfinished line.
func demuxLines(r io.Reader) ([]LogLine, error) {
	var out []LogLine
	var pending [3]bytes.Buffer
	header := make([]byte, 8)
	flush := func(stream int, final bool) {
		buffer := &pending[stream]
		for {
			end := bytes.IndexByte(buffer.Bytes(), '\n')
			if end < 0 {
				if final && buffer.Len() > 0 {
					out = append(out, parseLogLine(buffer.String(), stream == 2))
					buffer.Reset()
				}
				return
			}
			line := buffer.Next(end + 1)
			out = append(out, parseLogLine(string(line[:end]), stream == 2))
		}
	}
	for {
		if _, err := io.ReadFull(r, header); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				break
			}
			return nil, err
		}
		stream := int(header[0])
		if stream > 2 {
			return nil, errors.New("the engine's log stream is not framed as expected")
		}
		size := binary.BigEndian.Uint32(header[4:])
		if _, err := io.CopyN(&pending[stream], r, int64(size)); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		flush(stream, false)
	}
	flush(1, true)
	flush(2, true)
	return out, nil
}

func parseLogLine(text string, stderr bool) LogLine {
	text = strings.TrimSuffix(text, "\r")
	line := LogLine{Stderr: stderr, Text: text}
	stamp, rest, found := strings.Cut(text, " ")
	if !found {
		stamp, rest = text, ""
	}
	if at, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
		line.Time, line.Text = at, rest
	}
	return line
}

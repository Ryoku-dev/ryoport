// Package docker talks to a Docker Engine API over its unix socket with
// nothing but net/http. Podman's Docker-compatible API answers the same
// requests, so one client serves both engines.
package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// maxAPI is the newest API version the client asks for. Every field it reads
// exists from 1.41 (Podman's compat level) up, and Docker 29 still accepts it,
// so pinning keeps a future engine's new defaults from changing the answers.
const maxAPI = "1.47"

const (
	requestTimeout = 10 * time.Second
	readLimit      = 8 << 20
)

// Client talks to one engine socket. It is safe for concurrent use.
type Client struct {
	socket string
	prefix string
	http   *http.Client
}

// Version is what the engine says about itself.
type Version struct {
	Engine        Engine
	Version       string
	APIVersion    string
	MinAPIVersion string
	OS            string
	Arch          string
}

// APIError is an answer the engine refused, with its own message.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return http.StatusText(e.Status)
	}
	return e.Message
}

// NotFound reports whether err says the container does not exist.
func NotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound
}

// ProblemOf names why a request could not reach the engine at all, or
// ProblemNone when it did and the engine answered (even with an error).
func ProblemOf(err error) Problem {
	switch {
	case err == nil:
		return ProblemNone
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return ProblemPermission
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.ENOENT), errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return ProblemNotRunning
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return ProblemNotRunning
	}
	return ProblemNone
}

func newClient(socket, prefix string) *Client {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", socket)
		},
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     30 * time.Second,
		DisableCompression:  true,
	}
	return &Client{socket: socket, prefix: prefix, http: &http.Client{Transport: transport}}
}

// Dial pings the engine behind socket, settles the API version both sides
// speak and reads what the engine is.
func Dial(ctx context.Context, socket string) (*Client, Version, error) {
	probe := newClient(socket, "")
	apiVersion, podman, err := probe.ping(ctx)
	if err != nil {
		return nil, Version{}, err
	}
	client := probe
	if apiVersion != "" {
		client = newClient(socket, "/v"+lowerVersion(apiVersion, maxAPI))
	}
	version, err := client.version(ctx)
	if err != nil {
		return nil, Version{}, err
	}
	if podman {
		version.Engine = EnginePodman
	}
	return client, version, nil
}

// Socket is the path the client dials.
func (c *Client) Socket() string { return c.socket }

func (c *Client) ping(ctx context.Context) (apiVersion string, podman bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	response, err := c.send(ctx, http.MethodGet, "/_ping", nil)
	if err != nil {
		return "", false, err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1024))
	if response.StatusCode != http.StatusOK {
		return "", false, &APIError{Status: response.StatusCode, Message: "The engine did not answer its ping"}
	}
	podman = response.Header.Get("Libpod-Api-Version") != "" || strings.HasPrefix(response.Header.Get("Server"), "Libpod")
	return response.Header.Get("Api-Version"), podman, nil
}

func (c *Client) version(ctx context.Context) (Version, error) {
	var raw struct {
		Version       string
		APIVersion    string `json:"ApiVersion"`
		MinAPIVersion string `json:"MinAPIVersion"`
		Os            string
		Arch          string
		Components    []struct {
			Name    string
			Version string
		}
	}
	if err := c.getJSON(ctx, "/version", nil, &raw); err != nil {
		return Version{}, err
	}
	version := Version{Engine: EngineDocker, Version: raw.Version, APIVersion: raw.APIVersion, MinAPIVersion: raw.MinAPIVersion, OS: raw.Os, Arch: raw.Arch}
	for _, component := range raw.Components {
		if strings.Contains(strings.ToLower(component.Name), "podman") {
			version.Engine = EnginePodman
			if component.Version != "" {
				version.Version = component.Version
			}
		}
	}
	return version, nil
}

func (c *Client) send(ctx context.Context, method, path string, query url.Values) (*http.Response, error) {
	target := "http://engine" + c.prefix + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return nil, err
	}
	return c.http.Do(request)
}

// call runs one request under timeout and decodes a JSON answer into out
// when out is not nil. 304 counts as success: the engine was already where
// the request asked it to be.
func (c *Client) call(ctx context.Context, method, path string, query url.Values, timeout time.Duration, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	response, err := c.send(ctx, method, path, query)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if err := checkStatus(response); err != nil {
		return err
	}
	if out == nil || response.StatusCode == http.StatusNoContent || response.StatusCode == http.StatusNotModified {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, readLimit))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, readLimit)).Decode(out); err != nil {
		return fmt.Errorf("read the engine's answer to %s: %w", path, err)
	}
	return nil
}

func (c *Client) getJSON(ctx context.Context, path string, query url.Values, out any) error {
	return c.call(ctx, http.MethodGet, path, query, requestTimeout, out)
}

func checkStatus(response *http.Response) error {
	if response.StatusCode < 300 || response.StatusCode == http.StatusNotModified {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	var message struct {
		Message string `json:"message"`
	}
	text := strings.TrimSpace(string(body))
	if json.Unmarshal(body, &message) == nil && message.Message != "" {
		text = message.Message
	}
	return &APIError{Status: response.StatusCode, Message: sentence(text)}
}

func sentence(text string) string {
	if text == "" {
		return ""
	}
	if first := text[0]; first >= 'a' && first <= 'z' {
		return string(first-'a'+'A') + text[1:]
	}
	return text
}

// lowerVersion returns the older of two "major.minor" API versions.
func lowerVersion(a, b string) string {
	if compareVersion(a, b) <= 0 {
		return a
	}
	return b
}

func compareVersion(a, b string) int {
	aMajor, aMinor := splitVersion(a)
	bMajor, bMinor := splitVersion(b)
	switch {
	case aMajor != bMajor:
		return aMajor - bMajor
	default:
		return aMinor - bMinor
	}
}

func splitVersion(value string) (int, int) {
	major, minor, _ := strings.Cut(strings.TrimPrefix(value, "v"), ".")
	majorNumber, _ := strconv.Atoi(major)
	minorNumber, _ := strconv.Atoi(minor)
	return majorNumber, minorNumber
}

func containerPath(name string, suffix string) string {
	return "/containers/" + url.PathEscape(name) + suffix
}

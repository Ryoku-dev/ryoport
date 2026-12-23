package docker

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// RunSpec is a container to make, in the short forms the run command takes.
type RunSpec struct {
	Image, Name string
	// Ports are "8080:80", Folders "/srv/media:/media" and Env "TZ=Asia/Tokyo".
	Ports, Folders, Env []string
	// Keep starts it again with the computer until it is stopped by hand.
	Keep bool
}

var (
	imagePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]*$`)
	namePattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	portPattern  = regexp.MustCompile(`^([0-9.]+:)?([0-9-]+:)?[0-9-]+(/(tcp|udp))?$`)
	envPattern   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
)

// Check says what has to be put right first, or nothing.
func (r RunSpec) Check() error {
	switch {
	case r.Image == "":
		return errors.New("Give the image to run, such as nginx or postgres:17.")
	case !imagePattern.MatchString(r.Image):
		return errors.New("An image is a name like ghcr.io/owner/app:1.2, without spaces.")
	case r.Name != "" && !namePattern.MatchString(r.Name):
		return errors.New("A name holds letters, numbers, dots, dashes and underscores.")
	}
	for _, port := range r.Ports {
		if !portPattern.MatchString(port) {
			return errors.New("Write a port as 8080:80, the one here first.")
		}
	}
	for _, folder := range r.Folders {
		here, there, ok := strings.Cut(folder, ":")
		if !ok || here == "" || strings.HasPrefix(here, "-") || !strings.HasPrefix(there, "/") {
			return errors.New("Write a folder as ~/media:/media, the one here first.")
		}
	}
	for _, value := range r.Env {
		if !envPattern.MatchString(value) {
			return errors.New("Write a setting as NAME=value.")
		}
	}
	return nil
}

// Args are the words after the engine's command.
func (r RunSpec) Args() []string {
	args := []string{"run", "-d"}
	if r.Name != "" {
		args = append(args, "--name", r.Name)
	}
	if r.Keep {
		args = append(args, "--restart", "unless-stopped")
	}
	for _, port := range r.Ports {
		args = append(args, "-p", port)
	}
	for _, folder := range r.Folders {
		if rest, ok := strings.CutPrefix(folder, "~/"); ok {
			if home, err := os.UserHomeDir(); err == nil {
				folder = filepath.Join(home, rest)
			}
		}
		args = append(args, "-v", folder)
	}
	for _, value := range r.Env {
		args = append(args, "-e", value)
	}
	return append(args, r.Image)
}

// SplitList takes a field's text apart at its commas and spaces.
func SplitList(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' })
}

// SplitEnv takes settings apart at the commas that a new NAME= follows, so a
// value may hold commas and spaces.
func SplitEnv(text string) []string {
	var out []string
	for part := range strings.SplitSeq(text, ",") {
		trimmed := strings.TrimSpace(part)
		switch {
		case envPattern.MatchString(trimmed) || len(out) == 0:
			if trimmed != "" {
				out = append(out, trimmed)
			}
		default:
			out[len(out)-1] += "," + part
		}
	}
	return out
}

// NameFor is a container name out of an image's: "app" for
// "ghcr.io/owner/app:1.2".
func NameFor(image string) string {
	image, _, _ = strings.Cut(image, "@")
	name := image[strings.LastIndex(image, "/")+1:]
	name, _, _ = strings.Cut(name, ":")
	return name
}

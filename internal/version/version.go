// Package version exposes Ryoport's release version and changelog.
package version

import (
	_ "embed"
	"regexp"
	"strings"
)

// Releases only tag, so the build stamps these with -ldflags -X (the Makefile's
// RYOPORT_VERSION and RYOPORT_PRERELEASE). In the release source archive,
// scripts/stamp-source.sh turns Version, Prerelease and Released into
// constants for the Fedora and Void builds, which run a plain go build.
var (
	stampedVersion    = ""
	stampedPrerelease = ""
)

// Version falls back to the top changelog entry for an unstamped build.
var Version = stampedOr(stampedVersion)

// Prerelease says which releases this build updates to: false for a build of main.
var Prerelease = stampedPrerelease != "false"

// Released is false for an unstamped build, such as the Nix flake or a plain go
// build. Its Version only names the newest changelog entry, not a release.
var Released = stampedVersion != ""

//go:embed CHANGELOG.md
var changelog string

var headingPattern = regexp.MustCompile(`^## v([0-9]+\.[0-9]+\.[0-9]+)(?:\s+.*)?$`)

type Entry struct {
	Version string
	Changes []string
}

func Entries() []Entry {
	var entries []Entry
	var current *Entry
	for line := range strings.Lines(changelog) {
		line = strings.TrimSpace(line)
		if match := headingPattern.FindStringSubmatch(line); match != nil {
			entries = append(entries, Entry{Version: match[1]})
			current = &entries[len(entries)-1]
			continue
		}
		if current != nil && strings.HasPrefix(line, "- ") {
			current.Changes = append(current.Changes, strings.TrimSpace(strings.TrimPrefix(line, "- ")))
		}
	}
	return entries
}

func stampedOr(version string) string {
	if version != "" {
		return version
	}
	return Latest().Version
}

func Latest() Entry {
	entries := Entries()
	if len(entries) == 0 {
		return Entry{}
	}
	return entries[0]
}

func Notes() string {
	start := -1
	end := len(changelog)
	position := 0
	for line := range strings.Lines(changelog) {
		trimmed := strings.TrimSpace(line)
		if headingPattern.MatchString(trimmed) {
			if start >= 0 {
				end = position
				break
			}
			start = position
		}
		position += len(line)
	}
	if start < 0 {
		return ""
	}
	return changelog[start:end]
}

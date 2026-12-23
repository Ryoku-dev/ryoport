// Package build creates and imports quickemu machines.
package build

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/fetch"
	"github.com/ryoku-dev/ryoport/internal/vm"
	"github.com/ryoku-dev/ryoport/internal/xdg"
)

// Phase identifies a create or instant-build stream event.
type Phase string

const (
	PhaseResolve   Phase = "resolve"
	PhaseDownload  Phase = "download"
	PhaseConfig    Phase = "config"
	PhaseDone      Phase = "done"
	PhaseCancelled Phase = "cancelled"
	PhaseError     Phase = "error"
	PhaseLog       Phase = "log"
)

// Event is the legacy build stream plus in-process download progress.
type Event struct {
	Phase    Phase           `json:"phase"`
	Name     string          `json:"name,omitempty"`
	Message  string          `json:"message,omitempty"`
	Line     string          `json:"line,omitempty"`
	Progress *fetch.Progress `json:"-"`
}

// Builder owns machine creation dependencies.
type Builder struct {
	VM   *vm.Manager
	HTTP *http.Client
}

func New(m *vm.Manager) *Builder {
	if m == nil {
		m = vm.New()
	}
	return &Builder{VM: m, HTTP: http.DefaultClient}
}

func (b *Builder) client() *http.Client {
	if b.HTTP != nil {
		return b.HTTP
	}
	return http.DefaultClient
}

func emitEvent(emit func(Event), event Event) {
	if emit != nil {
		emit(event)
	}
}

func failEvent(emit func(Event), err error) error {
	if errors.Is(err, context.Canceled) {
		emitEvent(emit, Event{Phase: PhaseCancelled})
		return err
	}
	emitEvent(emit, Event{Phase: PhaseError, Message: err.Error()})
	return err
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	if err := xdg.EnsureDir(filepath.Dir(path)); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// RawCatalog returns quickget's JSON catalogue, refreshing its atomic cache when requested.
func (b *Builder) RawCatalog(ctx context.Context, refresh bool) ([]byte, error) {
	cache := xdg.CatalogCache()
	if !refresh {
		if data, err := readCatalogCache(cache); err == nil {
			return data, nil
		}
	}
	lookup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(lookup, "quickget", "--list-json")
	cmd.WaitDelay = 2 * time.Second
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil {
		_, err = decodeCatalog(data)
	}
	if err == nil {
		_ = atomicWrite(cache, data, 0o644)
		return data, nil
	}
	if cached, readErr := readCatalogCache(cache); readErr == nil {
		return cached, nil
	}
	if errors.Is(lookup.Err(), context.DeadlineExceeded) {
		return nil, errors.New("Quickget took too long to respond. Check your connection and try again.")
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && len(exit.Stderr) > 0 {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
	}
	return nil, fmt.Errorf("could not fetch the OS catalogue: %w", err)
}

func readCatalogCache(path string) ([]byte, error) {
	data, err := readRegular(path)
	if err != nil {
		return nil, err
	}
	_, err = decodeCatalog(data)
	return data, err
}

func readRegular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return os.ReadFile(path)
}

// OS is one grouped catalogue operating system.
type OS struct {
	OS       string              `json:"os"`
	Name     string              `json:"name"`
	PNG      string              `json:"png"`
	SVG      string              `json:"svg"`
	Releases []string            `json:"releases"`
	Editions map[string][]string `json:"editions"`
}

type catalogRow struct {
	OS      string `json:"OS"`
	Name    string `json:"Display Name"`
	PNG     string `json:"PNG"`
	SVG     string `json:"SVG"`
	Release string `json:"Release"`
	Option  string `json:"Option"`
}

func decodeCatalog(data []byte) ([]catalogRow, error) {
	var rows []catalogRow
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("quickget catalogue: %w", err)
	}
	for _, row := range rows {
		if row.OS != "" && row.Release != "" {
			return rows, nil
		}
	}
	return nil, errors.New("quickget returned no installable systems")
}

// Catalog groups quickget rows by operating system.
func (b *Builder) Catalog(ctx context.Context, refresh bool) ([]OS, error) {
	data, err := b.RawCatalog(ctx, refresh)
	if err != nil {
		return nil, err
	}
	rows, err := decodeCatalog(data)
	if err != nil {
		return nil, err
	}
	bySlug := make(map[string]int)
	systems := make([]OS, 0)
	for _, row := range rows {
		if row.OS == "" || row.Release == "" {
			continue
		}
		index, exists := bySlug[row.OS]
		if !exists {
			name := row.Name
			if name == "" {
				name = row.OS
			}
			index = len(systems)
			bySlug[row.OS] = index
			systems = append(systems, OS{OS: row.OS, Name: name, PNG: row.PNG, SVG: row.SVG, Editions: make(map[string][]string)})
		}
		o := &systems[index]
		if _, exists := o.Editions[row.Release]; !exists {
			o.Releases = append(o.Releases, row.Release)
			o.Editions[row.Release] = []string{}
		}
		if row.Option != "" && !contains(o.Editions[row.Release], row.Option) {
			o.Editions[row.Release] = append(o.Editions[row.Release], row.Option)
		}
	}
	sort.SliceStable(systems, func(i, j int) bool {
		return strings.ToLower(systems[i].Name) < strings.ToLower(systems[j].Name)
	})
	return systems, nil
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

var developmentRelease = regexp.MustCompile(`(?i)(^|[-_])(daily|weekly|nightly|unstable|testing|preview|beta|canary|sid)([-_]|$)|^rc`)

func DefaultRelease(o OS) string {
	for i := len(o.Releases) - 1; i >= 0; i-- {
		if !developmentRelease.MatchString(o.Releases[i]) {
			return o.Releases[i]
		}
	}
	if len(o.Releases) > 0 {
		return o.Releases[len(o.Releases)-1]
	}
	return ""
}

// windowsLanguages names this computer's language the way Microsoft lists it,
// from the first locale that is set, with English behind it.
func windowsLanguages(locales ...string) []string {
	locale := ""
	for _, value := range locales {
		if locale == "" {
			locale = value
		}
	}
	language, region, _ := strings.Cut(strings.SplitN(locale, ".", 2)[0], "_")
	names := map[string]string{
		"ar": "Arabic", "bg": "Bulgarian", "cs": "Czech", "da": "Danish", "de": "German", "el": "Greek", "es": "Spanish",
		"et": "Estonian", "fi": "Finnish", "fr": "French", "he": "Hebrew", "hr": "Croatian", "hu": "Hungarian",
		"it": "Italian", "ja": "Japanese", "ko": "Korean", "lt": "Lithuanian", "lv": "Latvian", "nb": "Norwegian",
		"nl": "Dutch", "pl": "Polish", "pt": "Portuguese", "ro": "Romanian", "ru": "Russian", "sk": "Slovak",
		"sl": "Slovenian", "sr": "Serbian Latin", "sv": "Swedish", "th": "Thai", "tr": "Turkish", "uk": "Ukrainian",
	}
	name := names[language]
	switch {
	case region == "BR":
		name = "Brazilian Portuguese"
	case region == "MX":
		name = "Spanish (Mexico)"
	case region == "CA" && language == "fr":
		name = "French Canadian"
	case language == "zh" && (region == "TW" || region == "HK"):
		name = "Chinese (Traditional)"
	case language == "zh":
		name = "Chinese (Simplified)"
	case language == "en" && region != "US":
		name = "English International"
	}
	return []string{name, "English (United States)", "English International", "English"}
}

func DefaultEdition(o OS, release string) string {
	editions := o.Editions[release]
	preferred := []string{"standard", "default", "workstation", "desktop", "gnome", "plasma", "kde"}
	if strings.HasPrefix(o.OS, "windows") {
		preferred = windowsLanguages(os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"))
	}
	for _, wanted := range preferred {
		for _, edition := range editions {
			if strings.EqualFold(edition, wanted) {
				return edition
			}
		}
	}
	if len(editions) > 0 {
		return editions[0]
	}
	return ""
}

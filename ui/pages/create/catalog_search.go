package create

import (
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/internal/store"
)

// Put a short selection at the top of the unfiltered directory. Every image
// has a single place, including when both sources offer the same system.
var quickPicks = []string{"ubuntu", "debian", "fedora", "linuxmint", "windows"}

func catalogResults(catalog store.Catalog, source catalogSource, query string) ([]catalogEntry, []int) {
	query = strings.ToLower(strings.TrimSpace(query))
	var hits []catalogEntry
	counts := make([]int, len(catalogSources))
	add := func(entry catalogEntry, os build.OS) {
		if query != "" {
			entry.rank = catalogMatchRank(os, query)
			if entry.rank < 0 {
				return
			}
		} else if source != cloudImages {
			entry.rank = slices.Index(quickPicks, entry.id.slug)
			if entry.rank < 0 {
				entry.rank = len(quickPicks)
			} else {
				entry.quick = true
			}
		}
		counts[allImages]++
		counts[entry.id.source]++
		if source != allImages && source != entry.id.source {
			return
		}
		if entry.id.source == installMedia {
			entry.release, entry.edition = catalogDefaults(os, query)
		}
		hits = append(hits, entry)
	}
	for _, system := range catalog.OS {
		add(catalogEntry{id: catalogID{installMedia, system.OS}, name: system.Name, system: system}, system)
	}
	for _, cloud := range catalog.Cloud {
		add(catalogEntry{id: catalogID{cloudImages, cloud.OS}, name: cloud.Name, image: cloud},
			build.OS{OS: cloud.OS, Name: cloud.Name})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].rank != hits[j].rank {
			return hits[i].rank < hits[j].rank
		}
		return strings.ToLower(hits[i].name) < strings.ToLower(hits[j].name)
	})
	return hits, counts
}

func catalogMatchRank(system build.OS, query string) int {
	name, slug := strings.ToLower(system.Name), strings.ToLower(system.OS)
	switch {
	case strings.HasPrefix(name, query):
		return 0
	case hasWordPrefix(name, query), strings.HasPrefix(slug, query):
		return 1
	case strings.Contains(name, query), strings.Contains(slug, query):
		return 2
	}
	terms := catalogTerms(query)
	if len(terms) == 0 {
		return -1
	}
	var identity []string
	for _, term := range terms {
		if termIn(term, name) || termIn(term, slug) {
			identity = append(identity, term)
		}
	}
	if len(identity) != len(terms) {
		if release, _ := catalogDefaults(system, query); release == "" {
			return -1
		}
	}
	if len(identity) == 0 {
		return 7
	}
	nameQuery := strings.Join(identity, " ")
	switch {
	case name == nameQuery, slug == nameQuery:
		return 3
	case strings.HasPrefix(name, nameQuery), strings.HasPrefix(slug, nameQuery):
		return 4
	case hasWordPrefix(name, nameQuery), hasWordPrefix(slug, nameQuery):
		return 5
	default:
		return 6
	}
}

// catalogDefaults finds one installable pair. A release on its own and an
// edition offered only on a different release cannot form a result together.
func catalogDefaults(system build.OS, query string) (release, edition string) {
	name, slug := strings.ToLower(system.Name), strings.ToLower(system.OS)
	terms := slices.DeleteFunc(catalogTerms(query), func(term string) bool {
		return termIn(term, name) || termIn(term, slug)
	})
	if len(terms) == 0 {
		release := build.DefaultRelease(system)
		return release, build.DefaultEdition(system, release)
	}
	releases := catalogReleases(system)
	for _, release := range releases {
		editions := system.Editions[release]
		if len(editions) == 0 {
			if termsInPair(terms, release, "") {
				return release, ""
			}
			continue
		}
		preferred := build.DefaultEdition(system, release)
		if termsInPair(terms, release, preferred) {
			return release, preferred
		}
		for _, edition := range editions {
			if termsInPair(terms, release, edition) {
				return release, edition
			}
		}
	}
	return "", ""
}

func catalogReleases(system build.OS) []string {
	releases := slices.Clone(system.Releases)
	slices.Reverse(releases)
	if i := slices.Index(releases, build.DefaultRelease(system)); i > 0 {
		// Keep development builds available below the default and older releases.
		releases = append(releases[i:], releases[:i]...)
	}
	return releases
}

func catalogTerms(value string) []string {
	return strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.'
	})
}

func termsInPair(terms []string, release, edition string) bool {
	release, edition = strings.ToLower(release), strings.ToLower(edition)
	return !slices.ContainsFunc(terms, func(term string) bool {
		return !termIn(term, release) && !termIn(term, edition)
	})
}

func termIn(term, text string) bool {
	if term != "" && term[0] >= '0' && term[0] <= '9' {
		return hasWordPrefix(text, term)
	}
	return strings.Contains(text, term)
}

func hasWordPrefix(text, query string) bool {
	for i := range len(text) {
		if i > 0 && wordByte(text[i-1]) {
			continue
		}
		if strings.HasPrefix(text[i:], query) {
			return true
		}
	}
	return false
}

func wordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
}

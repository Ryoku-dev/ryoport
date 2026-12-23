package create

import (
	"reflect"
	"testing"

	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/internal/store"
)

func TestFilterCatalogByNameAndSlug(t *testing.T) {
	systems := []build.OS{
		{OS: "ubuntu", Name: "Ubuntu"},
		{OS: "opensuse", Name: "openSUSE Tumbleweed"},
		{OS: "archlinux", Name: "Arch Linux"},
	}
	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{name: "empty keeps all", query: "  ", want: []string{"ubuntu", "archlinux", "opensuse"}},
		{name: "display name", query: "TUMBLE", want: []string{"opensuse"}},
		{name: "slug", query: "archlinux", want: []string{"archlinux"}},
		{name: "partial slug", query: "suse", want: []string{"opensuse"}},
		{name: "no match", query: "windows", want: []string{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotSystems, _ := catalogResults(store.Catalog{OS: systems}, installMedia, test.query)
			got := make([]string, len(gotSystems))
			for i, system := range gotSystems {
				got[i] = system.id.slug
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("catalogResults(%q) = %v, want %v", test.query, got, test.want)
			}
		})
	}
}

func TestFilterCatalogRanksUsefulMatchesFirst(t *testing.T) {
	systems := []build.OS{
		{OS: "my-debian", Name: "Custom appliance"},
		{OS: "debian-testing", Name: "Debian testing"},
		{OS: "bookworm", Name: "GNU Debian Bookworm"},
	}
	gotSystems, _ := catalogResults(store.Catalog{OS: systems}, installMedia, "debian")
	got := make([]string, len(gotSystems))
	for i, system := range gotSystems {
		got[i] = system.id.slug
	}
	want := []string{"debian-testing", "bookworm", "my-debian"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("catalogResults() = %v, want %v", got, want)
	}
}

func TestCatalogueSearchFindsAnInstallableReleaseAndEdition(t *testing.T) {
	ubuntu := build.OS{
		OS: "ubuntu", Name: "Ubuntu", Releases: []string{"24.04", "26.04"},
		Editions: map[string][]string{"24.04": {"desktop", "minimal"}, "26.04": {"desktop", "server"}},
	}
	for _, test := range []struct{ query, release, edition string }{
		{"ubuntu 24.04", "24.04", "desktop"},
		{"minimal ubuntu", "24.04", "minimal"},
		{"Ubuntu 26.04 server", "26.04", "server"},
		{"Ubuntu 24.04 server", "", ""},
	} {
		t.Run(test.query, func(t *testing.T) {
			hits, _ := catalogResults(store.Catalog{OS: []build.OS{ubuntu}}, installMedia, test.query)
			if (len(hits) != 0) != (test.release != "") {
				t.Fatalf("search returned %d systems", len(hits))
			}
			if len(hits) == 0 {
				return
			}
			release, edition := hits[0].release, hits[0].edition
			if release != test.release || edition != test.edition {
				t.Fatalf("choice = %q %q, want %q %q", release, edition, test.release, test.edition)
			}
		})
	}
}

func TestCatalogueSearchRanksExactSystemFirstWithVersion(t *testing.T) {
	releases := []string{"24.04", "26.04"}
	systems := []build.OS{
		{OS: "edubuntu", Name: "Edubuntu", Releases: releases},
		{OS: "kubuntu", Name: "Kubuntu", Releases: releases},
		{OS: "ubuntu", Name: "Ubuntu", Releases: releases},
		{OS: "ubuntubudgie", Name: "Ubuntu Budgie", Releases: releases},
	}
	hits, _ := catalogResults(store.Catalog{OS: systems}, installMedia, "ubuntu 24.04")
	if len(hits) != 4 || hits[0].id.slug != "ubuntu" || hits[1].id.slug != "ubuntubudgie" {
		t.Fatalf("search ranked systems %v", hits)
	}
}

func TestCatalogueSourcesShareSearchAndKeepDistinctSelections(t *testing.T) {
	snap := &store.Snapshot{Catalog: store.Catalog{
		OS:    []build.OS{{OS: "ubuntu", Name: "Ubuntu", Releases: []string{"24.04", "26.04"}}},
		Cloud: build.Cloud(),
	}}
	c := New()
	c.search.SetText("ubuntu 24.04")
	c.updateResults(snap)
	if !reflect.DeepEqual(c.counts, []int{2, 1, 1}) || len(c.hits) != 2 {
		t.Fatalf("combined results = %d, counts = %v", len(c.hits), c.counts)
	}
	c.filterSource(snap, installMedia)
	if c.selected != (catalogID{installMedia, "ubuntu"}) || c.hits[c.cursor].release != "24.04" {
		t.Fatalf("selected installer = %v, query = %q", c.selected, c.query)
	}
	c.filterSource(snap, cloudImages)
	cloud := catalogID{cloudImages, "ubuntu"}
	if c.selected != cloud || len(c.hits) != 1 || c.query != "ubuntu 24.04" {
		t.Fatalf("selected image = %v, query = %q", c.selected, c.query)
	}
	c.filterSource(snap, allImages)
	next := *snap
	c.updateResults(&next)
	if c.selected != cloud || c.hits[c.cursor].id != cloud {
		t.Fatal("returning to all images or refreshing switched sources")
	}
	c.search.SetText("ubuntu 26.04")
	c.filterSource(snap, cloudImages)
	if len(c.hits) != 0 || c.counts[allImages] != 1 || c.counts[installMedia] != 1 {
		t.Fatalf("expected one match outside the filter, counts = %v", c.counts)
	}
	c.filterSource(snap, allImages)
	if c.query != "ubuntu 26.04" || c.hits[c.cursor].release != "26.04" {
		t.Fatal("showing matches discarded the version query")
	}
}

func TestCatalogueBackPreservesSelectionAndPosition(t *testing.T) {
	c := New()
	c.search.SetText("linux")
	c.updateResults(&store.Snapshot{Catalog: store.Catalog{Cloud: build.Cloud()}})
	if len(c.hits) < 2 {
		t.Fatal("expected multiple cloud images")
	}
	c.cursor, c.selected, c.picked = 1, c.hits[1].id, true
	c.shelf.list.ScrollTo(1)
	c.narrow, c.choosing = true, true
	if !c.Back() || c.Back() || c.choosing || !c.focus {
		t.Fatal("Back should return to the search exactly once")
	}
	if c.cursor != 1 || c.selected != c.hits[1].id || c.shelf.list.Position.First != 1 || c.search.Text() != "linux" {
		t.Fatal("leaving setup lost catalogue position")
	}
}

func TestCatalogueSelectionFollowsSetupAndNewVersionSearch(t *testing.T) {
	id := catalogID{installMedia, "ubuntu"}
	system := build.OS{OS: "ubuntu", Name: "Ubuntu", Releases: []string{"22.04", "24.04", "26.04"}}
	entry := catalogEntry{id: id, system: system, release: "26.04"}
	setup := catalogSetup{id: id, matchRelease: "26.04", release: "24.04"}
	if got := setup.current(entry).release; got != "24.04" {
		t.Fatalf("result still shows %q after choosing 24.04", got)
	}
	entry.release = "22.04"
	if got := setup.current(entry).release; got != "22.04" {
		t.Fatalf("new search shows stale release %q", got)
	}
}

func TestCloudSearchChangesOnlyDefaultName(t *testing.T) {
	p := NewInstant()
	p.chooseImage(build.Cloud()[0])
	images := filterCloud(build.Cloud(), "  DEBIAN 13  ")
	if len(images) != 1 || images[0].OS != "debian" {
		t.Fatalf("matches = %v", images)
	}
	p.chooseImage(images[0])
	if name := p.name.Text(); name != "debian-instant" {
		t.Fatalf("default name = %q", name)
	}
	p.name.SetText("devbox")
	p.chooseImage(build.Cloud()[0])
	if name := p.name.Text(); name != "devbox" {
		t.Fatalf("custom name = %q", name)
	}
}

func TestNameErrorUsesVMNameRules(t *testing.T) {
	tests := []struct {
		name string
		ok   bool
	}{
		{name: "ubuntu-24.04", ok: true},
		{name: "dev_box", ok: true},
		{name: "", ok: false},
		{name: ".", ok: false},
		{name: "..", ok: false},
		{name: "has a space", ok: false},
		{name: "path/name", ok: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := nameError(test.name) == ""; got != test.ok {
				t.Fatalf("nameError(%q) valid = %v, want %v", test.name, got, test.ok)
			}
		})
	}
}

func TestISOErrorRequiresISOExtension(t *testing.T) {
	tests := []struct {
		path string
		ok   bool
	}{
		{path: "/images/fedora.iso", ok: true},
		{path: "/images/WINDOWS.ISO", ok: true},
		{path: "  relative.iso  ", ok: true},
		{path: "", ok: false},
		{path: "/images/disk.img", ok: false},
		{path: "/images/iso", ok: false},
		{path: "/images/system.iso.part", ok: false},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			if got := isoError(test.path) == ""; got != test.ok {
				t.Fatalf("isoError(%q) valid = %v, want %v", test.path, got, test.ok)
			}
		})
	}
}

func TestShelfMovesByLines(t *testing.T) {
	// 7 large in lines of 4, then 9 small in lines of 3
	shelf := catalogShelf{large: 7, largeAcross: 4, smallAcross: 3}
	for _, step := range []struct{ from, down, want int }{
		{0, 1, 4}, {3, 1, 6}, {4, 1, 7}, {6, 1, 8}, {7, 1, 10}, {13, 1, 15}, {15, 1, 15},
		{7, -1, 4}, {9, -1, 6}, {10, -1, 7}, {4, -1, 0}, {2, -1, 2}, {0, 2, 7},
	} {
		if got := shelf.under(step.from, step.down, 16); got != step.want {
			t.Errorf("under(%d, %d) = %d, want %d", step.from, step.down, got, step.want)
		}
	}
	if a, b, c := shelf.line(6), shelf.line(7), shelf.line(10); a != 1 || b != 3 || c != 4 {
		t.Errorf("lines = %d, %d, %d", a, b, c)
	}
}

func TestWantedSystemIsChosenOnceItIsThere(t *testing.T) {
	c := New()
	c.wanted = "fedora"
	snap := &store.Snapshot{Loaded: map[store.Source]bool{}, Catalog: store.Catalog{Cloud: []build.CloudImage{{OS: "ubuntu", Name: "Ubuntu"}}}}
	c.updateResults(snap)
	c.takeWanted(snap)
	if c.wanted == "" || c.picked {
		t.Fatal("the wanted system was given up before the catalogue came")
	}
	later := *snap
	later.Loaded = map[store.Source]bool{store.SourceCatalog: true}
	later.Catalog.OS = []build.OS{{OS: "debian", Name: "Debian"}, {OS: "fedora", Name: "Fedora", Releases: []string{"43"}}}
	c.updateResults(&later)
	c.takeWanted(&later)
	if c.wanted != "" || c.selected != (catalogID{installMedia, "fedora"}) || c.hits[c.cursor].id != c.selected {
		t.Fatalf("selected %+v, still wanted %q", c.selected, c.wanted)
	}
}

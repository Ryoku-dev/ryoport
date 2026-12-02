package fleet

import (
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type groupKind uint8

const (
	groupNeeds groupKind = iota
	groupPinned
	groupRunning
	groupBecoming
	groupStopped
)

type resourceGroup struct {
	Kind      groupKind
	Title     string
	Resources []model.Resource
}

var groupTitles = [...]string{"Needs you", "Pinned", "Running", "Becoming", "Stopped"}

// serverShow narrows the Servers section to one of its two kinds.
type serverShow uint8

const (
	showAll serverShow = iota
	showSSH
	showConsoles
)

var serverShowLabels = [...]string{"All", "SSH", "Consoles"}

func (s serverShow) admits(k model.Kind) bool {
	switch s {
	case showSSH:
		return k == model.KindServer
	case showConsoles:
		return k == model.KindConsole
	}
	return true
}

func filterResources(resources []model.Resource, page store.Page, show serverShow, query string) []model.Resource {
	needle := foldedRunes(strings.TrimSpace(query))
	filtered := make([]model.Resource, 0, len(resources))
	for _, resource := range resources {
		if page.Lists(resource.Kind) && show.admits(resource.Kind) && queryMatches(resource, needle) {
			filtered = append(filtered, resource)
		}
	}
	return filtered
}

// hasServersAndConsoles reports whether the Servers section holds both of
// its kinds, the only time narrowing to one of them helps.
func hasServersAndConsoles(resources []model.Resource) bool {
	var servers, consoles bool
	for _, resource := range resources {
		servers = servers || resource.Kind == model.KindServer
		consoles = consoles || resource.Kind == model.KindConsole
	}
	return servers && consoles
}

func sectionCount(page store.Page, resources []model.Resource) int {
	count := 0
	for _, resource := range resources {
		if page.Lists(resource.Kind) {
			count++
		}
	}
	return count
}

// sectionSource is the load a section's list waits for before it can say
// it is empty.
func sectionSource(page store.Page) store.Source {
	switch page {
	case store.PageServers:
		return store.SourceServers
	case store.PageContainers:
		return store.SourceContainers
	}
	return store.SourceMachines
}

func sectionTitle(page store.Page) string {
	switch page {
	case store.PageServers:
		return "Servers"
	case store.PageContainers:
		return "Containers"
	}
	return "Machines"
}

func searchPlaceholder(page store.Page) string {
	switch page {
	case store.PageServers:
		return "Search servers and consoles"
	case store.PageContainers:
		return "Search containers and projects"
	}
	return "Search machines"
}

// sectionSentence says how a section is in one line: how many run, then
// how many need you (the span at attention, drawn amber) or else how many
// are stopped.
func sectionSentence(page store.Page, snapshot *store.Snapshot) (spans []common.Span, attention int) {
	var total, running, needs, stopped int
	for _, resource := range snapshot.Resources {
		if !page.Lists(resource.Kind) {
			continue
		}
		total++
		switch groupOf(model.Resource{State: resource.State}) {
		case groupRunning:
			running++
		case groupNeeds:
			needs++
		case groupStopped:
			stopped++
		}
	}
	if page == store.PageContainers && !snapshot.Host.Containers.Reachable {
		return []common.Span{{Text: "The engine isn't answering."}}, 0
	}
	if total == 0 {
		return []common.Span{{Text: "None yet."}}, -1
	}
	verb, rest := " running", " stopped."
	if page == store.PageServers {
		verb, rest = " answering", " offline."
	}
	first := "Nothing" + verb
	if running > 0 {
		first = strconv.Itoa(running) + verb
	}
	if needs > 0 {
		return []common.Span{{Text: first + ", "}, {Text: strconv.Itoa(needs) + " needs you"}, {Text: "."}}, 1
	}
	if stopped > 0 && running > 0 {
		return []common.Span{{Text: first + ", " + strconv.Itoa(stopped) + rest}}, -1
	}
	return []common.Span{{Text: first + "."}}, -1
}

func queryMatches(resource model.Resource, needle []rune) bool {
	if len(needle) == 0 {
		return true
	}
	if containsFold(resource.Name, needle) || containsFold(resource.Detail, needle) || containsFold(resource.Group, needle) {
		return true
	}
	for _, tag := range resource.Tags {
		if containsFold(tag, needle) {
			return true
		}
	}
	return false
}

func foldedRunes(s string) []rune {
	runes := []rune(s)
	for i, r := range runes {
		runes[i] = unicode.ToLower(r)
	}
	return runes
}

func containsFold(value string, needle []rune) bool {
	if len(needle) == 0 {
		return true
	}
	for start := range value {
		matched := 0
		for _, r := range value[start:] {
			if unicode.ToLower(r) != needle[matched] {
				break
			}
			matched++
			if matched == len(needle) {
				return true
			}
		}
	}
	return false
}

func groupResources(resources []model.Resource) []resourceGroup {
	var counts [len(groupTitles)]int
	for _, resource := range resources {
		counts[groupOf(resource)]++
	}

	groups := make([]resourceGroup, 0, len(counts))
	for kind, count := range counts {
		if count == 0 {
			continue
		}
		groups = append(groups, resourceGroup{
			Kind:      groupKind(kind),
			Title:     groupTitles[kind],
			Resources: make([]model.Resource, 0, count),
		})
	}
	for _, resource := range resources {
		kind := groupOf(resource)
		for i := range groups {
			if groups[i].Kind == kind {
				groups[i].Resources = append(groups[i].Resources, resource)
				break
			}
		}
	}
	return groups
}

func groupOf(resource model.Resource) groupKind {
	// A server with a failed unit is still up and answering; it reads as
	// running with an amber word rather than waiting on the person.
	var kind groupKind
	if resource.State == model.StateDegraded {
		kind = groupRunning
	} else {
		switch resource.State.Tone() {
		case model.ToneAttention, model.ToneBad:
			kind = groupNeeds
		case model.ToneAlive:
			kind = groupRunning
		case model.ToneBusy:
			kind = groupBecoming
		default:
			kind = groupStopped
		}
	}
	if resource.Pinned && kind != groupNeeds {
		return groupPinned
	}
	return kind
}

// groupByProject groups containers the way compose runs them: what needs
// you and what is pinned first, as in every section, then one group per
// compose project with its running containers first, then the containers
// no project started. A stack stays together, so one half down shows.
func groupByProject(resources []model.Resource) []resourceGroup {
	var needs, pinned, loose []model.Resource
	projects := make(map[string][]model.Resource)
	var names []string
	for _, resource := range resources {
		switch groupOf(resource) {
		case groupNeeds:
			needs = append(needs, resource)
			continue
		case groupPinned:
			pinned = append(pinned, resource)
			continue
		}
		if resource.Group == "" {
			loose = append(loose, resource)
			continue
		}
		if _, ok := projects[resource.Group]; !ok {
			names = append(names, resource.Group)
		}
		projects[resource.Group] = append(projects[resource.Group], resource)
	}
	sort.Strings(names)
	groups := make([]resourceGroup, 0, len(names)+3)
	add := func(kind groupKind, title string, members []model.Resource) {
		if len(members) == 0 {
			return
		}
		sort.SliceStable(members, func(i, j int) bool { return groupOf(members[i]) < groupOf(members[j]) })
		groups = append(groups, resourceGroup{Kind: kind, Title: title, Resources: members})
	}
	add(groupNeeds, groupTitles[groupNeeds], needs)
	add(groupPinned, groupTitles[groupPinned], pinned)
	for _, name := range names {
		add(groupRunning, name, projects[name])
	}
	add(groupStopped, "Not in a project", loose)
	return groups
}

// engineProblem is why the Containers list is empty while the engine does
// not answer, in the words of the alert the store raised for it, which the
// work pane and Home show too.
func engineProblem(snapshot *store.Snapshot) (title, body string) {
	for _, alert := range snapshot.Alerts {
		if alert.ID == "containers-permission" || alert.ID == "containers-not-running" {
			return alert.Title, alert.Body
		}
	}
	caps := snapshot.Host.Containers
	if !caps.Installed {
		return "No container engine", "Install Docker or Podman to manage containers here."
	}
	return caps.Engine.Label() + " isn't answering", "Ryoport keeps asking and lists its containers once it answers."
}

package fleet

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
)

// Group is a run of rows under one title. Project is set when the rows are
// the services of a compose project, which can be acted on as one.
type Group struct {
	Title   string
	Project string
	// Host is set when they run on a server and not here.
	Host string
	Rows []model.Resource
}

// chip narrows a section to some of its rows.
type chip struct {
	label  string
	admits func(model.Resource) bool
}

// IsUp reports a row that runs, answers or is on its way there. One that is
// still being made has yet to run.
func IsUp(r model.Resource) bool {
	if r.State == model.StateCreating {
		return false
	}
	switch r.State.Tone() {
	case model.ToneAlive, model.ToneBusy:
		return true
	}
	return r.State == model.StateDegraded || r.State == model.StatePaused
}

// IsProblem reports a row that needs somebody to look at it.
func IsProblem(r model.Resource) bool {
	if r.Kind == model.KindServer && r.State == model.StateOffline {
		return true
	}
	return r.State.Tone() == model.ToneBad || r.State.Tone() == model.ToneAttention && r.State != model.StatePaused
}

func chipsOf(page store.Page) []chip {
	everything := chip{"All", func(model.Resource) bool { return true }}
	problems := chip{"Problems", IsProblem}
	kind := func(k model.Kind) func(model.Resource) bool {
		return func(r model.Resource) bool { return r.Kind == k }
	}
	if page == store.PageServers {
		return []chip{everything, {"Servers", kind(model.KindServer)}, {"Consoles", kind(model.KindConsole)}, problems}
	}
	return []chip{everything, {"Running", IsUp}, {"Stopped", func(r model.Resource) bool { return !IsUp(r) && r.State != model.StateCreating }}, problems}
}

// here is the group of what runs on this computer, where servers run some too.
const here = "This computer"

// groupOf is the group r is shown under.
func groupOf(r model.Resource) string {
	if r.Host != "" {
		return "On " + r.Host
	}
	return r.Group
}

// groupsOf names the reader's own groups in a section, or its projects, and
// the servers that run some of it.
func groupsOf(page store.Page, resources []model.Resource) []string {
	var out []string
	apart, local := false, false
	for _, r := range resources {
		if !page.Lists(r.Kind) {
			continue
		}
		apart, local = apart || r.Host != "", local || r.Host == ""
		if name := groupOf(r); name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		// the servers first: where is a coarser question than what
		if isHost(a) != isHost(b) {
			if isHost(a) {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	if apart && local {
		out = append([]string{here}, out...)
	}
	return out
}

// isHost tells the group of what runs on one computer from a project.
func isHost(group string) bool { return group == here || strings.HasPrefix(group, "On ") }

// Apart reports whether servers run some of the section too, so that where a
// thing runs has to be said.
func Apart(s *store.Snapshot, page store.Page) bool {
	return slices.ContainsFunc(s.Resources, func(r model.Resource) bool { return r.Host != "" && page.Lists(r.Kind) })
}

func groupWord(page store.Page) string {
	if page == store.PageContainers {
		return "project"
	}
	return "group"
}

// everyGroup is what showing all of names is called.
func everyGroup(page store.Page, names []string) string {
	if slices.Contains(names, here) {
		return "Everywhere"
	}
	return "Every " + groupWord(page)
}

// rowsOf are the section's rows that hold every word of query.
func rowsOf(resources []model.Resource, page store.Page, query string) []model.Resource {
	words := strings.Fields(query)
	rows := make([]model.Resource, 0, len(resources))
	for _, r := range resources {
		if page.Lists(r.Kind) && !slices.ContainsFunc(words, func(word string) bool { return !queryMatches(r, foldedRunes(word)) }) {
			rows = append(rows, r)
		}
	}
	return rows
}

func filterRows(rows []model.Resource, keep func(model.Resource) bool) []model.Resource {
	return slices.DeleteFunc(slices.Clone(rows), func(r model.Resource) bool { return !keep(r) })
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

// sentence is how a page is in one line; alarm is drawn amber.
type sentence struct{ text, alarm string }

func (s *sentence) need(n int) {
	switch {
	case n == 0:
		return
	case n == 1:
		s.alarm = "1 needs you"
	default:
		s.alarm = strconv.Itoa(n) + " need you"
	}
	if s.text != "" {
		s.text += ", "
	}
}

// sectionSentence says how a section is. Servers and consoles are counted
// apart, and every number names what it counts.
func sectionSentence(page store.Page, snapshot *store.Snapshot) sentence {
	rows := rowsOf(snapshot.Resources, page, "")
	if page == store.PageContainers && !snapshot.Host.Containers.Reachable && len(rows) == 0 {
		return sentence{alarm: "The engine isn't answering."}
	}
	if len(rows) == 0 {
		return sentence{}
	}
	up, problems, consoles := 0, 0, 0
	for _, r := range rows {
		if IsProblem(r) {
			problems++
		}
		switch {
		case r.Kind == model.KindConsole:
			consoles++
		case IsUp(r):
			up++
		}
	}
	out := sentence{text: strconv.Itoa(up) + " of " + strconv.Itoa(len(rows)-consoles) + " running"}
	if page == store.PageServers {
		out.text = strconv.Itoa(up) + " of " + strconv.Itoa(len(rows)-consoles) + " up"
	}
	out.need(problems)
	return out
}

func counted(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return strconv.Itoa(n) + " " + noun
}

func queryMatches(resource model.Resource, needle []rune) bool {
	if len(needle) == 0 {
		return true
	}
	if containsFold(resource.Name, needle) || containsFold(resource.Detail, needle) || containsFold(groupOf(resource), needle) {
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
	return strings.Contains(string(foldedRunes(value)), string(needle))
}

func byName(a, b model.Resource) int {
	return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(string(a.ID), string(b.ID)))
}

// groupRows parts the rows the way each section is thought of, by name within
// a group. A row keeps its place whatever its state does, except that a
// machine moves between running and stopped. What servers run comes after what
// runs here, server by server.
func groupRows(page store.Page, rows []model.Resource) []Group {
	groups := localGroups(page, filterRows(rows, func(r model.Resource) bool { return r.Host == "" }))
	return append(groups, hostGroups(rows)...)
}

func hostGroups(rows []model.Resource) []Group {
	var groups []Group
	for _, r := range rows {
		if r.Host == "" {
			continue
		}
		i := slices.IndexFunc(groups, func(g Group) bool { return g.Host == r.Host })
		if i < 0 {
			i, groups = len(groups), append(groups, Group{Title: groupOf(r), Host: r.Host})
		}
		groups[i].Rows = append(groups[i].Rows, r)
	}
	slices.SortFunc(groups, func(a, b Group) int { return strings.Compare(a.Host, b.Host) })
	return tidy(groups)
}

func localGroups(page store.Page, rows []model.Resource) []Group {
	pinned := Group{Title: "Pinned"}
	last := Group{}
	named := make(map[string]*Group)
	var order []string
	add := func(key string, r model.Resource) {
		if named[key] == nil {
			named[key] = &Group{Title: key}
			order = append(order, key)
		}
		named[key].Rows = append(named[key].Rows, r)
	}
	for _, r := range rows {
		switch {
		case r.Pinned:
			pinned.Rows = append(pinned.Rows, r)
		case page == store.PageMachines && IsUp(r):
			add("Running", r)
		case page == store.PageMachines && r.State == model.StateCreating:
			add("Being made", r)
		case page == store.PageMachines:
			last.Title = "Stopped"
			last.Rows = append(last.Rows, r)
		case r.Group != "":
			add(r.Group, r)
			if r.Kind == model.KindContainer {
				named[r.Group].Project = r.Group
			}
		case r.Kind == model.KindConsole:
			add("Consoles", r)
		default:
			last.Title = "No group"
			if page == store.PageContainers {
				last.Title = "Not in a project"
			}
			last.Rows = append(last.Rows, r)
		}
	}
	slices.SortFunc(order, func(a, b string) int {
		// consoles nobody grouped come after every group of the reader's own
		if (a == "Consoles") != (b == "Consoles") {
			if a == "Consoles" {
				return 1
			}
			return -1
		}
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	groups := []Group{pinned}
	for _, key := range order {
		if key == "Consoles" {
			groups = append(groups, last)
			last = Group{}
		}
		groups = append(groups, *named[key])
	}
	groups = append(groups, last)
	return tidy(groups)
}

// tidy drops empty groups and orders each by name.
func tidy(groups []Group) []Group {
	for _, g := range groups {
		slices.SortFunc(g.Rows, byName)
	}
	return slices.DeleteFunc(groups, func(g Group) bool { return len(g.Rows) == 0 })
}

// sortRows orders rows by a column across every group. What is not known goes
// last either way.
func sortRows(e *env.Env, rows []model.Resource, by column, down bool) []model.Resource {
	type keyed struct {
		r model.Resource
		c cell
	}
	all := make([]keyed, len(rows))
	for i, r := range rows {
		all[i] = keyed{r, by.of(e, r)}
	}
	slices.SortStableFunc(all, func(a, b keyed) int {
		if a.c.known != b.c.known {
			if a.c.known {
				return -1
			}
			return 1
		}
		order := cmp.Or(cmp.Compare(a.c.sort, b.c.sort), strings.Compare(a.c.text, b.c.text))
		if down {
			order = -order
		}
		return cmp.Or(order, byName(a.r, b.r))
	})
	out := make([]model.Resource, len(all))
	for i, k := range all {
		out[i] = k.r
	}
	return out
}

// engineProblem is why the Containers list is empty while the engine does
// not answer, in the words of the alert the store raised for it.
func engineProblem(snapshot *store.Snapshot) (title, body string, alert model.Alert) {
	for _, alert := range snapshot.Alerts {
		if alert.ID == "containers-permission" || alert.ID == "containers-not-running" {
			return alert.Title, alert.Body, alert
		}
	}
	caps := snapshot.Host.Containers
	if !caps.Installed {
		return "No container engine", "Install Docker or Podman to manage containers here.", model.Alert{}
	}
	return caps.Engine.Label() + " isn't answering", "Ryoport keeps asking and lists its containers once it answers.", model.Alert{}
}

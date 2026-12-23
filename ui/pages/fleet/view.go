// Package fleet draws the lists of machines, servers and containers: a table
// to compare and act on while nothing is open, and a plain list beside what is.
package fleet

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/config"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// View is one section's list. Each section keeps its own, so its search,
// filter, order and place survive a visit to another section.
type View struct {
	page   store.Page
	search kit.Search
	chips  kit.Filters
	chip   int
	// group is the only one shown, or empty for all.
	group  string
	groups kit.Plaque
	// pick is groups where there is no room for its words.
	pick   kit.IconPlaque
	table  Table
	narrow Table
	shelf  shelf
	wall   wall
	look   kit.Segmented
	alerts common.Alerts

	create, second, everything kit.Plaque

	up appkit.Press

	ways kit.IconPlaque
	// focused is set until something is typed after a key moved the reader here.
	focused bool
	// kept is the filter that was dropped for what is open, until the reader
	// is back at the whole list.
	kept *narrowing
	// beside is what was open when the list was last drawn beside it.
	beside model.ID
}

// narrowing is what a list is narrowed to.
type narrowing struct {
	chip          int
	group, search string
}

// New makes the list of section page.
func New(page store.Page) *View {
	return &View{page: page, wall: wall{page: page}, table: Table{Page: page}, narrow: Table{Page: page, Narrow: true}}
}

func (v *View) ready(gtx layout.Context, e *env.Env) bool {
	return e != nil && e.Th != nil && e.Snap != nil && e.Nav != nil
}

// Layout is the whole section: its table over the full work area.
func (v *View) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if !v.ready(gtx, e) {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	th := e.Th
	v.beside = ""
	if k := v.kept; k != nil {
		v.chip, v.group, v.kept = k.chip, k.group, nil
		v.search.SetText(k.search)
	}
	v.offers(gtx, e)
	// the bar and the head ask which rows there are before the table is drawn
	e.Nav.Rows = v.table.order
	if !v.listed(e) {
		e.Nav.Rows = v.wall.order
	}
	side := th.Sp.S5
	if gtx.Constraints.Max.X < gtx.Dp(560) {
		side = th.Sp.S3
	}
	size := gtx.Constraints.Max
	v.wall.at = image.Pt(gtx.Dp(side), size.Y)
	shelves := v.page == store.PageContainers && e.Snap.Host.Containers.Reachable
	tab := shelfContainers
	if shelves {
		tab = v.shelf.tab(e)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutHead(gtx, e, tab) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S3, Right: side, Left: side}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.layoutBody(gtx, e, shelves, tab) })
		}),
	)
}

func (v *View) layoutBody(gtx layout.Context, e *env.Env, shelves bool, tab string) layout.Dimensions {
	th := e.Th
	var children []layout.FlexChild
	if shelves {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.shelf.layoutTabs(gtx, e) }))
	}
	if tab != shelfContainers {
		e.Nav.Rows, e.Nav.Marked = nil, nil
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return v.shelf.Layout(gtx, e, tab, v.search.Text())
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	rows := v.found(e)
	if sectionCount(v.page, e.Snap.Resources) > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutChips(gtx, e, rows) }))
	}
	if alerts := engineAlerts(e.Snap, v.page); len(alerts) > 0 && (v.page == store.PageMachines || sectionCount(v.page, e.Snap.Resources) > 0) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.alerts.Layout(gtx, e, alerts) })
		}))
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return v.layoutTable(gtx, e, rows) }))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// engineAlerts say what keeps machines or containers from running here at all.
func engineAlerts(s *store.Snapshot, page store.Page) []model.Alert {
	about := map[store.Page][]string{store.PageMachines: {"engine-missing", "kvm-unavailable"}, store.PageContainers: {"containers-permission", "containers-not-running"}}[page]
	return slices.DeleteFunc(slices.Clone(s.Alerts), func(a model.Alert) bool { return !slices.Contains(about, a.ID) })
}

// Beside is the list next to an open page.
func (v *View) Beside(gtx layout.Context, e *env.Env) layout.Dimensions {
	if !v.ready(gtx, e) {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	th := e.Th
	// a form for something new stands beside everything there is
	if v.everything.Clicked(gtx) || e.Nav.Draft.Kind != env.DraftNone {
		v.chip, v.group = 0, ""
	}
	v.follow(e)
	return layout.Inset{Top: th.Sp.S3, Right: th.Sp.S2, Bottom: th.Sp.S2, Left: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutUp(gtx, e) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutSearch(gtx, e, "Search") }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if v.chip == 0 && v.group == "" {
					return layout.Dimensions{}
				}
				v.everything.Small, v.everything.Kind, v.everything.Icon = true, kit.PlaqueQuiet, icons.Close
				v.everything.Label = "Only " + v.narrowed()
				return v.everything.Layout(gtx, th)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				rows := filterRows(v.found(e), chipsOf(v.page)[v.chip].admits)
				if len(rows) == 0 {
					e.Nav.Rows = nil
					none := "Nothing matches."
					if sectionCount(v.page, e.Snap.Resources) == 0 {
						none = "No " + strings.ToLower(sectionTitle(v.page)) + " yet."
					}
					return layout.Inset{Top: th.Sp.S4, Left: th.Sp.S2}.Layout(gtx, kit.Text(th, th.T.Body, th.R.Fg2, none))
				}
				return v.narrow.Layout(gtx, e, groupRows(v.page, rows))
			}),
		)
	})
}

// follow drops the filter when something it hides is opened from elsewhere: a
// list without what is open tells of another place. What the filter let in and
// then changed stays.
func (v *View) follow(e *env.Env) {
	id := e.Nav.Selected
	if id == v.beside {
		return
	}
	v.beside = id
	r, ok := e.Snap.Resource(id)
	if !ok || !v.page.Lists(r.Kind) {
		return
	}
	if !slices.ContainsFunc(filterRows(v.found(e), chipsOf(v.page)[v.chip].admits), func(r model.Resource) bool { return r.ID == id }) {
		if v.kept == nil {
			v.kept = &narrowing{v.chip, v.group, v.search.Text()}
		}
		v.chip, v.group = 0, ""
		v.search.SetText("")
	}
}

// layoutUp names the section and leads back to its table.
func (v *View) layoutUp(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	if v.up.Clicked(gtx) {
		e.Nav.Clear()
	}
	gtx = full(gtx, 36)
	return v.up.Layout(gtx, th, "All "+strings.ToLower(sectionTitle(v.page)), th.Spec().Corner.Nav, false, false, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return layout.Inset{Left: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
					layout.Rigid(appkit.Icon(th, icons.ArrowBack, 18, th.R.Fg2)),
					layout.Rigid(kit.Text(th, th.T.Title, th.R.Fg, "All "+strings.ToLower(sectionTitle(v.page)))),
				)
			})
		})
	})
}

// headline is a page's name and how it is, on one line.
func headline(gtx layout.Context, e *env.Env, title string, how sentence) layout.Dimensions {
	th := e.Th
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: th.Sp.S3}.Layout(gtx, kit.Text(th, th.T.Section, th.R.Fg, title))
		}),
		layout.Rigid(kit.Text(th, th.T.Body, th.R.Fg2, how.text)),
		layout.Rigid(kit.Text(th, th.T.Body, th.R.Amber, how.alarm)),
	)
}

// layoutHead is the title, how the section is, the search and what it makes.
func (v *View) layoutHead(gtx layout.Context, e *env.Env, tab string) layout.Dimensions {
	th := e.Th
	title := func(gtx layout.Context) layout.Dimensions {
		return headline(gtx, e, sectionTitle(v.page), sectionSentence(v.page, e.Snap))
	}
	create := func(gtx layout.Context) layout.Dimensions {
		if v.page == store.PageContainers && !e.Snap.Host.Containers.Reachable {
			return layout.Dimensions{}
		}
		v.create.Small, v.create.Kind, v.create.Icon, v.create.Label = true, kit.PlaqueGold, icons.Add, "New machine"
		if v.page == store.PageServers {
			v.create.Label = "Add server"
		} else if v.page == store.PageContainers {
			v.create.Label = "Run container"
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.create.Layout(gtx, th) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if v.ways.Clicked(gtx) {
					e.Nav.OpenMenu(acts.New(e, v.page))
				}
				v.ways.Small, v.ways.Kind, v.ways.Icon, v.ways.Description = true, kit.PlaqueTonal, icons.ExpandMore, "More ways to add"
				return v.ways.Layout(gtx, th)
			}),
		)
	}
	placeholder := "Search " + strings.ToLower(sectionTitle(v.page))
	if tab != shelfContainers {
		placeholder = "Search " + strings.ToLower(tab)
	}
	search := func(gtx layout.Context) layout.Dimensions { return v.layoutSearch(gtx, e, placeholder) }
	return common.Top(gtx, e, title, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(360))
		return search(gtx)
	}, create)
}

func (v *View) layoutSearch(gtx layout.Context, e *env.Env, placeholder string) layout.Dimensions {
	v.search.Submit = true
	for {
		got, ok := gtx.Event(
			key.Filter{Focus: &v.search.Editor, Name: key.NameDownArrow},
			key.Filter{Focus: &v.search.Editor, Name: key.NameUpArrow},
		)
		if !ok {
			break
		}
		if press, ok := got.(key.Event); ok && press.State == key.Press {
			delta := 1
			if press.Name == key.NameUpArrow {
				delta = -1
			}
			e.Nav.Move(delta)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	for {
		got, ok := v.search.Update(gtx)
		if !ok {
			break
		}
		switch got.(type) {
		case widget.ChangeEvent:
			// the key that brings the reader here is not what they look for
			if v.focused && v.search.Text() == "/" {
				v.search.SetText("")
			}
			v.focused = false
		case widget.SubmitEvent:
			if e.Nav.Cursor == "" || !slices.Contains(e.Nav.Rows, e.Nav.Cursor) {
				e.Nav.Move(-len(e.Nav.Rows) - 1)
			}
			if id := e.Nav.Cursor; id != "" && slices.Contains(e.Nav.Rows, id) {
				gtx.Execute(key.FocusCmd{})
				e.Nav.Select(id)
			}
		}
	}
	if e.Nav.Draft.Kind != env.DraftInstant && !e.Nav.ReadingLog() && e.Nav.TakeFocusSearch() {
		v.search.Focus(gtx)
		v.search.SetCaret(v.search.Len(), 0)
		v.focused = true
	}
	v.search.Placeholder, v.search.Hint = placeholder, "/"
	return appkit.Search(gtx, e.Th, &v.search)
}

func (v *View) layoutChips(gtx layout.Context, e *env.Env, rows []model.Resource) layout.Dimensions {
	chips := chipsOf(v.page)
	v.chips.Labels, v.chips.Counts = make([]string, len(chips)), make([]int, len(chips))
	for i, c := range chips {
		v.chips.Labels[i], v.chips.Counts[i] = c.label, len(filterRows(rows, c.admits))
	}
	v.chips.Selected = v.chip
	looks := func(gtx layout.Context) layout.Dimensions {
		v.look.Labels, v.look.Selected = []string{"Tiles", "List"}, 0
		if v.listed(e) {
			v.look.Selected = 1
		}
		dims := v.look.Layout(gtx, e.Th)
		if i, ok := v.look.Changed(); ok {
			page := string(v.page)
			e.Ops.UpdateSettings(func(settings *config.Settings) {
				settings.Lists = slices.DeleteFunc(settings.Lists, func(p string) bool { return p == page })
				if i == 1 {
					settings.Lists = append(settings.Lists, page)
				}
			})
		}
		return dims
	}
	named := groupsOf(v.page, e.Snap.Resources)
	if a, b := v.groups.Clicked(gtx), v.pick.Clicked(gtx); a || b {
		e.Nav.OpenMenu(v.groupActs(named))
	}
	group := func(gtx layout.Context) layout.Dimensions {
		if len(named) < 2 {
			return layout.Dimensions{}
		}
		v.groups.Small, v.groups.Kind, v.groups.Icon, v.groups.Label = true, kit.PlaqueQuiet, icons.ExpandMore, everyGroup(v.page, named)
		if v.group != "" {
			v.groups.Kind, v.groups.Label = kit.PlaqueTonal, v.group
		}
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(180))
		return v.groups.Layout(gtx, e.Th)
	}
	pick := func(gtx layout.Context) layout.Dimensions {
		if len(named) < 2 || v.group != "" {
			return layout.Dimensions{}
		}
		v.pick.Small, v.pick.Kind, v.pick.Icon, v.pick.Description = true, kit.PlaqueQuiet, icons.ExpandMore, "Show one "+groupWord(v.page)
		return v.pick.Layout(gtx, e.Th)
	}
	filters := func(gtx layout.Context) layout.Dimensions {
		dims := v.chips.Layout(gtx, e.Th)
		if i, ok := v.chips.Changed(); ok {
			v.chip = i
			gtx.Execute(op.InvalidateCmd{})
		}
		return dims
	}
	return layout.Inset{Bottom: e.Th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		beside := group
		if gtx.Constraints.Max.X < gtx.Dp(760) {
			beside = pick
		}
		line := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx, layout.Rigid(filters), layout.Rigid(beside))
		}
		if gtx.Constraints.Max.X < gtx.Dp(580) {
			looks = func(layout.Context) layout.Dimensions { return layout.Dimensions{} }
		}
		first := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S4)}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					dims := line(gtx)
					dims.Size.X = gtx.Constraints.Max.X
					return dims
				}),
				layout.Rigid(looks),
			)
		}
		if gtx.Constraints.Max.X >= gtx.Dp(760) || v.group == "" {
			return first(gtx)
		}
		return common.Stack(gtx, e.Th.Sp.S2, first, group)
	})
}

// found are the section's rows in the chosen group that the search finds.
func (v *View) found(e *env.Env) []model.Resource {
	rows := rowsOf(e.Snap.Resources, v.page, v.search.Text())
	if v.group == "" {
		return rows
	}
	if !slices.Contains(groupsOf(v.page, e.Snap.Resources), v.group) {
		v.group = "" // its last member left
		return rows
	}
	return filterRows(rows, func(r model.Resource) bool { return groupOf(r) == v.group || v.group == here && r.Host == "" })
}

// narrowed says what the list is narrowed to.
func (v *View) narrowed() string {
	var words []string
	if v.chip != 0 {
		words = append(words, strings.ToLower(chipsOf(v.page)[v.chip].label))
	}
	if v.group != "" {
		switch {
		case v.group == here:
			words = append(words, "on this computer")
		case strings.HasPrefix(v.group, "On "):
			words = append(words, "on "+strings.TrimPrefix(v.group, "On "))
		default:
			words = append(words, "in "+v.group)
		}
	}
	return strings.Join(words, " ")
}

func (v *View) groupActs(names []string) []env.Act {
	pick := func(label, group string) env.Act {
		return env.Act{ID: "group:" + group, Label: label, Run: func() { v.group = group }}
	}
	out := []env.Act{pick(everyGroup(v.page, names), "")}
	for _, name := range names {
		act := pick(name, name)
		act.Group = 1
		if !isHost(name) {
			act.Group = 2
			if v.page == store.PageContainers {
				act.Label = "Project " + name
			}
		}
		out = append(out, act)
	}
	return out
}

// listed is set where the reader has this section as a table and not as
// pictures.
func (v *View) listed(e *env.Env) bool { return slices.Contains(e.Snap.Settings.Lists, string(v.page)) }

func sectionCount(page store.Page, resources []model.Resource) int {
	return len(rowsOf(resources, page, ""))
}

func (v *View) layoutTable(gtx layout.Context, e *env.Env, rows []model.Resource) layout.Dimensions {
	// an engine that does not answer lists nothing: say why
	some := sectionCount(v.page, e.Snap.Resources) > 0
	if v.page == store.PageContainers && !e.Snap.Host.Containers.Reachable && !some {
		return v.layoutEmpty(gtx, e)
	}
	if !some && !e.Snap.Loaded[sectionSource(v.page)] {
		return kit.Skeleton{Active: true, Rows: 6}.Layout(gtx, e.Th)
	}
	if !some {
		return v.layoutEmpty(gtx, e)
	}
	rows = filterRows(rows, chipsOf(v.page)[v.chip].admits)
	if len(rows) == 0 {
		e.Nav.Rows, e.Nav.Marked = nil, nil
		if v.everything.Clicked(gtx) {
			v.chip, v.group = 0, ""
			v.search.SetText("")
		}
		v.everything.Small, v.everything.Kind, v.everything.Icon, v.everything.Label = true, kit.PlaqueTonal, icons.Close, "Show everything"
		title, body := "Nothing matches", "Try another word or another filter."
		if v.search.Text() == "" {
			title, body = "Nothing here", "No "+strings.ToLower(sectionTitle(v.page))+" are "+v.narrowed()+"."
			if chipsOf(v.page)[v.chip].label == "Problems" {
				title, body = "No problems", "Everything here is as it should be."
			}
		}
		return kit.Empty{Icon: icons.Search, Title: title, Body: body, Actions: []*kit.Plaque{&v.everything}}.Layout(gtx, e.Th)
	}
	if v.listed(e) {
		return v.table.Layout(gtx, e, groupRows(v.page, rows))
	}
	// what is last on the page reaches its foot
	v.wall.at.Y -= gtx.Constraints.Max.Y
	return v.wall.Layout(gtx, e, groupRows(v.page, rows))
}

// offers runs what the section's create buttons do.
func (v *View) offers(gtx layout.Context, e *env.Env) {
	first, second := v.create.Clicked(gtx), v.second.Clicked(gtx)
	switch {
	case !first && !second:
	case v.page == store.PageServers:
		e.Nav.Open(env.Draft{Kind: env.DraftServer})
	case v.page == store.PageContainers && e.Snap.Host.Containers.Reachable:
		e.Nav.Open(env.Draft{Kind: env.DraftContainer})
	case v.page == store.PageContainers:
		if _, _, alert := engineProblem(e.Snap); alert.Fix != model.FixNone {
			common.ApplyFix(e, alert)
		}
	default:
		e.Nav.Go(store.PageCreate)
		e.Ops.LoadCatalog(false)
	}
}

func (v *View) layoutEmpty(gtx layout.Context, e *env.Env) layout.Dimensions {
	e.Nav.Rows, e.Nav.Marked = nil, nil
	v.second.Small, v.second.Kind = false, kit.PlaqueGold
	switch v.page {
	case store.PageServers:
		v.second.Icon, v.second.Label = icons.Add, "Add a server"
		return kit.Empty{Icon: icons.Dns, Title: "No servers yet", Body: "Add a computer you reach over SSH. The arrow beside Add server is for serial, Telnet, RDP and VNC.", Actions: []*kit.Plaque{&v.second}}.Layout(gtx, e.Th)
	case store.PageContainers:
		if !e.Snap.Host.Containers.Reachable {
			title, body, alert := engineProblem(e.Snap)
			empty := kit.Empty{Icon: icons.DeployedCode, Title: title, Body: body}
			if label, icon := common.FixAction(alert.Fix); label != "" {
				v.create.Small, v.create.Kind, v.create.Icon, v.create.Label = false, kit.PlaqueGold, icon, label
				empty.Actions = []*kit.Plaque{&v.create}
			}
			return empty.Layout(gtx, e.Th)
		}
		v.second.Icon, v.second.Label = icons.Add, "Run a container"
		return kit.Empty{Icon: icons.DeployedCode, Title: "No containers yet", Body: "Run one from an image, or start a compose file with the arrow beside Run container. Those you run elsewhere show here too.", Actions: []*kit.Plaque{&v.second}}.Layout(gtx, e.Th)
	}
	v.second.Icon, v.second.Label = icons.Add, "Make a machine"
	return kit.Empty{Icon: icons.Computer, Title: "No machines yet", Body: "Pick a system and Ryoport downloads it and sets it up. The arrow beside New machine takes an ISO you have.", Actions: []*kit.Plaque{&v.second}}.Layout(gtx, e.Th)
}

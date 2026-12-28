// Package fleet draws the lists of machines, servers and containers: a table
// to compare and act on while nothing is open, and a plain list beside what is.
package fleet

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/config"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// View is one section's list. Each section keeps its own, so its filter,
// order and place survive a visit to another section.
type View struct {
	page  store.Page
	chips kit.Filters
	chip  int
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
	// kept is the filter that was dropped for what is open, until the reader
	// is back at the whole list.
	kept *narrowing
	// beside is what was open when the list was last drawn beside it.
	beside model.ID
}

// narrowing is what a list is narrowed to.
type narrowing struct {
	chip         int
	group, query string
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
		if !e.Nav.Palette && e.Nav.Query == "" {
			e.Nav.Query = k.query
		}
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
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutHead(gtx, e, shelves, tab) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: th.Sp.S3, Right: side, Left: side}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.layoutBody(gtx, e, shelves, tab) })
		}),
	)
}

func (v *View) layoutBody(gtx layout.Context, e *env.Env, shelves bool, tab string) layout.Dimensions {
	th := e.Th
	var children []layout.FlexChild
	if tab != shelfContainers {
		e.Nav.Rows, e.Nav.Marked = nil, nil
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return v.shelf.Layout(gtx, e, tab)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	rows := v.sifted(e)
	if shelves && sectionCount(v.page, e.Snap.Resources) > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.layoutChips(gtx, e) })
		}))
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
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if v.chip == 0 && v.group == "" {
					return layout.Dimensions{}
				}
				v.everything.Small, v.everything.Kind, v.everything.Icon = true, kit.PlaqueQuiet, icons.Close
				v.everything.Label = i18n.Tf("Only %s", v.narrowed())
				return v.everything.Layout(gtx, th)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				rows := v.sifted(e)
				if len(rows) == 0 {
					e.Nav.Rows = nil
					none := i18n.T("Nothing matches.")
					if sectionCount(v.page, e.Snap.Resources) == 0 {
						none = sectionWords(v.page, i18n.T("No machines yet."), i18n.T("No servers yet."), i18n.T("No containers yet."))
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
	if !slices.ContainsFunc(v.found(e, e.Nav.Words()), func(r model.Resource) bool { return r.ID == id }) {
		if v.kept == nil {
			v.kept = &narrowing{v.chip, v.group, e.Nav.Words()}
		}
		v.chip, v.group = 0, ""
		e.Nav.Query, e.Nav.Typing = "", ""
	}
}

// layoutUp names the section and leads back to its table.
func (v *View) layoutUp(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	if v.up.Clicked(gtx) {
		e.Nav.Clear()
	}
	gtx = full(gtx, 36)
	return v.up.Layout(gtx, th, sectionWords(v.page, i18n.T("All machines"), i18n.T("All servers"), i18n.T("All containers")), th.Spec().Corner.Nav, false, false, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return layout.Inset{Left: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
					layout.Rigid(appkit.Icon(th, icons.ArrowBack, 18, th.R.Fg2)),
					layout.Rigid(kit.Text(th, th.T.Title, th.R.Fg, sectionWords(v.page, i18n.T("All machines"), i18n.T("All servers"), i18n.T("All containers")))),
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
		layout.Rigid(alarmLine(th, how)),
	)
}

// alarmLine keeps both parts the same size, two sizes on one line looks broken
func alarmLine(th *theme.Theme, how sentence) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		style := common.FitStyle(gtx, th, th.T.Body, how.text, how.alarm)
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(kit.Text(th, style, th.R.Fg2, how.text)),
			layout.Rigid(kit.Text(th, style, th.R.Amber, how.alarm)),
		)
	}
}

// layoutHead is the title, how the section is, its tabs or filters, how it is
// shown and what it makes.
func (v *View) layoutHead(gtx layout.Context, e *env.Env, shelves bool, tab string) layout.Dimensions {
	th, some := e.Th, sectionCount(v.page, e.Snap.Resources)
	title := func(gtx layout.Context) layout.Dimensions {
		return headline(gtx, e, sectionTitle(v.page), sectionSentence(v.page, e.Snap))
	}
	create := func(gtx layout.Context) layout.Dimensions {
		if v.page == store.PageContainers && !e.Snap.Host.Containers.Reachable {
			return layout.Dimensions{}
		}
		v.create.Small, v.create.Kind, v.create.Icon, v.create.Label = true, kit.PlaqueGold, icons.Add, i18n.T("New machine")
		if v.page == store.PageServers {
			v.create.Label = i18n.T("Add server")
		} else if v.page == store.PageContainers {
			v.create.Label = i18n.T("Run container")
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if tab != shelfContainers || some == 0 || e.Class == env.Compact {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.layoutLook(gtx, e) })
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.create.Layout(gtx, th) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if v.ways.Clicked(gtx) {
					e.Nav.OpenMenu(acts.New(e, v.page))
				}
				v.ways.Small, v.ways.Kind, v.ways.Icon, v.ways.Description = true, kit.PlaqueTonal, icons.ExpandMore, i18n.T("More ways to add")
				return v.ways.Layout(gtx, th)
			}),
		)
	}
	var rise layout.Widget
	switch {
	case shelves:
		rise = func(gtx layout.Context) layout.Dimensions { return v.shelf.layoutTabs(gtx, e) }
	case some > 0:
		rise = func(gtx layout.Context) layout.Dimensions { return v.layoutChips(gtx, e) }
	}
	return common.Top(gtx, e, title, rise, create)
}

// layoutLook chooses between tiles and a list.
func (v *View) layoutLook(gtx layout.Context, e *env.Env) layout.Dimensions {
	v.look.Labels, v.look.Selected = []string{i18n.T("Tiles"), i18n.T("List")}, 0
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

// layoutChips are the filters, with how many rows each would show.
func (v *View) layoutChips(gtx layout.Context, e *env.Env) layout.Dimensions {
	chips, rows := chipsOf(v.page), v.grouped(e, e.Nav.Words())
	if e.Nav.Palette && len(v.found(e, e.Nav.Words())) == 0 {
		rows = v.grouped(e, "")
	}
	v.chips.Labels, v.chips.Counts = make([]string, len(chips)), make([]int, len(chips))
	for i, c := range chips {
		v.chips.Labels[i], v.chips.Counts[i] = c.label, len(filterRows(rows, c.admits))
	}
	v.chips.Selected = v.chip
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
		v.pick.Small, v.pick.Kind, v.pick.Icon, v.pick.Description = true, kit.PlaqueQuiet, icons.ExpandMore, showOne(v.page)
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
	beside := group
	if gtx.Constraints.Max.X < gtx.Dp(760) {
		beside = pick
	}
	line := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx, layout.Rigid(filters), layout.Rigid(beside))
	}
	if gtx.Constraints.Max.X >= gtx.Dp(760) || v.group == "" {
		return line(gtx)
	}
	return common.Stack(gtx, e.Th.Sp.S2, line, group)
}

// sifted are the rows the list shows, by its filters and the bar's words.
func (v *View) sifted(e *env.Env) []model.Resource {
	return env.Sift(e.Nav, strings.ToLower(sectionTitle(v.page)), func(words string) []model.Resource { return v.found(e, words) })
}

// found are the rows the filters let through that hold words.
func (v *View) found(e *env.Env, words string) []model.Resource {
	return filterRows(v.grouped(e, words), chipsOf(v.page)[v.chip].admits)
}

// grouped are the section's rows in the chosen group that hold words.
func (v *View) grouped(e *env.Env, words string) []model.Resource {
	rows := rowsOf(e.Snap.Resources, v.page, words)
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
			words = append(words, i18n.T("on this computer"))
		case isHost(v.group):
			host, _ := hostOf(v.group)
			words = append(words, i18n.Tf("on %s", host))
		default:
			words = append(words, i18n.Tf("in %s", v.group))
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
				act.Label = i18n.Tf("Project %s", name)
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
	if len(rows) == 0 {
		e.Nav.Rows, e.Nav.Marked = nil, nil
		if v.everything.Clicked(gtx) {
			v.chip, v.group = 0, ""
			e.Nav.Query = ""
		}
		v.everything.Small, v.everything.Kind, v.everything.Icon, v.everything.Label = true, kit.PlaqueTonal, icons.Close, i18n.T("Show everything")
		title, body := i18n.T("Nothing matches"), i18n.T("Try another word or another filter.")
		if e.Nav.Query == "" {
			title = i18n.T("Nothing here")
			// a state word cannot agree with its noun in other languages
			if len(i18n.Table()) == 0 {
				body = fmt.Sprintf(sectionWords(v.page, "No machines are %s.", "No servers are %s.", "No containers are %s."), v.narrowed())
			}
			if chipsOf(v.page)[v.chip].label == i18n.T("Problems") {
				title, body = i18n.T("No problems"), i18n.T("Everything here is as it should be.")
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
		v.second.Icon, v.second.Label = icons.Add, i18n.T("Add a server")
		return kit.Empty{Icon: icons.Dns, Title: i18n.T("No servers yet"), Body: i18n.T("Add a computer you reach over SSH. The arrow beside Add server is for serial, Telnet, RDP and VNC."), Actions: []*kit.Plaque{&v.second}}.Layout(gtx, e.Th)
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
		v.second.Icon, v.second.Label = icons.Add, i18n.T("Run a container")
		return kit.Empty{Icon: icons.DeployedCode, Title: i18n.T("No containers yet"), Body: i18n.T("Run one from an image, or start a compose file with the arrow beside Run container. Those you run elsewhere show here too."), Actions: []*kit.Plaque{&v.second}}.Layout(gtx, e.Th)
	}
	v.second.Icon, v.second.Label = icons.Add, i18n.T("Make a machine")
	return kit.Empty{Icon: icons.Computer, Title: i18n.T("No machines yet"), Body: i18n.T("Pick a system and Ryoport downloads it and sets it up. The arrow beside New machine takes an ISO you have."), Actions: []*kit.Plaque{&v.second}}.Layout(gtx, e.Th)
}

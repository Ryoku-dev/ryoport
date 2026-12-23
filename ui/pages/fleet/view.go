// Package fleet draws the lists of machines, servers and containers: a table
// to compare and act on while nothing is open, and a plain list beside what is.
package fleet

import (
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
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
	table  Table
	narrow Table
	shelf  shelf
	alerts common.Alerts

	create, second, everything kit.Plaque

	up appkit.Press

	ways kit.IconPlaque
	foot chosen
	// focused is set until something is typed after a key moved the reader here.
	focused bool
}

// New makes the list of section page.
func New(page store.Page) *View {
	return &View{page: page, table: Table{Page: page}, narrow: Table{Page: page, Narrow: true}}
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
	v.offers(gtx, e)
	// the foot is laid out before the table and asks which rows are chosen
	e.Nav.Rows = v.table.order
	side := th.Sp.S5
	if gtx.Constraints.Max.X < gtx.Dp(560) {
		side = th.Sp.S3
	}
	shelves := v.page == store.PageContainers && e.Snap.Host.Containers.Reachable
	tab := shelfContainers
	if shelves {
		tab = v.shelf.tab(e)
	}
	return layout.Inset{Top: th.Sp.S3, Right: side, Left: side, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutHead(gtx, e, tab) })}
		if shelves {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.shelf.layoutTabs(gtx, e) }))
		}
		if tab != shelfContainers {
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return v.shelf.Layout(gtx, e, tab, v.search.Text())
			}))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
		rows := rowsOf(e.Snap.Resources, v.page, v.search.Text())
		if sectionCount(v.page, e.Snap.Resources) > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutChips(gtx, e, rows) }))
		}
		if alerts := engineAlerts(e.Snap); v.page == store.PageMachines && len(alerts) > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.alerts.Layout(gtx, e, alerts) })
			}))
		}
		children = append(children,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return v.layoutTable(gtx, e, rows) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.foot.Layout(gtx, e, footLine(v.page, e.Snap)) }),
		)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// engineAlerts say what keeps machines from starting at all.
func engineAlerts(s *store.Snapshot) []model.Alert {
	return slices.DeleteFunc(slices.Clone(s.Alerts), func(a model.Alert) bool { return a.ID != "engine-missing" && a.ID != "kvm-unavailable" })
}

// Beside is the list next to an open page.
func (v *View) Beside(gtx layout.Context, e *env.Env) layout.Dimensions {
	if !v.ready(gtx, e) {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	th := e.Th
	if v.everything.Clicked(gtx) {
		v.chip = 0
	}
	return layout.Inset{Top: th.Sp.S3, Right: th.Sp.S2, Bottom: th.Sp.S2, Left: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutUp(gtx, e) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.layoutSearch(gtx, e, "Search") }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if v.chip == 0 {
					return layout.Dimensions{}
				}
				v.everything.Small, v.everything.Kind, v.everything.Icon = true, kit.PlaqueQuiet, icons.Close
				v.everything.Label = "Only " + strings.ToLower(chipsOf(v.page)[v.chip].label)
				return v.everything.Layout(gtx, th)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				rows := filterRows(rowsOf(e.Snap.Resources, v.page, v.search.Text()), chipsOf(v.page)[v.chip].admits)
				if len(rows) == 0 {
					e.Nav.Rows = nil
					return layout.Inset{Top: th.Sp.S4, Left: th.Sp.S2}.Layout(gtx, kit.Text(th, th.T.Body, th.R.Fg2, "Nothing matches."))
				}
				return v.narrow.Layout(gtx, e, groupRows(v.page, rows))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.foot.Layout(gtx, e, "") }),
		)
	})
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
		if v.page == store.PageContainers {
			return layout.Dimensions{}
		}
		v.create.Small, v.create.Kind, v.create.Icon, v.create.Label = true, kit.PlaqueGold, icons.Add, "New machine"
		if v.page == store.PageServers {
			v.create.Label = "Add server"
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
	return layout.Inset{Bottom: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		row := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}
		if gtx.Constraints.Max.X < gtx.Dp(700) {
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return row.Layout(gtx, layout.Flexed(1, title), layout.Rigid(create))
				}),
				layout.Rigid(search),
			)
		}
		return row.Layout(gtx, layout.Flexed(1, title), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(260))
			return search(gtx)
		}), layout.Rigid(create))
	})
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
	if e.Nav.Draft.Kind != env.DraftInstant && e.Nav.TakeFocusSearch() {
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
	return layout.Inset{Bottom: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		dims := v.chips.Layout(gtx, e.Th)
		if i, ok := v.chips.Changed(); ok {
			v.chip = i
			gtx.Execute(op.InvalidateCmd{})
		}
		return dims
	})
}

func sectionCount(page store.Page, resources []model.Resource) int {
	return len(rowsOf(resources, page, ""))
}

func (v *View) layoutTable(gtx layout.Context, e *env.Env, rows []model.Resource) layout.Dimensions {
	// an engine that does not answer lists nothing: say why
	if v.page == store.PageContainers && !e.Snap.Host.Containers.Reachable {
		return v.layoutEmpty(gtx, e)
	}
	if !e.Snap.Loaded[sectionSource(v.page)] {
		return kit.Skeleton{Active: true, Rows: 6}.Layout(gtx, e.Th)
	}
	if sectionCount(v.page, e.Snap.Resources) == 0 {
		return v.layoutEmpty(gtx, e)
	}
	rows = filterRows(rows, chipsOf(v.page)[v.chip].admits)
	if len(rows) == 0 {
		if v.everything.Clicked(gtx) {
			v.chip = 0
			v.search.SetText("")
		}
		v.everything.Small, v.everything.Kind, v.everything.Icon, v.everything.Label = true, kit.PlaqueTonal, icons.Close, "Show everything"
		title, body := "Nothing matches", "Try another word or another filter."
		if v.search.Text() == "" {
			title, body = "Nothing here", "No "+strings.ToLower(sectionTitle(v.page))+" are "+strings.ToLower(chipsOf(v.page)[v.chip].label)+"."
			if chipsOf(v.page)[v.chip].label == "Problems" {
				title, body = "No problems", "Everything here is as it should be."
			}
		}
		return kit.Empty{Icon: icons.Search, Title: title, Body: body, Actions: []*kit.Plaque{&v.everything}}.Layout(gtx, e.Th)
	}
	return v.table.Layout(gtx, e, groupRows(v.page, rows))
}

// chosen is the foot of a table: what is chosen in it and what to do with
// it, or else a quiet line.
type chosen struct {
	bar   acts.Bar
	clear kit.Plaque
}

func (c *chosen) Layout(gtx layout.Context, e *env.Env, line string) layout.Dimensions {
	th := e.Th
	if n := len(e.Nav.Marked); n > 0 {
		if c.clear.Clicked(gtx) {
			e.Nav.Marked = nil
			gtx.Execute(op.InvalidateCmd{})
		}
		buttons := []layout.Widget{kit.Text(th, th.T.Row, th.R.Fg, strconv.Itoa(n)+" chosen")}
		buttons = append(buttons, c.bar.All(e, acts.Bulk(e, e.Nav.Targets()))...)
		buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
			c.clear.Small, c.clear.Kind, c.clear.Icon, c.clear.Label = true, kit.PlaqueQuiet, icons.Close, "Clear"
			return c.clear.Layout(gtx, th)
		})
		return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return common.Acts(gtx, th.Sp.S2, buttons...)
		})
	}
	if line == "" {
		return layout.Dimensions{}
	}
	return layout.Inset{Top: th.Sp.S2}.Layout(gtx, kit.Text(th, th.T.Caption, th.R.Fg3, line))
}

func footLine(page store.Page, s *store.Snapshot) string {
	switch page {
	case store.PageMachines:
		var parts []string
		if s.HostStats.VMDiskTotal > 0 {
			parts = append(parts, format.Bytes(int64(s.HostStats.VMDiskFree))+" free of "+format.Bytes(int64(s.HostStats.VMDiskTotal))+" for machines")
		}
		if version := strings.TrimSpace(s.Host.Engine.Version); s.Host.Engine.Ready && version != "" {
			if !strings.Contains(strings.ToLower(version), "quickemu") {
				version = "Quickemu " + version
			}
			parts = append(parts, version)
		}
		return strings.Join(parts, ", ")
	case store.PageContainers:
		caps := s.Host.Containers
		if !caps.Reachable {
			return ""
		}
		return strings.TrimSpace(caps.Engine.Label()+" "+caps.Version) + " at " + caps.Socket
	}
	return ""
}

// offers runs what the section's create buttons do.
func (v *View) offers(gtx layout.Context, e *env.Env) {
	first, second := v.create.Clicked(gtx), v.second.Clicked(gtx)
	switch {
	case !first && !second:
	case v.page == store.PageServers && first:
		e.Nav.Open(env.Draft{Kind: env.DraftServer})
	case v.page == store.PageServers:
		e.Nav.Open(env.Draft{Kind: env.DraftConsole})
	case v.page == store.PageContainers:
		if _, _, alert := engineProblem(e.Snap); alert.Fix != model.FixNone {
			common.ApplyFix(e, alert)
		}
	case first:
		e.Nav.Go(store.PageCreate)
		e.Ops.LoadCatalog(false)
	default:
		e.Nav.Open(env.Draft{Kind: env.DraftImport})
	}
}

func (v *View) layoutEmpty(gtx layout.Context, e *env.Env) layout.Dimensions {
	e.Nav.Rows = nil
	v.second.Small, v.second.Kind = true, kit.PlaqueTonal
	switch v.page {
	case store.PageServers:
		v.second.Icon, v.second.Label = icons.SettingsEthernet, "Add a console"
		return kit.Empty{Icon: icons.Dns, Title: "No servers yet", Body: "Add a server you reach over SSH, or a serial, Telnet, RDP or VNC console.", Actions: []*kit.Plaque{&v.second}}.Layout(gtx, e.Th)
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
		return kit.Empty{Icon: icons.DeployedCode, Title: "No containers yet", Body: "Containers you run with Docker or Podman show here as soon as they exist."}.Layout(gtx, e.Th)
	}
	v.second.Icon, v.second.Label = icons.Upload, "Import an ISO"
	return kit.Empty{Icon: icons.Computer, Title: "No machines yet", Body: "Make one from the catalogue, which downloads the system for you, or import an ISO you have.", Actions: []*kit.Plaque{&v.second}}.Layout(gtx, e.Th)
}

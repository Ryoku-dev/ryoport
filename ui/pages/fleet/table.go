package fleet

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
)

// Table is a run of resources a reader compares and acts on: figures in
// columns, the acts of each row at its end, and groups that act as one.
type Table struct {
	// spoke are the columns that had a value at some time.
	spoke map[string]bool
	// Page picks the columns and which acts stand in a row.
	Page store.Page
	// Narrow is the plain list beside an open page: a row is a name and its
	// state, and one click shows it.
	Narrow bool
	// shown is what the narrow list has brought into sight.
	shown model.ID
	// Fixed keeps the caller's order, with no sorting by a column.
	Fixed bool
	// Embedded is a table inside a page: the keys and the choosing of rows
	// stay with the section's own list.
	Embedded bool

	list    appkit.RowList
	rows    map[model.ID]*row
	titles  map[string]*kit.Click
	sort    string
	down    bool
	entries []entry
	order   []model.ID
	rev     uint64
	// apart is while servers run some of these too.
	apart bool
}

// entry is a line of the list: a group's title, or a row.
type entry struct {
	group *Group
	r     model.Resource
	first bool
	last  bool
}

const (
	// besideHeight holds a name over its state in the list beside a page.
	besideHeight = unit.Dp(52)
	leadWidth    = unit.Dp(38)
	markSize     = unit.Dp(22)
	nameMinimum  = unit.Dp(150)
	slotWidth    = unit.Dp(34)
)

// stateWidth is the room for how a row is. A server's says which of its
// parts is in trouble.
func (t *Table) stateWidth() unit.Dp {
	if t.Page == store.PageServers {
		return 184
	}
	return 148
}

// rowHeight is a table row's height at the reader's density.
func rowHeight(th *theme.Theme) unit.Dp {
	if th.Density == theme.Compact {
		return 32
	}
	return 40
}

// slotsOf are the acts that stand in every row, each always in the same
// place, so a column of them can be run down with the pointer.
func slotsOf(page store.Page) [][]string {
	switch page {
	case store.PageServers:
		return [][]string{{"connect", "password"}, {"files"}, {"run"}}
	case store.PageContainers:
		return [][]string{{"start", "stop"}, {"restart"}, {"logs"}, {"terminal"}, {"browser"}}
	case store.PageHome:
		return [][]string{{"start", "stop"}, {"open", "browser"}, {"terminal", "connect", "password"}}
	}
	return [][]string{{"start", "stop", "cancel"}, {"restart"}, {"terminal"}, {"open"}}
}

// shape is how much a table of some width shows.
type shape struct {
	columns []column
	slots   [][]string
	extra   int
}

func (t *Table) shape(gtx layout.Context, e *env.Env) shape {
	slots := slotsOf(t.Page)
	if t.Narrow {
		return shape{slots: slots[:1]}
	}
	width := unit.Dp(gtx.Metric.PxToDp(gtx.Constraints.Max.X))
	all := t.columns(e)
	name := nameMinimum
	if width < 720 {
		all = tight(all)
		name = 110
	}
	left := width - leadWidth - markSize - t.stateWidth() - name - slotWidth - 36
	// a column nothing has a value for is room for those that say something
	columns := slices.DeleteFunc(all, func(c column) bool { return t.sort != c.title && !t.spoke[c.title] && !t.says(e, c) })
	// and keeps it while its things restart
	if t.spoke == nil {
		t.spoke = make(map[string]bool)
	}
	for _, c := range columns {
		t.spoke[c.title] = true
	}
	// the figures one compares come before the buttons, which the menu has too
	first := unit.Dp(0)
	for _, c := range columns {
		if c.rank <= 2 && c.share || c.rank <= 1 {
			first += c.width
		}
	}
	fit := max(1, min(len(slots), int((left-first)/slotWidth)))
	slots = slots[:fit]
	left -= slotWidth * unit.Dp(fit)

	keep := make([]bool, len(columns))
	kept := 0
	for rank := range 8 {
		for i, c := range columns {
			if c.rank == rank && left >= c.width {
				left -= c.width
				keep[i] = true
				kept++
			} else if c.rank == rank {
				left = 0
			}
		}
	}
	out := shape{slots: slots}
	for i, c := range columns {
		if keep[i] {
			out.columns = append(out.columns, c)
		}
	}
	// what a wide window has left goes to the name first, then between columns
	if left > 170 && kept > 0 {
		out.extra = gtx.Dp(min(48, (left-170)/unit.Dp(kept)))
	}
	return out
}

// columns are the figures of the page, and where a thing runs once that is not
// always here.
func (t *Table) columns(e *env.Env) []column {
	out := columnsOf(t.Page)
	if t.apart {
		out = append([]column{hostColumn}, out...)
	}
	return out
}

func (t *Table) says(e *env.Env, c column) bool {
	return slices.ContainsFunc(t.entries, func(line entry) bool { return line.group == nil && c.of(e, line.r).text != "" })
}

func (t *Table) prune(s *store.Snapshot) {
	if t.rev == s.Rev && t.rows != nil {
		return
	}
	t.rev = s.Rev
	t.apart = (t.Page == store.PageMachines || t.Page == store.PageContainers) && Apart(s, t.Page)
	if t.rows == nil {
		t.rows, t.titles = make(map[model.ID]*row), make(map[string]*kit.Click)
	}
	for id := range t.rows {
		if _, ok := s.Resource(id); !ok && id.Kind() != model.KindProject {
			delete(t.rows, id)
		}
	}
}

func (t *Table) row(id model.ID) *row {
	r := t.rows[id]
	if r == nil {
		r = new(row)
		t.rows[id] = r
	}
	return r
}

// fill lines the groups up as entries and tells the keys which rows there are.
func (t *Table) fill(e *env.Env, groups []Group) {
	t.entries, t.order = t.entries[:0], t.order[:0]
	for i := range groups {
		g := &groups[i]
		if g.Title != "" {
			t.entries = append(t.entries, entry{group: g})
		}
		for n, r := range g.Rows {
			t.entries = append(t.entries, entry{r: r, first: n == 0, last: n == len(g.Rows)-1})
			t.order = append(t.order, r.ID)
		}
	}
	if t.Embedded {
		return
	}
	e.Nav.Rows = t.order
	for id := range e.Nav.Marked {
		if !slices.Contains(t.order, id) {
			delete(e.Nav.Marked, id)
		}
	}
}

// ordered applies the column the reader sorts by. Ordering by a figure reads
// across the groups, so they give way to one run.
func (t *Table) ordered(e *env.Env, groups []Group) []Group {
	pointed := false
	for _, r := range t.rows {
		pointed = pointed || r.pointed(e)
	}
	if t.sort == "" || t.Narrow || t.Fixed {
		if pointed {
			return stay(groups, t.entries)
		}
		return groups
	}
	by := column{title: i18n.T("State"), of: func(_ *env.Env, r model.Resource) cell { return words(r.State.Label()) }}
	for _, c := range t.columns(e) {
		if c.title == t.sort {
			by = c
		}
	}
	var all []model.Resource
	for _, g := range groups {
		all = append(all, g.Rows...)
	}
	all = sortRows(e, all, by, t.down)
	if pointed {
		all = held(all, t.order)
	}
	return []Group{{Rows: all}}
}

// stay keeps every row in the group it was drawn in, while the pointer is on
// one: a machine that starts would move, and leave another's button under the
// next press. With a row more or less there is nothing to keep.
func stay(groups []Group, before []entry) []Group {
	now := make(map[model.ID]model.Resource)
	for _, g := range groups {
		for _, r := range g.Rows {
			now[r.ID] = r
		}
	}
	var out []Group
	for _, line := range before {
		if line.group != nil {
			g := *line.group
			g.Rows = nil
			out = append(out, g)
			continue
		}
		r, ok := now[line.r.ID]
		if !ok {
			return groups
		}
		delete(now, r.ID)
		if len(out) == 0 {
			out = append(out, Group{})
		}
		last := &out[len(out)-1]
		last.Rows = append(last.Rows, r)
	}
	if len(now) > 0 {
		return groups
	}
	return out
}

func (t *Table) Layout(gtx layout.Context, e *env.Env, groups []Group) layout.Dimensions {
	t.prune(e.Snap)
	groups = t.ordered(e, groups)
	t.fill(e, groups)

	if !t.Embedded && e.Nav.TakeReveal() {
		if i := slices.IndexFunc(t.entries, func(line entry) bool { return line.group == nil && line.r.ID == e.Nav.Cursor }); i >= 0 {
			t.reveal(i)
		}
	}
	selected := -1
	for i, line := range t.entries {
		id := line.r.ID
		if line.group == nil && e.Nav.Shows(id) {
			selected = i
		} else if line.group != nil {
			id = model.NewID(model.KindProject, line.group.Project)
		}
		if t.Narrow && t.shown != id && e.Nav.Shows(id) {
			if t.shown = id; t.list.Position.Count == 0 {
				t.list.ScrollTo(max(0, i-4))
			} else {
				t.reveal(i)
			}
		}
	}
	t.list.Grouped, t.list.Dense = true, true
	at := t.list.Position
	t.list.Clear = at.BeforeEnd || at.First > 0 || at.Offset > 0
	inner := gtx
	if t.list.Clear {
		inner.Constraints.Max.X -= gtx.Dp(t.list.Gutter(e.Th))
	}
	look := t.shape(inner, e)
	rows := func(gtx layout.Context) layout.Dimensions {
		return t.list.Layout(gtx, e.Th, len(t.entries), selected, func(gtx layout.Context, i int) layout.Dimensions {
			line := t.entries[i]
			switch {
			case line.group == nil:
				return t.row(line.r.ID).layout(gtx, e, t, look, line)
			case line.group.Project != "":
				return t.row(model.NewID(model.KindProject, line.group.Project)).layoutProject(gtx, e, t, look, *line.group)
			}
			return t.groupTitle(gtx, e, i, *line.group)
		})
	}
	if t.Narrow {
		return rows(gtx)
	}
	return appkit.Sheet(gtx, e.Th,
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = inner.Constraints.Max.X
			return t.layoutTitles(gtx, e, look)
		},
		func(gtx layout.Context) layout.Dimensions {
			dims := rows(gtx)
			// the sheet ends where its rows do
			dims.Size.Y = min(dims.Size.Y, t.list.Height())
			return dims
		},
	)
}

// groupTitle parts the rows under it from those above.
func (t *Table) groupTitle(gtx layout.Context, e *env.Env, i int, g Group) layout.Dimensions {
	th := e.Th
	if i > 0 && !t.Narrow {
		appkit.Rule(gtx, th, 0)
	}
	return layout.Inset{Top: th.Sp.S3, Bottom: th.Sp.S1, Left: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
			layout.Rigid(kit.Text(th, th.T.Group, th.R.Fg2, g.Title)),
			layout.Rigid(kit.Text(th, th.T.Caption, th.R.Fg3, strconv.Itoa(len(g.Rows)))),
		)
	})
}

func (t *Table) reveal(index int) {
	at := t.list.Position
	switch {
	case at.Count == 0 || index <= at.First:
		// the title above a group's first row comes along
		if index > 0 && t.entries[index-1].group != nil {
			index--
		}
		t.list.ScrollTo(index)
	case index >= at.First+at.Count-1:
		t.list.ScrollTo(max(0, index-at.Count+2))
	}
}

// layoutTitles is the row of column titles. A click sorts by one: figures
// from the most, words from A.
func (t *Table) layoutTitles(gtx layout.Context, e *env.Env, look shape) layout.Dimensions {
	th := e.Th
	title := func(name string, figures bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			click := t.titles[name]
			if click == nil {
				click = new(kit.Click)
				t.titles[name] = click
			}
			sorted := t.sort == name || name == i18n.T("Name") && t.sort == ""
			if !t.Fixed && click.Clicked(gtx) {
				switch {
				case name == i18n.T("Name"):
					t.sort = ""
				case sorted && t.down != figures:
					// the third click brings the groups back
					t.sort = ""
				case sorted:
					t.down = !t.down
				default:
					t.sort, t.down = name, figures
				}
			}
			ink := th.R.Fg3
			if sorted && t.sort != "" || click.Hovered() && !t.Fixed {
				ink = th.R.Fg
			}
			words := func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(2)}.Layout(gtx,
					layout.Rigid(kit.Text(th, th.T.Detail, ink, name)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !sorted || t.sort == "" {
							return layout.Dimensions{}
						}
						icon := icons.ArrowUpward
						if t.down {
							icon = icons.ArrowDownward
						}
						return appkit.Icon(th, icon, 14, ink)(gtx)
					}),
				)
			}
			if t.Fixed {
				return words(gtx)
			}
			return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.Button.Add(gtx.Ops)
				semantic.LabelOp(i18n.Tf("Sort by %s", name)).Add(gtx.Ops)
				pointer.CursorPointer.Add(gtx.Ops)
				// the whole of the column is the button
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S2}.Layout(gtx, words)
			})
		}
	}
	cells := make([]layout.Widget, len(look.columns))
	for i, c := range look.columns {
		probe := false
		switch c.title {
		case i18n.T("Address"), i18n.T("Ports"), i18n.T("Image"), hostColumn.title:
			probe = true
		}
		cells[i] = title(c.title, !probe)
	}
	trail := gtx.Dp(slotWidth) * (len(look.slots) + 1)
	lead := leadWidth
	if t.Embedded {
		lead = th.Sp.S3
	}
	return layout.Inset{Left: lead, Right: unit.Dp(gtx.Metric.PxToDp(trail))}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return t.line(gtx, e, look, title(i18n.T("Name"), false), title(i18n.T("State"), false), cells)
	})
}

// line sets a row's parts in the table's columns; the titles use it too, so
// they stand over what they name.
func (t *Table) line(gtx layout.Context, e *env.Env, look shape, name, state layout.Widget, cells []layout.Widget) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(cells)+2)
	fixed := func(width int, w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, max(0, width-gtx.Dp(e.Th.Sp.S3))
			dims := w(gtx)
			dims.Size.X = width
			return dims
		})
	}
	children = append(children,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			width := gtx.Constraints.Max.X
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, max(0, width-gtx.Dp(e.Th.Sp.S3))
			dims := name(gtx)
			dims.Size.X = width
			return dims
		}),
		fixed(gtx.Dp(t.stateWidth())+look.extra, state),
	)
	for i, c := range cells {
		children = append(children, fixed(gtx.Dp(look.columns[i].width)+look.extra, c))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

// clicked answers a press on a row: with Ctrl it joins those chosen, with
// Shift so does everything up to it, else it opens.
func (t *Table) clicked(gtx layout.Context, e *env.Env, id model.ID, mods key.Modifiers, times int) {
	switch {
	case t.Embedded:
		e.Nav.Select(id)
	case !t.Narrow || mods.Contain(key.ModShift) || mods.Contain(key.ModShortcut):
		choose(gtx, e, id, mods)
	case times >= 2:
		acts.Main(e, id)
	default:
		e.Nav.Select(id)
	}
	// the keys act on the current row, not on the button that was clicked
	gtx.Execute(key.FocusCmd{})
	gtx.Execute(op.InvalidateCmd{})
}

// choose answers a click on a row or a tile of a section: it opens it, or
// chooses it together with others while Ctrl or Shift is held.
func choose(gtx layout.Context, e *env.Env, id model.ID, mods key.Modifiers) {
	switch {
	case mods.Contain(key.ModShift):
		e.Nav.MarkTo(id)
		e.Nav.Cursor = id
	case mods.Contain(key.ModShortcut):
		e.Nav.Mark(id)
		e.Nav.Cursor = id
	default:
		e.Nav.OpenRow(id)
	}
	gtx.Execute(key.FocusCmd{})
	gtx.Execute(op.InvalidateCmd{})
}

// ProjectCount is how much of a project runs and what is wrong with the rest,
// or what is being done to it.
func ProjectCount(rows []model.Resource) (string, model.Tone) {
	up, wrong, order := 0, map[string]int{}, []string(nil)
	for _, r := range rows {
		if r.State.Tone() == model.ToneBusy {
			return r.State.Label(), model.ToneBusy
		}
		if IsUp(r) {
			up++
		}
		if IsProblem(r) {
			word := "failed"
			if r.State == model.StateDegraded {
				word = "unhealthy"
			}
			if wrong[word]++; wrong[word] == 1 {
				order = append(order, word)
			}
		}
	}
	text, tone := i18n.Tf("%s of %s running", strconv.Itoa(up), strconv.Itoa(len(rows))), model.ToneAlive
	switch {
	case len(order) > 0:
		tone = model.ToneAttention
		for _, word := range order {
			text += ", " + strconv.Itoa(wrong[word]) + " " + word
		}
	case up == 0:
		text, tone = i18n.T("Stopped"), model.ToneIdle
	case up == len(rows):
		text = i18n.Tf("All %s running", strconv.Itoa(up))
	}
	return text, tone
}

// slot finds the act that stands in one place of a row.
func slot(list []env.Act, ids []string) (env.Act, bool) {
	for _, id := range ids {
		for _, act := range list {
			if act.Label == "" {
				continue
			}
			if act.ID == id || id == "browser" && act.Key == "O" && strings.HasPrefix(act.ID, "browser-") {
				return act, true
			}
		}
	}
	return env.Act{}, false
}

func full(gtx layout.Context, height unit.Dp) layout.Context {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(height)))
	return gtx
}

package fleet

import (
	"image"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// wall is a section as pictures: machines by their screens, servers by their
// load, containers as the stacks of their projects. It has the same rows, in
// the same order, as the table.
type wall struct {
	page    store.Page
	tiles   tiles
	stacks  stackHeads
	list    appkit.List
	reveals appkit.Reveals
	order   []model.ID
	// at is where the wall starts on its page, for a page that grows from a tile.
	at image.Point
	// high is how tall a container stands, in dp.
	high appkit.Glide
	// pointed is while the pointer is on one of them.
	pointed bool
	// live is how many stand in front as pictures. The rest are machines that
	// are off, or consoles: a picture of those says no more than a line does.
	live int
}

// band is a run of tiles of one size, in lines of so many.
type band struct {
	from, count, across int
	size                image.Point
}

func (b band) lines() int { return (b.count + b.across - 1) / b.across }

// bandAt finds the band a line is in, and the line of it that is.
func bandAt(bands []band, line int) (band, int) {
	for _, b := range bands[:len(bands)-1] {
		if line < b.lines() {
			return b, line
		}
		line -= b.lines()
	}
	return bands[len(bands)-1], line
}

const (
	screenTile = unit.Dp(280)
	offTile    = unit.Dp(240)
	offHeight  = unit.Dp(72)
	loadTile   = unit.Dp(224)
	loadHeight = unit.Dp(136)
	loadMost   = unit.Dp(232)
	stackTile  = unit.Dp(250)
	blockLeast = unit.Dp(46)
	// blockTwo is where a block has the room for its image under its name
	blockTwo = unit.Dp(56)
	// blockLand is where a block has the room to show its load as land
	blockLand = unit.Dp(96)
	blockMost = unit.Dp(128)
)

func (w *wall) Layout(gtx layout.Context, e *env.Env, groups []Group) layout.Dimensions {
	th, gap := e.Th, gtx.Dp(e.Th.Sp.S3)
	if w.tiles == nil {
		w.tiles = make(tiles)
	}
	w.tiles.prune(e)
	w.reveals.Begin(gtx, e.Frame)
	var rows []model.Resource
	for _, g := range groups {
		rows = append(rows, g.Rows...)
	}
	least, count := screenTile, len(rows)
	switch w.page {
	case store.PageMachines:
		// no titles part them here, so what runs is in front wherever it does
		slices.SortStableFunc(rows, func(a, b model.Resource) int { return machineRank(a) - machineRank(b) })
	case store.PageServers:
		least = loadTile
		// no titles here either, so those in trouble lead, and consoles come last
		slices.SortStableFunc(rows, func(a, b model.Resource) int { return serverRank(a) - serverRank(b) })
	case store.PageContainers:
		groups = stacked(groups)
		least, count, rows = stackTile, len(groups), nil
		for _, g := range groups {
			rows = append(rows, g.Rows...)
		}
	}
	pointed := false
	for _, one := range w.tiles {
		pointed = pointed || one.pointed(e)
	}
	w.pointed = pointed
	switch {
	case !pointed:
	case w.page == store.PageContainers:
		rows = nil
		for i := range groups {
			groups[i].Rows = held(groups[i].Rows, w.order)
		}
		first := make([]model.Resource, len(groups))
		for i, g := range groups {
			first[i] = g.Rows[0]
		}
		first = held(first, w.order)
		slices.SortFunc(groups, func(a, b Group) int {
			at := func(g Group) int {
				return slices.IndexFunc(first, func(r model.Resource) bool { return r.ID == g.Rows[0].ID })
			}
			return at(a) - at(b)
		})
		for _, g := range groups {
			rows = append(rows, g.Rows...)
		}
	default:
		rows = held(rows, w.order)
	}
	// a list that got longer or shorter is another one, also under the pointer
	if !pointed || len(rows) != len(w.order) {
		w.live = count
		if off := slices.IndexFunc(rows, func(r model.Resource) bool {
			return r.Kind == model.KindConsole || w.page == store.PageMachines && machineRank(r) == machineOff
		}); off > 0 {
			w.live = off
		}
	}
	off := count - w.live
	count = w.live
	w.order = w.order[:0]
	for _, r := range rows {
		w.order = append(w.order, r.ID)
	}
	e.Nav.Rows = w.order
	for id := range e.Nav.Marked {
		if !slices.Contains(w.order, id) {
			delete(e.Nav.Marked, id)
		}
	}
	width := gtx.Constraints.Max.X
	across := max(1, (width+gap)/(gtx.Dp(least)+gap))
	across = min(across, max(count, min(across, 3)))
	room := gtx.Constraints.Max.Y - foot(gtx) - gtx.Dp(th.Sp.S2)
	small := band{from: count, count: off, across: max(1, (width+gap)/(gtx.Dp(offTile)+gap))}
	small.size = image.Pt((width-(small.across-1)*gap)/small.across, gtx.Dp(offHeight))
	room -= small.lines() * (small.size.Y + gap)
	sizeFor := func(across int) (image.Point, int) {
		each, lines := (width-(across-1)*gap)/across, (count+across-1)/across
		if w.page == store.PageServers {
			return image.Pt(each, min(gtx.Dp(loadMost), max(gtx.Dp(loadHeight), (room+gap)/max(1, lines)-gap))), lines
		}
		return image.Pt(each, each*10/16), lines
	}
	size, lines := sizeFor(across)
	// a few are shown larger, for as long as all of them are in sight
	for w.page == store.PageMachines && across > 2 {
		larger, fewer := sizeFor(across - 1)
		if fewer*(larger.Y+gap)-gap > room {
			break
		}
		across--
		size, lines = larger, fewer
	}
	block := blockLeast
	if w.page == store.PageContainers {
		block = unit.Dp(w.high.To(gtx, th, float32(blockFor(groups, across, gtx.Metric.PxToDp(room)))))
	}
	bands := []band{{count: count, across: across, size: size}}
	if off > 0 {
		bands = append(bands, small)
	}
	if e.Nav.TakeReveal() && w.page != store.PageContainers {
		if at := slices.Index(w.order, e.Nav.Cursor); at >= count {
			w.reveal(lines + (at-count)/small.across)
		} else if at >= 0 {
			w.reveal(at / across)
		}
	}
	w.list.ScrollPages(gtx, e.Nav.TakeScroll())
	from := w.list.Position
	// the scroll bar stands in the page's margin, clear of the last column
	limits := gtx.Constraints
	gtx.Constraints.Max.X += gtx.Dp(th.Sp.S3)
	// top is where a line of machines or servers starts on the page
	top := func(line int) int {
		big := min(line, lines)
		return big*(size.Y+gap) + (line-big)*(small.size.Y+gap)
	}
	dims := w.list.Layout(gtx, th, lines+small.lines(), func(gtx layout.Context, line int) layout.Dimensions {
		high := 0
		part, at := bandAt(bands, line)
		for n := range min(part.across, part.count-at*part.across) {
			i, each := part.from+at*part.across+n, part.size.X
			cell := gtx
			cell.Constraints = layout.Constraints{Min: image.Pt(each, 0), Max: image.Pt(each, 1<<20)}
			offset := op.Offset(image.Pt(n*(each+gap), 0)).Push(gtx.Ops)
			dims := w.reveals.Part(cell, th, i, func(gtx layout.Context) layout.Dimensions {
				if w.page == store.PageContainers {
					return w.layoutStack(gtx, e, groups[i], block)
				}
				at := image.Pt(n*(each+gap), top(line)-top(from.First)-from.Offset)
				return w.layoutTile(gtx, e, rows[i], image.Rectangle{Max: part.size}.Add(at).Add(w.at).Add(e.At))
			})
			offset.Pop()
			high = max(high, dims.Size.Y)
		}
		if line < lines+small.lines()-1 {
			high += gap
		}
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, high)}
	})
	dims.Size = limits.Constrain(dims.Size)
	return dims
}

const machineOff = 3

func serverRank(r model.Resource) int {
	if r.Kind == model.KindConsole {
		return 3 + byNeedRank(r)
	}
	return byNeedRank(r)
}

func machineRank(r model.Resource) int {
	switch {
	case r.Pinned:
		return 0
	case IsUp(r):
		return 1
	case r.State == model.StateCreating:
		return 2
	}
	return machineOff
}

// held keeps rows where they were while the pointer is among them: one that
// starts or stops would jump, and put another under a press meant for it.
func held(rows []model.Resource, before []model.ID) []model.Resource {
	at := make(map[model.ID]int, len(before))
	for i, id := range before {
		at[id] = i
	}
	for _, r := range rows {
		if _, ok := at[r.ID]; !ok {
			return rows
		}
	}
	rows = slices.Clone(rows)
	slices.SortFunc(rows, func(a, b model.Resource) int { return at[a.ID] - at[b.ID] })
	return rows
}

// reveal brings a line of tiles into sight.
func (w *wall) reveal(line int) {
	switch at := w.list.Position; {
	case at.Count == 0 || line <= at.First:
		w.list.ScrollTo(line)
	case line >= at.First+at.Count-1:
		w.list.ScrollTo(max(0, line-at.Count+2))
	}
}

// stacked puts pinned containers back with their projects: a stack shows what
// belongs together, and a pin is not a project.
func stacked(groups []Group) []Group {
	var rows []model.Resource
	for _, g := range groups {
		rows = append(rows, g.Rows...)
	}
	var out []Group
	for _, s := range stacksOf(rows) {
		out = append(out, Group{Title: s.project, Project: s.project, Host: s.host, Rows: s.rows})
	}
	return out
}

// foot is the room the bar takes from the end of a list.
func foot(gtx layout.Context) int {
	over, _ := gtx.Values[appkit.FootKey].(int)
	return over
}

// layoutTile lays r out as a tile, which is at bounds of the window.
func (w *wall) layoutTile(gtx layout.Context, e *env.Env, r model.Resource, bounds image.Rectangle) layout.Dimensions {
	size := bounds.Size()
	gtx.Constraints = layout.Exact(size)
	one := w.tiles.of(r.ID)
	one.drawn(e)
	one.answer(gtx, e, r.ID)
	if e.Nav.Selected == r.ID {
		e.Nav.GrowFrom(bounds)
	}
	off := w.page != store.PageContainers && size.Y == gtx.Dp(offHeight)
	if off {
		one.layoutOff(gtx, e, r)
	} else if w.page == store.PageServers {
		one.layoutLoad(gtx, e, r)
	} else {
		appkit.Plate{Ink: appkit.TileInk(e.Th), Light: &one.light}.Layout(gtx, e.Th, func(gtx layout.Context) layout.Dimensions { return one.layoutScreen(gtx, e, r, false) })
	}
	corner := e.Th.Spec().Corner.Card
	if w.page != store.PageServers && !off {
		corner = float32(gtx.Metric.PxToDp(int(appkit.PlateCorner(gtx, e.Th))))
	}
	one.over(gtx, e, r, slotsOf(w.page), corner, r.ID == e.Nav.Cursor && !w.pointed)
	return layout.Dimensions{Size: size}
}

// answer is a press on a tile of the wall, which chooses tiles as a row of the
// table is chosen, and a request for its menu.
func (t *tile) answer(gtx layout.Context, e *env.Env, id model.ID) {
	for {
		click, ok := t.Click.Update(gtx)
		if !ok {
			break
		}
		choose(gtx, e, id, click.Modifiers)
	}
	if t.menu(gtx) {
		e.Nav.Cursor = id
		if len(e.Nav.Marked) > 1 && e.Nav.Marked[id] {
			e.Nav.OpenMenu(acts.Bulk(e, e.Nav.Targets()))
			return
		}
		e.Nav.OpenMenu(acts.For(e, id))
	}
}

// over is what a tile shows while the pointer is on it: the acts of its table
// row, and the box that chooses it, which stays while any is chosen. They lie
// over the tile's button and not in it, so a press on one is only that.
func (t *tile) over(gtx layout.Context, e *env.Env, r model.Resource, places [][]string, corner float32, cursor bool) {
	th, size := e.Th, gtx.Constraints.Max
	marked := e.Nav.Marked[r.ID]
	near := t.pointed(e) || cursor
	shown, chosen := t.acts.On(gtx, th, near), t.chosen.On(gtx, th, near || len(e.Nav.Marked) > 0)
	if marked {
		kit.StrokePart(gtx, th, image.Rectangle{Max: size}, corner, th.R.Gold)
	}
	inset, high := gtx.Dp(th.Sp.S2), gtx.Dp(slotWidth)
	// a container's block is too narrow for these beside its name
	low := store.PageContainers.Lists(r.Kind) && size.Y > 2*high
	line := store.PageContainers.Lists(r.Kind) && !low
	off := !low && !line && size.Y <= gtx.Dp(offHeight)
	if line {
		// and one that stops it would lie where a press opens it
		places = [][]string{{"logs"}}
	}
	plane := palette.Mix(appkit.PlateInk(th), th.R.Field, .5)
	lay := func(at image.Point, share float32, w layout.Widget) {
		room := gtx
		room.Constraints = layout.Constraints{Max: image.Pt(size.X, high)}
		record := op.Record(gtx.Ops)
		dims := w(room)
		call := record.Stop()
		if at.X < 0 {
			at.X = size.X - inset - dims.Size.X
		}
		defer op.Offset(at).Push(gtx.Ops).Pop()
		defer paint.PushOpacity(gtx.Ops, share).Pop()
		kit.FillPart(gtx, th, image.Rectangle{Max: dims.Size}, th.Spec().Corner.Nav, plane)
		call.Add(gtx.Ops)
	}
	if shown > 0 {
		list := acts.For(e, r.ID)
		has := slices.DeleteFunc(slices.Clone(places), func(ids []string) bool { act, ok := slot(list, ids); return !ok || act.Off() })
		at, away := inset, -int(float32(gtx.Dp(6))*(1-shown))
		switch {
		case low:
			at, away = size.Y-inset-high, -away
		case line || off:
			at = (size.Y - high) / 2
		}
		lay(image.Pt(-1, at+away), shown, t.slots(e, list, has, true))
	}
	if chosen > 0 && size.Y > 2*high {
		at := image.Pt(inset, inset)
		if off {
			at.Y = (size.Y - high) / 2
		} else if low || r.Kind == model.KindServer || r.Kind == model.KindConsole {
			at.Y = size.Y - inset - high // their name is at the top
		}
		lay(at, chosen, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = high
			return t.checkbox(e, r.ID, marked, th.R.Fg)(gtx)
		})
	}
}

// blockFor is how tall containers stand so that every stack is in sight, when
// that leaves them room to be more than a line.
func blockFor(groups []Group, across int, room unit.Dp) unit.Dp {
	const gap, around = 4, 64 // the stack's title and what is under it
	most, lines := 0, 0
	for line := range slices.Chunk(groups, across) {
		longest := 0
		for _, g := range line {
			longest = max(longest, len(g.Rows))
		}
		most, lines = most+longest, lines+1
	}
	if most == 0 {
		return blockLeast
	}
	high := (room-unit.Dp(lines*around))/unit.Dp(most) - gap
	switch {
	case high < blockTwo:
		return blockLeast
	case high < blockLand:
		return min(high, blockTwo+6)
	}
	return min(high, blockMost)
}

func (w *wall) layoutStack(gtx layout.Context, e *env.Env, g Group, high unit.Dp) layout.Dimensions {
	parts := []layout.Widget{func(gtx layout.Context) layout.Dimensions { return w.stacks.layout(gtx, e, g.Project, g.Host) }}
	for _, r := range g.Rows {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			one := w.tiles.of(r.ID)
			one.drawn(e)
			one.answer(gtx, e, r.ID)
			dims := one.layoutBlock(gtx, e, r, blockName(e, r), high)
			gtx.Constraints = layout.Exact(dims.Size)
			one.over(gtx, e, r, slotsOf(w.page)[:3], min(e.Th.Spec().Corner.Tile, 8), r.ID == e.Nav.Cursor && !w.pointed)
			return dims
		})
	}
	return layout.Inset{Bottom: e.Th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return common.Stack(gtx, 4, parts...)
	})
}

package fleet

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

const (
	// deckWide and deckHigh are the room the deck needs to stand whole. In
	// less, its parts follow each other on one plate.
	deckWide = unit.Dp(980)
	deckHigh = unit.Dp(620)
	// deckSide is a machine beside the one in front.
	deckSide = unit.Dp(248)
	needRow  = unit.Dp(41)
	// moreHigh is the least room for the systems to make another machine of.
	moreHigh = unit.Dp(216)
)

// Home is everything at a glance, each thing drawn as what it is: the machine
// in use by its screen, what needs the reader, how this computer is shared
// out, servers by their load and containers in their stacks.
type Home struct {
	reveals appkit.Reveals
	tiles   tiles
	alerts  common.Alerts
	needs   appkit.List
	page    appkit.List
	bar     acts.Bar
	share   memory
	stacks  stackHeads
	heads   [3]appkit.Press
	near    [3]appkit.Tint
	lights  [8]appkit.Light // each plate's, by its order
	more    [3]appkit.Press

	create kit.Plaque
	start  start
}

func NewHome() *Home {
	return &Home{tiles: make(tiles), alerts: common.Alerts{Plain: true}}
}

// deck is what Home shows, sorted out once a frame.
type deck struct {
	machines, servers []model.Resource
	stacks            []stack
	needs             []model.Alert
}

func deckOf(e *env.Env) deck {
	d := deck{needs: Attention(e), stacks: stacksOf(e.Snap.Resources)}
	for _, r := range e.Snap.Resources {
		switch r.Kind {
		case model.KindMachine, model.KindPassthrough, model.KindHostedMachine:
			d.machines = append(d.machines, r)
		case model.KindServer:
			d.servers = append(d.servers, r)
		}
	}
	// what runs is in front, one an agent drives before all, what is pinned
	// before the rest, and one with a screen to show before one without
	slices.SortStableFunc(d.machines, func(a, b model.Resource) int {
		rank := func(r model.Resource) (n int) {
			if !IsUp(r) {
				n += 4
			}
			if m := e.Snap.Machines[r.ID.Key()]; r.Kind != model.KindMachine || m == nil || m.Control.Holder == control.Nobody {
				n += 8
			}
			if !r.Pinned {
				n += 2
			}
			if e.Snap.Screens[r.ID.Key()] == nil {
				n++
			}
			return n
		}
		return rank(a) - rank(b)
	})
	slices.SortStableFunc(d.servers, func(a, b model.Resource) int {
		rank := func(r model.Resource) int {
			if IsProblem(r) {
				return 0
			}
			if r.Pinned {
				return 1
			}
			return 2
		}
		return rank(a) - rank(b)
	})
	return d
}

func (h *Home) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Th == nil || e.Snap == nil || e.Nav == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	if e.Sheet == nil {
		e.Sheet = new(env.Sheet)
	}
	size := gtx.Constraints.Max
	h.reveals.Begin(gtx, e.Frame)
	h.tiles.prune(e)
	if h.create.Clicked(gtx) {
		e.Nav.OpenMenu(acts.New(e, ""))
	}
	for i, page := range []store.Page{store.PageMachines, store.PageServers, store.PageContainers} {
		if h.heads[i].Clicked(gtx) || h.more[i].Clicked(gtx) {
			e.Nav.Go(page)
		}
	}
	if len(e.Snap.Resources) == 0 {
		return h.layoutBare(gtx, e)
	}
	d := deckOf(e)
	e.Nav.Rows = d.order()
	if size.X >= gtx.Dp(deckWide) && size.Y+e.Under >= gtx.Dp(deckHigh) && len(d.machines)+len(d.servers)+len(d.stacks) > 0 {
		e.Sheet.Own = true
		size.Y += e.Under
		gtx.Constraints = layout.Exact(size)
		h.layoutDeck(gtx, e, d)
		return layout.Dimensions{Size: size}
	}
	return h.layoutPage(gtx, e, d)
}

// order is the way the arrow keys go through the deck.
func (d deck) order() []model.ID {
	var out []model.ID
	for _, list := range [][]model.Resource{d.machines[:min(3, len(d.machines))], d.servers} {
		for _, r := range list {
			out = append(out, r.ID)
		}
	}
	for _, s := range d.stacks {
		for _, r := range s.rows {
			out = append(out, r.ID)
		}
	}
	return out
}

// place is a part of the deck: it comes in as part order, at bounds of the
// page, and is laid out in exactly that room.
func (h *Home) place(gtx layout.Context, e *env.Env, order int, bounds image.Rectangle, w layout.Widget) {
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return
	}
	defer op.Offset(bounds.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(bounds.Size())
	h.reveals.Part(gtx, e.Th, order, func(gtx layout.Context) layout.Dimensions {
		w(gtx)
		return layout.Dimensions{Size: bounds.Size()}
	})
}

// plate is place on a plate of its own, which gives way to the bar.
func (h *Home) plate(gtx layout.Context, e *env.Env, order int, bounds image.Rectangle, bites appkit.Bites, w layout.Widget) {
	bites.Foot = e.Dock.Sub(bounds.Min)
	h.place(gtx, e, order, bounds, func(gtx layout.Context) layout.Dimensions {
		return appkit.Plate{Bites: bites, Light: &h.lights[order%len(h.lights)]}.Layout(gtx, e.Th, w)
	})
}

// layoutDeck sets everything out in one window with nothing to scroll.
func (h *Home) layoutDeck(gtx layout.Context, e *env.Env, d deck) {
	th, size, gap := e.Th, gtx.Constraints.Max, gtx.Dp(10)
	left := size.X * 61 / 100
	low := image.Rect(0, size.Y, size.X, size.Y)
	if len(d.servers)+len(d.stacks) > 0 {
		share := 58
		if len(d.needs) > 6 {
			share = 67
		} else if len(d.needs) > 4 {
			share = 63
		}
		low.Min.Y = size.Y*share/100 + gap
	}
	servers, stacks := low, low
	switch {
	case len(d.servers) > 0 && len(d.stacks) > 0:
		// the wider side is the one with more to show
		cut := size.X * 56 / 100
		if len(d.stacks) > 3 && len(d.servers) < 4 {
			cut = size.X * 44 / 100
		}
		servers.Max.X, stacks.Min.X = cut, cut+gap
	case len(d.servers) > 0:
		stacks = image.Rectangle{}
	default:
		servers = image.Rectangle{}
	}
	// the bar stands under one column, and the others have their whole height
	top, high, room := gtx.Dp(56), low.Min.Y-gap, gtx.Dp(env.BarRoom)
	hero := high
	switch {
	case !servers.Empty():
		e.Sheet.Column = image.Pt(servers.Min.X, servers.Max.X)
		servers.Max.Y -= room
	case !stacks.Empty():
		e.Sheet.Column = image.Pt(stacks.Min.X, stacks.Max.X)
		stacks.Max.Y -= room
	default:
		e.Sheet.Column = image.Pt(0, left)
		high, hero = size.Y, size.Y-room
	}

	h.place(gtx, e, 0, image.Rect(0, 0, size.X-e.Controls, top-gap), func(gtx layout.Context) layout.Dimensions { return h.layoutTitle(gtx, e) })

	// what needs the reader stands first: a line or two over the machine in
	// front, or more of them at the head of a column of their own
	others, pictured := d.machines, len(d.machines) > 0
	if pictured {
		others = d.machines[1:min(3, len(d.machines))]
	}
	picture, needs := image.Rect(0, top, left, hero), image.Rectangle{}
	computer := image.Rect(left+gap, top, size.X, high)
	switch n := len(d.needs); {
	case pictured && n == 0:
	case pictured && (n <= 2 || low.Empty()):
		needs = picture
		needs.Max.Y = min(hero-gtx.Dp(260), top+gtx.Dp(50)+n*gtx.Dp(needRow))
		picture.Min.Y = needs.Max.Y + gap
	default:
		under, beside := &servers, &stacks
		if servers.Empty() {
			under, beside = &stacks, &servers
		}
		foot := size.Y - room
		*under = image.Rect(0, top, left, foot)
		if n > 0 {
			needs = image.Rect(0, top, left, min(foot-gtx.Dp(230), top+gtx.Dp(50)+n*gtx.Dp(needRow)))
			under.Min.Y = needs.Max.Y + gap
		}
		e.Sheet.Column = image.Pt(0, left)
		picture = image.Rect(left+gap, top, size.X, top+(size.X-left-gap)*10/16)
		computer = image.Rect(left+gap, picture.Max.Y+gap, size.X, size.Y)
		if !pictured {
			picture, computer.Min.Y = image.Rectangle{}, top
		}
		if !beside.Empty() {
			computer.Max.Y = computer.Min.Y + gtx.Dp(144)
			*beside = image.Rect(left+gap, computer.Max.Y+gap, size.X, size.Y)
		}
	}
	if !needs.Empty() {
		h.plate(gtx, e, 0, needs, appkit.Bites{}, func(gtx layout.Context) layout.Dimensions { return h.layoutNeeds(gtx, e, d.needs) })
	}
	if room := picture.Dx() - gtx.Dp(400); room < len(others)*gtx.Dp(deckSide) {
		others = others[:max(0, min(len(others), room/gtx.Dp(deckSide)))]
	}
	if picture.Dy() < gtx.Dp(260) {
		others = nil
	}
	if pictured {
		h.place(gtx, e, 1, picture, func(gtx layout.Context) layout.Dimensions {
			return h.layoutFront(gtx, e, d.machines[0], others, picture.Min)
		})
	}
	h.share.brief = computer.Dy() < gtx.Dp(208)
	// with nothing else to show there is room to make another
	if marks := gtx.Dp(moreHigh); (servers.Empty() && stacks.Empty() || !pictured) && computer.Dy() >= gtx.Dp(200)+gap+marks {
		more := computer
		computer.Max.Y = more.Max.Y - min(gtx.Dp(420), more.Dy()-gtx.Dp(200)-gap) - gap
		more.Min.Y = computer.Max.Y + gap
		h.plate(gtx, e, 3, more, appkit.Bites{}, func(gtx layout.Context) layout.Dimensions { return h.layoutMore(gtx, e) })
	}
	h.plate(gtx, e, 2, computer, appkit.Bites{}, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions { return h.share.Layout(gtx, e) })
	})

	h.plate(gtx, e, 3, servers, appkit.Bites{}, func(gtx layout.Context) layout.Dimensions {
		return h.section(gtx, e, store.PageServers, func(gtx layout.Context, at image.Point) layout.Dimensions {
			return h.layoutServers(gtx, e, d.servers, servers.Min.Add(at))
		})
	})
	h.plate(gtx, e, 4, stacks, appkit.Bites{}, func(gtx layout.Context) layout.Dimensions {
		return h.section(gtx, e, store.PageContainers, func(gtx layout.Context, at image.Point) layout.Dimensions {
			return h.layoutStacks(gtx, e, d.stacks, stacks.Min.Add(at))
		})
	})
}

// layoutMore offers the systems for another machine.
func (h *Home) layoutMore(gtx layout.Context, e *env.Env) layout.Dimensions {
	th, size, pad := e.Th, gtx.Constraints.Max, gtx.Dp(e.Th.Sp.S4)
	h.start.ready(gtx, e)
	offset := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	words := gtx
	words.Constraints = layout.Constraints{Max: size}
	what := i18n.T("Make another machine")
	if !slices.ContainsFunc(e.Snap.Resources, func(r model.Resource) bool { return store.PageMachines.Lists(r.Kind) }) {
		what = i18n.T("Make a machine")
	}
	title := kit.Text(th, th.T.Title, th.R.Fg, what)(words).Size.Y
	offset.Pop()
	h.layoutMarks(gtx, e, image.Rect(pad, pad+title+gtx.Dp(th.Sp.S3), size.X-pad, size.Y-pad), gtx.Dp(th.Sp.S2), 28)
	return layout.Dimensions{Size: size}
}

// layoutTitle is the page's name and how all of it is, and what makes more.
func (h *Home) layoutTitle(gtx layout.Context, e *env.Env) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints.Min = size
	return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return layout.Inset{Left: e.Th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return headline(gtx, e, i18n.T("Home"), homeSentence(e.Snap, 0))
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			h.create.Small, h.create.Kind, h.create.Icon, h.create.Label = true, kit.PlaqueGold, icons.Add, i18n.T("New")
			return h.create.Layout(gtx, e.Th)
		}),
	)
}

// layoutFront is the machine in front with its acts beside its name, cut away
// for the machines beside it. at is where it is on the page. Nothing stands
// over its picture but these: what a screen says is no use with its first
// lines gone.
func (h *Home) layoutFront(gtx layout.Context, e *env.Env, front model.Resource, others []model.Resource, at image.Point) layout.Dimensions {
	th, size, gap := e.Th, gtx.Constraints.Max, gtx.Dp(10)
	var bites appkit.Bites
	side := image.Pt(gtx.Dp(deckSide), gtx.Dp(deckSide)*62/100)
	if len(others) > 0 {
		bites.SE = image.Pt(len(others)*(side.X+gap), side.Y+gap)
	}
	pad, room := gtx.Dp(th.Sp.S5), size.X-bites.SE.X
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt((room-3*pad)*55/100, size.Y)}
	record := op.Record(gtx.Ops)
	tools := h.bar.Layout(free, e, acts.For(e, front.ID))
	toolsCall := record.Stop()
	one := h.tiles.of(front.ID)
	one.follow(gtx, e, front.ID, image.Rectangle{Max: size}.Add(at).Add(e.At))
	one.taken = bites.SE.X + tools.Size.X + pad
	appkit.Plate{Bites: bites, Light: &one.light}.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return one.layoutScreen(gtx, e, front, true) })
	offset := op.Offset(image.Pt(room-pad-tools.Size.X, size.Y-pad-tools.Size.Y)).Push(gtx.Ops)
	toolsCall.Add(gtx.Ops)
	offset.Pop()
	for i, r := range others {
		bounds := image.Rectangle{Max: side}.Add(image.Pt(size.X-(len(others)-i)*(side.X+gap)+gap, size.Y-side.Y))
		h.place(gtx, e, 2+i, bounds, func(gtx layout.Context) layout.Dimensions {
			other := h.tiles.of(r.ID)
			other.follow(gtx, e, r.ID, bounds.Add(at).Add(e.At))
			other.taken = 0
			return appkit.Plate{Light: &other.light}.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions { return other.layoutScreen(gtx, e, r, false) })
		})
	}
	return layout.Dimensions{Size: size}
}

func (h *Home) layoutNeeds(gtx layout.Context, e *env.Env, needs []model.Alert) layout.Dimensions {
	th := e.Th
	title := i18n.Tf("%d things need you", len(needs))
	if len(needs) == 1 {
		title = i18n.T("1 thing needs you")
	}
	return layout.Inset{Top: th.Sp.S3, Left: th.Sp.S2, Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: th.Sp.S2, Bottom: th.Sp.S1}.Layout(gtx, kit.Text(th, th.T.Title, th.R.Fg, title))
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Values = nil
				return h.needs.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions { return h.alerts.Layout(gtx, e, needs) })
			}),
		)
	})
}

// section is a plate's title, which leads to its page, over body. body is told
// where on the plate it starts.
func (h *Home) section(gtx layout.Context, e *env.Env, page store.Page, body func(layout.Context, image.Point) layout.Dimensions) layout.Dimensions {
	pad := gtx.Dp(e.Th.Sp.S4)
	title := gtx
	title.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X-pad, gtx.Constraints.Max.Y)}
	offset := op.Offset(image.Pt(pad/2, pad/2)).Push(gtx.Ops)
	head := h.sectionHead(title, e, page)
	offset.Pop()
	at := image.Pt(pad, pad/2+head.Size.Y+pad/2)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X-2*pad, max(0, gtx.Constraints.Max.Y-at.Y-pad)))
	return body(gtx, at)
}

func (h *Home) sectionHead(gtx layout.Context, e *env.Env, page store.Page) layout.Dimensions {
	th, i := e.Th, map[store.Page]int{store.PageServers: 1, store.PageContainers: 2}[page]
	how := sectionSentence(page, e.Snap)
	return h.heads[i].Layout(gtx, th, sectionWords(page, i18n.T("All machines"), i18n.T("All servers"), i18n.T("All containers")), th.Spec().Corner.Nav, false, false, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(th.Sp.S2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
				layout.Rigid(kit.Text(th, th.T.Title, th.R.Fg, sectionTitle(page))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx, layout.Rigid(kit.Text(th, th.T.Body, th.R.Fg2, how.text)), layout.Rigid(kit.Text(th, th.T.Body, th.R.Amber, how.alarm)))
				}),
				layout.Rigid(appkit.Icon(th, icons.ArrowForward, 16, palette.WithAlpha(th.R.Fg2, h.near[i].On(gtx, th, h.heads[i].Hovered())))),
			)
		})
	})
}

// clear is how low a part at x to right of the page may reach before it meets
// the bar.
func (h *Home) clear(gtx layout.Context, e *env.Env, left, right, low int) int {
	if e.Bar.Empty() || right < e.Bar.Min.X-gtx.Dp(8) || left > e.Bar.Max.X+gtx.Dp(8) {
		return low
	}
	return min(low, e.Bar.Min.Y-gtx.Dp(e.Th.Sp.S2))
}

func (h *Home) layoutServers(gtx layout.Context, e *env.Env, servers []model.Resource, at image.Point) layout.Dimensions {
	size, gap := gtx.Constraints.Max, gtx.Dp(e.Th.Sp.S2)
	across := max(1, (size.X+gap)/(gtx.Dp(164)+gap))
	fit := max(1, (size.Y+gap)/(gtx.Dp(140)+gap))
	across = min(across, max((len(servers)+fit-1)/fit, min(across, 3/fit)))
	width := (size.X - (across-1)*gap) / across
	lines := min((len(servers)+across-1)/across, fit)
	high := (size.Y - (lines-1)*gap) / lines
	for i, r := range servers[:min(across*lines, len(servers))] {
		from := image.Pt(i%across*(width+gap), i/across*(high+gap))
		bounds := image.Rectangle{Max: image.Pt(width, high)}.Add(from)
		// those of a line keep clear of the bar together
		if low := h.clear(gtx, e, at.X, at.X+size.X, at.Y+bounds.Max.Y) - at.Y; i/across == lines-1 {
			bounds.Max.Y = low
		}
		if left := len(servers) - i; i == across*lines-1 && left > 1 {
			h.place(gtx, e, 4+i, bounds, func(gtx layout.Context) layout.Dimensions { return h.rest(gtx, e, 1, left) })
			break
		}
		one := h.tiles.of(r.ID)
		one.follow(gtx, e, r.ID, bounds.Add(at).Add(e.At))
		h.place(gtx, e, 4+i, bounds, func(gtx layout.Context) layout.Dimensions { return one.layoutLoad(gtx, e, r) })
	}
	return layout.Dimensions{Size: size}
}

// rest stands for the n that found no room, and leads to all of them.
func (h *Home) rest(gtx layout.Context, e *env.Env, i, n int) layout.Dimensions {
	th, size := e.Th, gtx.Constraints.Max
	corner := th.Spec().Corner.Card
	kit.StrokePart(gtx, th, image.Rectangle{Max: size}, corner, th.R.Vein)
	return h.more[i].Layout(gtx, th, i18n.Tf("Show %s more", strconv.Itoa(n)), corner, false, false, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(size)
		return layout.Center.Layout(gtx, kit.Text(th, th.T.Row, th.R.Fg2, i18n.Tf("%s more", strconv.Itoa(n))))
	})
}

func (h *Home) layoutStacks(gtx layout.Context, e *env.Env, stacks []stack, at image.Point) layout.Dimensions {
	size, gap := gtx.Constraints.Max, gtx.Dp(e.Th.Sp.S3)
	across := max(1, (size.X+gap)/(gtx.Dp(160)+gap))
	across = min(across, max(len(stacks), min(2, across)))
	width := (size.X - (across-1)*gap) / across
	// with room to spare they stand as tall as on their own page
	high, shown := blockHeight, make([]Group, min(across, len(stacks)))
	for i := range shown {
		shown[i].Rows = stacks[i].rows
	}
	if room := h.clear(gtx, e, at.X, at.X+size.X, at.Y+size.Y) - at.Y; blockFor(shown, across, gtx.Metric.PxToDp(room)) >= blockTwo {
		high = blockFor(shown, across, gtx.Metric.PxToDp(room))
	}
	block, between := gtx.Dp(high), gtx.Dp(4)
	for i, s := range stacks[:min(across, len(stacks))] {
		x := i * (width + gap)
		low := h.clear(gtx, e, at.X+x, at.X+x+width, at.Y+size.Y) - at.Y
		if left := len(stacks) - i; i == across-1 && left > 1 {
			h.place(gtx, e, 5+i, image.Rect(x, 0, x+width, min(low, 2*gtx.Dp(blockHeight))), func(gtx layout.Context) layout.Dimensions { return h.rest(gtx, e, 2, left) })
			break
		}
		h.place(gtx, e, 5+i, image.Rect(x, 0, x+width, low), func(gtx layout.Context) layout.Dimensions {
			y := h.stacks.layout(gtx, e, s.project, s.host).Size.Y
			fit := max(1, (low-y+between)/(block+between))
			for j, r := range s.rows {
				bounds := image.Rect(0, y, width, y+block)
				if left := len(s.rows) - j; j == fit-1 && left > 1 {
					h.stackRest(gtx, e, bounds, left)
					break
				}
				one := h.tiles.of(r.ID)
				one.follow(gtx, e, r.ID, bounds.Add(at).Add(image.Pt(x, 0)).Add(e.At))
				h.place(gtx, e, 5+i+j, bounds, func(gtx layout.Context) layout.Dimensions {
					return one.layoutBlock(gtx, e, r, blockName(e, r), high)
				})
				y += block + between
			}
			return layout.Dimensions{}
		})
	}
	return layout.Dimensions{Size: size}
}

func (h *Home) stackRest(gtx layout.Context, e *env.Env, bounds image.Rectangle, n int) {
	defer op.Offset(bounds.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(bounds.Size())
	layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return layout.Inset{Left: e.Th.Sp.S3}.Layout(gtx, kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg2, i18n.Tf("%s more", strconv.Itoa(n))))
	})
}

// layoutPage is Home in less room: the same parts one under the other.
func (h *Home) layoutPage(gtx layout.Context, e *env.Env, d deck) layout.Dimensions {
	th := e.Th
	side := th.Sp.S4
	if gtx.Constraints.Max.X < gtx.Dp(560) {
		side = th.Sp.S3
	}
	head := func(gtx layout.Context) layout.Dimensions { return h.layoutTop(gtx, e, 0) }
	room := func(height unit.Dp, w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(height)))
			w(gtx)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}
	var parts []layout.Widget
	if len(d.needs) > 0 {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return common.OnCard(th, func(gtx layout.Context) layout.Dimensions { return h.alerts.Layout(gtx, e, d.needs) })(gtx)
		})
	}
	if len(d.machines) > 0 {
		front := d.machines[0]
		parts = append(parts, room(232, func(gtx layout.Context) layout.Dimensions {
			one := h.tiles.of(front.ID)
			one.follow(gtx, e, front.ID, image.Rectangle{})
			return appkit.Plate{Light: &one.light}.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
				return one.layoutScreen(gtx, e, front, false)
			})
		}))
	}
	parts = append(parts, common.OnCard(th, func(gtx layout.Context) layout.Dimensions {
		h.share.brief = false
		return h.share.Layout(gtx, e)
	}))
	if n := len(d.servers); n > 0 {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return common.Stack(gtx, th.Sp.S1,
				func(gtx layout.Context) layout.Dimensions { return h.sectionHead(gtx, e, store.PageServers) },
				func(gtx layout.Context) layout.Dimensions {
					return appkit.Columns(gtx, 170, th.Sp.S2, n, func(gtx layout.Context, i int) layout.Dimensions {
						r := d.servers[i]
						return room(168, func(gtx layout.Context) layout.Dimensions {
							one := h.tiles.of(r.ID)
							one.follow(gtx, e, r.ID, image.Rectangle{})
							return one.layoutLoad(gtx, e, r)
						})(gtx)
					})
				})
		})
	}
	if n := len(d.stacks); n > 0 {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return common.Stack(gtx, th.Sp.S1,
				func(gtx layout.Context) layout.Dimensions { return h.sectionHead(gtx, e, store.PageContainers) },
				func(gtx layout.Context) layout.Dimensions {
					return appkit.Columns(gtx, 170, th.Sp.S3, n, func(gtx layout.Context, i int) layout.Dimensions {
						return h.layoutStack(gtx, e, d.stacks[i])
					})
				})
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(head),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			h.page.ScrollPages(gtx, e.Nav.TakeScroll())
			return h.page.Layout(gtx, th, len(parts), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S4, Left: side, Right: side}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return h.reveals.Part(gtx, th, i, parts[i])
				})
			})
		}),
	)
}

// layoutStack is a whole project as a column of blocks.
func (h *Home) layoutStack(gtx layout.Context, e *env.Env, s stack) layout.Dimensions {
	parts := []layout.Widget{func(gtx layout.Context) layout.Dimensions { return h.stacks.layout(gtx, e, s.project, s.host) }}
	for _, r := range s.rows {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			one := h.tiles.of(r.ID)
			one.follow(gtx, e, r.ID, image.Rectangle{})
			return one.layoutBlock(gtx, e, r, blockName(e, r), blockHeight)
		})
	}
	return common.Stack(gtx, 4, parts...)
}

func (h *Home) layoutTop(gtx layout.Context, e *env.Env, needs int) layout.Dimensions {
	th := e.Th
	return common.Top(gtx, e, func(gtx layout.Context) layout.Dimensions {
		return headline(gtx, e, i18n.T("Home"), homeSentence(e.Snap, needs))
	}, nil, func(gtx layout.Context) layout.Dimensions {
		h.create.Small, h.create.Kind, h.create.Icon, h.create.Label = true, kit.PlaqueGold, icons.Add, i18n.T("New")
		return h.create.Layout(gtx, th)
	})
}

// layoutBare is Home before there is anything to show on it.
func (h *Home) layoutBare(gtx layout.Context, e *env.Env) layout.Dimensions {
	e.Nav.Rows = nil
	if e.Snap.Loaded[store.SourceMachines] {
		return h.layoutStart(gtx, e)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return h.layoutTop(gtx, e, 0) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(e.Th.Sp.S5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.Skeleton{Active: true, Rows: 6}.Layout(gtx, e.Th)
			})
		}),
	)
}

// Attention is every alert, and every row counted as a problem that no
// alert names, so the number on Home is the number of lines under it.
func Attention(e *env.Env) []model.Alert {
	out := common.Attention(e.Snap, nil)
	named := make(map[model.ID]bool, len(out))
	for _, alert := range out {
		named[alert.Target] = true
		if host := alert.Target.Host(); host != "" {
			named[model.NewID(model.KindServer, host)] = true
		}
	}
	for _, r := range e.Snap.Resources {
		// what a server runs is that server's problem, which has its own line
		if !IsProblem(r) || named[r.ID] || r.Host != "" {
			continue
		}
		out = append(out, problemAlert(e, r))
	}
	// what broke comes before what waits, so the fold never hides it
	slices.SortStableFunc(out, func(a, b model.Alert) int {
		bad := func(a model.Alert) int {
			if a.Severity == model.SeverityBad {
				return 0
			}
			return 1
		}
		return bad(a) - bad(b)
	})
	return out
}

// problemAlert says what is wrong with a row as an alert would.
func problemAlert(e *env.Env, r model.Resource) model.Alert {
	claim, proof := common.StateWords(e, r)
	alert := model.Alert{ID: "row:" + string(r.ID), Target: r.ID, Severity: model.SeverityWarn, Title: r.Name + ": " + claim, Body: proof}
	if r.State.Tone() == model.ToneBad {
		alert.Severity = model.SeverityBad
	}
	if r.Kind != model.KindServer {
		return alert
	}
	alert.Body = ""
	server := e.Snap.Servers[r.ID.Key()]
	switch {
	case r.State == model.StateOffline:
		alert.Title = i18n.Tf("%s doesn't answer", r.Name)
		if proof != "" {
			alert.Body = i18n.Tf("Silent for %s", proof)
		}
	case server != nil && server.Probe != nil:
		alert.Body = strings.Join(server.Probe.FailedNames, ", ")
	}
	return alert
}

// homeSentence is how everything is in one line.
func homeSentence(s *store.Snapshot, needs int) sentence {
	total, up := 0, 0
	for _, r := range s.Resources {
		if r.Kind == model.KindConsole {
			continue
		}
		total++
		if IsUp(r) {
			up++
		}
	}
	out := sentence{}
	if total > 0 {
		out.text = i18n.Tf("%s of %s up", strconv.Itoa(up), strconv.Itoa(total))
	}
	out.need(needs)
	return out
}

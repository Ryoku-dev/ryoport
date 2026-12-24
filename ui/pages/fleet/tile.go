package fleet

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// tile is one resource drawn as what it is: a machine by its screen, a server
// by its load, a container as a block of its project.
type tile struct {
	// taken is how much of the foot's right end others stand on.
	taken int
	row
	screen common.Screen
	hills  appkit.Landscape
	load   appkit.Count
	fill   appkit.Glide
	lift   appkit.Glide
	light  appkit.Light
	// what stands over the tile while the pointer is on it
	acts, chosen appkit.Tint
}

// tiles keeps the state of each tile drawn.
type tiles map[model.ID]*tile

func (t tiles) of(id model.ID) *tile {
	one := t[id]
	if one == nil {
		one = new(tile)
		t[id] = one
	}
	return one
}

// prune forgets the tiles of what is gone.
func (t tiles) prune(e *env.Env) {
	if len(t) <= len(e.Snap.Resources) {
		return
	}
	for id := range t {
		if _, ok := e.Snap.Resource(id); !ok {
			delete(t, id)
		}
	}
}

// follow answers a press on the tile and a request for its menu. at is where
// the tile is in the window, for a page that grows out of it.
func (t *tile) follow(gtx layout.Context, e *env.Env, id model.ID, at image.Rectangle) {
	if t.Clicked(gtx) {
		e.Nav.SelectFrom(id, at)
	}
	if t.menu(gtx) {
		e.Nav.Cursor = id
		e.Nav.OpenMenu(acts.For(e, id))
	}
}

// button lays body out as the tile's button over what is drawn already.
func (t *tile) button(gtx layout.Context, e *env.Env, r model.Resource, corner float32, body layout.Widget) layout.Dimensions {
	claim, proof := common.StateWords(e, r)
	size := gtx.Constraints.Max
	dims := t.Press.Layout(gtx, e.Th, r.Name+", "+claim, corner, false, r.ID == e.Nav.Cursor, func(gtx layout.Context) layout.Dimensions {
		semantic.DescriptionOp(proof).Add(gtx.Ops)
		gtx.Constraints = layout.Exact(size)
		body(gtx)
		return layout.Dimensions{Size: size}
	})
	t.menuArea(gtx, dims.Size)
	return dims
}

// layoutScreen is a machine by its screen, its name over the foot of it. big
// names it as the page's own subject.
func (t *tile) layoutScreen(gtx layout.Context, e *env.Env, r model.Resource, big bool) layout.Dimensions {
	th, size := e.Th, gtx.Constraints.Max
	near := t.Hovered() || r.ID == e.Nav.Cursor
	up := t.lift.To(gtx, th, map[bool]float32{true: 1}[near])
	t.screen.Layout(gtx, e, r, near, false)
	onPicture := e.Snap.Screens[r.ID.Key()] != nil && r.State.Tone() != model.ToneIdle
	ink, quiet := th.R.Fg, th.R.Fg2
	if onPicture {
		ink, quiet = th.R.White, palette.WithAlpha(th.R.White, .82)
		words := gtx.Dp(72)
		if big {
			words = gtx.Dp(132)
		}
		appkit.Shade(gtx, th, image.Rectangle{Max: size}, words, .99)
	}
	if _, _, _, progress, _, becoming := common.BecomingWords(e, r); becoming {
		// it fills up as it is made
		done := t.fill.To(gtx, th, float32(progress))
		paint.FillShape(gtx.Ops, appkit.WorkInk(th), clip.Rect(image.Rect(0, 0, int(float32(size.X)*done), size.Y)).Op())
	}
	// a plate is cut already, so its wash goes to the edge
	return t.button(gtx, e, r, 0, func(gtx layout.Context) layout.Dimensions {
		style, inset := th.T.Title, th.Sp.S4
		if big {
			style, inset = th.T.Name, th.Sp.S5
		}
		return layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			lift := unit.Dp(4 * up)
			gtx.Constraints.Max.X -= t.taken
			return layout.Inset{Left: inset, Right: inset, Bottom: inset + lift}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				line := func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
						layout.Rigid(common.StateMark(e, r)),
						layout.Rigid(kit.Text(th, th.T.Body, quiet, tileLine(e, r))),
					)
				}
				name := func(gtx layout.Context) layout.Dimensions {
					style := style
					if big {
						style = fitted(gtx, th, style, r.Name)
					}
					return kit.Label{Style: style, Color: ink, MaxLines: 1}.Layout(gtx, th, r.Name)
				}
				if !big && size.Y < gtx.Dp(120) {
					return name(gtx)
				}
				if big {
					return common.Stack(gtx, th.Sp.S1, line, name)
				}
				return common.Stack(gtx, 0, name, line)
			})
		})
	})
}

// layoutOff is a machine that is off: its system, its name and since when, as
// an outline like a container that is off.
func (t *tile) layoutOff(gtx layout.Context, e *env.Env, r model.Resource) layout.Dimensions {
	th, corner := e.Th, e.Th.Spec().Corner.Card
	bounds := image.Rectangle{Max: gtx.Constraints.Max}
	up := t.lift.To(gtx, th, map[bool]float32{true: 1}[t.Hovered() || r.ID == e.Nav.Cursor])
	kit.FillPart(gtx, th, bounds, corner, palette.WithAlpha(appkit.TileInk(th), .35+.45*up))
	kit.StrokePart(gtx, th, bounds, corner, th.R.Vein)
	return t.button(gtx, e, r, corner, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return layout.Inset{Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
					layout.Rigid(common.Mark(e, r, 28, palette.Mix(th.R.Fg3, th.R.Fg, up))),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return common.Stack(gtx, 0,
							kit.Text(th, th.T.Row, th.R.Fg, r.Name),
							kit.Text(th, th.T.Caption, stateInk(e, r.State.Tone(), false, th.R.Fg2), tileLine(e, r)))
					}),
				)
			})
		})
	})
}

// fitted is style small enough for words to stand on one line, down to half.
func fitted(gtx layout.Context, th *theme.Theme, style theme.TextStyle, words string) theme.TextStyle {
	room := gtx.Constraints.Max.X
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	record := op.Record(gtx.Ops)
	wide := kit.Text(th, style, th.R.Fg, words)(gtx).Size.X
	record.Stop()
	if wide > room {
		share := unit.Sp(max(.5, .98*float32(room)/float32(wide)))
		style.Size, style.Line = style.Size*share, style.Line*share
	}
	return style
}

// tileLine is how a machine is, short enough for its tile.
func tileLine(e *env.Env, r model.Resource) string {
	claim, proof := common.StateWords(e, r)
	if proof != "" {
		claim += ", " + proof
	}
	if r.Disposable {
		claim += i18n.T(", keeps nothing")
	}
	return claim
}

// layoutLoad is a server as the land it stands on, which is its processor. The
// words over it say the rest.
func (t *tile) layoutLoad(gtx layout.Context, e *env.Env, r model.Resource) layout.Dimensions {
	th, size := e.Th, gtx.Constraints.Max
	corner := th.Spec().Corner.Card
	bounds := image.Rectangle{Max: size}
	up := t.lift.To(gtx, th, map[bool]float32{true: 1}[t.Hovered() || r.ID == e.Nav.Cursor])
	appkit.FillTile(gtx, th, bounds, corner, palette.Mix(appkit.TileInk(th), th.R.Fg, .08*up))
	tone, problem := r.State.Tone(), IsProblem(r)
	cpu, mem := e.Snap.Series(r.ID, model.MetricCPU), e.Snap.Series(r.ID, model.MetricMem)
	answers := cpu != nil && r.State != model.StateOffline && r.State != model.StateNeedsAuth
	around := cornerPx(gtx, th, corner)
	area := clip.Outline{Path: kit.Shape(gtx, th, bounds, around, around, around, around)}.Op().Push(gtx.Ops)
	if answers {
		ink := common.LandInk(th, appkit.TileInk(th))
		if problem {
			ink = palette.Mix(appkit.TileInk(th), th.R.Amber, .7)
		}
		// it only rises to where the words end, and as high on every tile
		high := max(size.Y/5, min(size.Y/2, size.Y-gtx.Dp(loadWords)))
		high -= int(float32(high) * .12 * (1 - up))
		offset := op.Offset(image.Pt(0, size.Y-high)).Push(gtx.Ops)
		land := gtx
		land.Constraints = layout.Exact(image.Pt(size.X, high))
		t.hills.Whole = true
		t.hills.Layout(land, th, ink, cpu)
		offset.Pop()
	} else {
		common.Backdrop(gtx, e, r, up)
	}
	area.Pop()
	return t.button(gtx, e, r, corner, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(th.Sp.S3).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return common.Stack(gtx, th.Sp.S1,
				func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
						layout.Rigid(common.Mark(e, r, 20, th.R.Fg)),
						layout.Flexed(1, kit.Text(th, th.T.Row, th.R.Fg, r.Name)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !problem {
								return layout.Dimensions{}
							}
							return kit.Flake(gtx, th, appkit.Tone(tone), 1, 9)
						}),
					)
				},
				func(gtx layout.Context) layout.Dimensions {
					if !answers {
						return kit.Label{Style: th.T.Body, Color: stateInk(e, problemTone(r), false, th.R.Fg2), MaxLines: 2}.Layout(gtx, th, tileLine(e, r))
					}
					value, _, _ := cpu.Last()
					return layout.Flex{Alignment: layout.Baseline, Gap: gtx.Dp(6)}.Layout(gtx,
						layout.Rigid(kit.Text(th, th.T.Section, th.R.Fg, percent(t.load.To(gtx, th, value)))),
						layout.Flexed(1, kit.Text(th, th.T.Caption, th.R.Fg2, i18n.T("processor"))))
				},
				func(gtx layout.Context) layout.Dimensions {
					if !answers {
						return layout.Dimensions{}
					}
					if !problem {
						return kit.Label{Style: th.T.Caption, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th, restWords(e, r, mem))
					}
					return common.Stack(gtx, 2,
						kit.Text(th, th.T.Caption, th.R.Fg2, restWords(e, r, mem)),
						kit.Text(th, th.T.Caption, th.R.Amber, problemWords(e, r)))
				},
			)
		})
	})
}

func cornerPx(gtx layout.Context, th *theme.Theme, corner float32) int {
	return gtx.Dp(unit.Dp(corner))
}

// problemTone keeps a silent server's words in the ink of a problem.
func problemTone(r model.Resource) model.Tone {
	if r.Kind == model.KindServer && r.State == model.StateOffline {
		return model.ToneBad
	}
	return r.State.Tone()
}

func problemWords(e *env.Env, r model.Resource) string {
	claim, _ := common.StateWords(e, r)
	return claim
}

// restWords is what else of a server is taken.
func restWords(e *env.Env, r model.Resource, mem *model.Series) string {
	var parts []string
	if mem != nil {
		if share, _, ok := mem.Last(); ok {
			parts = append(parts, i18n.Tf("%s memory", percent(share)))
		}
	}
	if disk := serverDisk(e, r); disk.known {
		parts = append(parts, i18n.Tf("%s disk", disk.text))
	}
	return strings.Join(parts, ", ")
}

func percent(share float64) string { return strconv.Itoa(int(share*100+.5)) + "%" }

// blockHeight is one container in its project's stack.
const blockHeight = unit.Dp(36)

// loadWords is how far down the words of a server's tile reach.
const loadWords = unit.Dp(106)

// layoutBlock is a container as a block, filled as far as it is busy. One that
// is off is only an outline, and one that broke is in the colour of that.
func (t *tile) layoutBlock(gtx layout.Context, e *env.Env, r model.Resource, name string, high unit.Dp) layout.Dimensions {
	th := e.Th
	gtx = full(gtx, high)
	size, corner := gtx.Constraints.Max, th.Spec().Corner.Tile
	bounds := image.Rectangle{Max: size}
	corner = min(corner, 8)
	ink, quiet, reading := th.R.Fg, th.R.Fg2, ""
	tone := r.State.Tone()
	busy, land := float32(0), high >= blockLand
	if value, _, ok := lastReading(e, r); ok && IsUp(r) {
		busy = float32(value)
		reading = percent(t.load.To(gtx, th, value))
		if held := containerMemory(e, r).text; held != "" && high > blockHeight && size.X >= gtx.Dp(200) {
			reading = held + ", " + reading
		}
	}
	switch {
	case IsProblem(r):
		kit.FillPart(gtx, th, bounds, corner, th.R.MineralField(appkit.Tone(tone)))
		quiet = th.R.Stone(appkit.Tone(tone))
		reading, _ = common.StateWords(e, r)
	case !IsUp(r):
		kit.StrokePart(gtx, th, bounds, corner, th.R.Vein)
		ink, reading = th.R.Fg2, i18n.T("Off")
	default:
		appkit.FillTile(gtx, th, bounds, corner, appkit.TileInk(th))
		if r.State != model.StateRunning {
			reading, _ = common.StateWords(e, r) // paused, or on its way
		}
		if land {
			break
		}
		done := clip.Rect(image.Rect(0, 0, int(float32(size.X)*t.fill.To(gtx, th, busy)), size.Y)).Push(gtx.Ops)
		kit.FillPart(gtx, th, bounds, corner, palette.Mix(appkit.TileInk(th), common.LandInk(th, appkit.TileInk(th)), .5))
		done.Pop()
	}
	if r.Host != "" && r.State == model.StateRunning && reading == "" {
		_, reading = common.StateWords(e, r) // since when, until its load is read
	}
	two := high >= blockTwo
	if land {
		return t.layoutTall(gtx, e, r, corner, ink, quiet, name, reading)
	}
	return t.button(gtx, e, r, corner, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return layout.Inset{Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if two || high <= blockHeight {
							return layout.Dimensions{}
						}
						return kit.Text(th, th.T.Row, ink, name)(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						if high <= blockHeight {
							return kit.Text(th, th.T.Row, ink, name)(gtx)
						}
						picture, _, _ := strings.Cut(r.Detail, ",")
						image := func(gtx layout.Context) layout.Dimensions {
							return kit.Label{Style: th.T.Caption, Color: quiet, MaxLines: 1}.Layout(gtx, th, shortImage(picture))
						}
						if two {
							return common.Stack(gtx, 0, kit.Text(th, th.T.Row, ink, name), image)
						}
						return image(gtx)
					}),
					layout.Rigid(kit.Text(th, th.T.Caption, quiet, reading)),
				)
			})
		})
	})
}

// layoutTall is what a block with room for it says: its load as land, or why
// and when it stopped.
func (t *tile) layoutTall(gtx layout.Context, e *env.Env, r model.Resource, corner float32, ink, quiet color.NRGBA, name, reading string) layout.Dimensions {
	th, size := e.Th, gtx.Constraints.Max
	bounds := image.Rectangle{Max: size}
	picture, _, _ := strings.Cut(r.Detail, ",")
	field := appkit.TileInk(th)
	if IsProblem(r) {
		field = th.R.MineralField(appkit.Tone(r.State.Tone()))
	}
	c := e.Snap.Containers[r.ID.Key()]
	h, hosted := e.Snap.Hosted(r.ID)
	running := c != nil && c.State == "running" || hosted && IsUp(r)
	if cpu := e.Snap.Series(r.ID, model.MetricCPU); running && cpu != nil {
		land := common.LandInk(th, field)
		if IsProblem(r) {
			land = palette.Mix(field, quiet, .7)
		}
		around := cornerPx(gtx, th, corner)
		area := clip.Outline{Path: kit.Shape(gtx, th, bounds, around, around, around, around)}.Op().Push(gtx.Ops)
		tall := int(float32(size.Y) * (.5 + .08*t.lift.To(gtx, th, map[bool]float32{true: 1}[t.Hovered()])))
		offset := op.Offset(image.Pt(0, size.Y-tall)).Push(gtx.Ops)
		hills := gtx
		hills.Constraints = layout.Exact(image.Pt(size.X, tall))
		t.hills.Whole = true
		t.hills.Layout(hills, th, land, cpu)
		offset.Pop()
		area.Pop()
	}
	// one that has no land to show has the room to say why
	var why layout.Widget
	if c != nil && !running {
		proof := store.ContainerProof(c)
		if !c.FinishedAt.IsZero() {
			if proof != "" {
				proof += ","
			}
			proof = cmp.Or(proof, i18n.T("Stopped")) + " " + format.Ago(c.FinishedAt, e.Now)
		}
		why = func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Caption, Color: ink, MaxLines: 2}.Layout(gtx, th, proof)
		}
	}
	if hosted && !running {
		why = kit.Text(th, th.T.Caption, ink, h.Since())
	}
	return t.button(gtx, e, r, corner, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(th.Sp.S3).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return common.Stack(gtx, 2,
				func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Baseline, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
						layout.Flexed(1, kit.Text(th, th.T.Row, ink, name)),
						layout.Rigid(kit.Text(th, th.T.Caption, quiet, reading)))
				},
				kit.Text(th, th.T.Caption, quiet, shortImage(picture)),
				why,
			)
		})
	})
}

func lastReading(e *env.Env, r model.Resource) (value float64, series *model.Series, ok bool) {
	series = e.Snap.Series(r.ID, model.MetricCPU)
	if series == nil {
		return 0, nil, false
	}
	value, _, ok = series.Last()
	return value, series, ok
}

// stack is a compose project, or what belongs to none.
type stack struct {
	project string
	// host is the server they run on, where that is not this computer
	host string
	rows []model.Resource
}

// stacksOf groups containers by project, those with a problem first, and what
// belongs to no project after them. What servers run is a stack for each, last.
func stacksOf(rows []model.Resource) []stack {
	var out []stack
	at := make(map[string]int)
	for _, r := range rows {
		if !store.PageContainers.Lists(r.Kind) {
			continue
		}
		key := r.Host + "/" + r.Group
		i, ok := at[key]
		if !ok {
			i = len(out)
			at[key] = i
			out = append(out, stack{project: r.Group, host: r.Host})
		}
		out[i].rows = append(out[i].rows, r)
	}
	for i := range out {
		slices.SortStableFunc(out[i].rows, byNeed)
	}
	slices.SortStableFunc(out, func(a, b stack) int {
		if a.host != b.host {
			return strings.Compare(a.host, b.host)
		}
		if (a.project == "") != (b.project == "") {
			if a.project == "" {
				return 1
			}
			return -1
		}
		return byNeed(a.rows[0], b.rows[0])
	})
	return out
}

// byNeed puts what broke first, then what runs, then what is off.
func byNeed(a, b model.Resource) int { return byNeedRank(a) - byNeedRank(b) }

func byNeedRank(r model.Resource) int {
	switch {
	case IsProblem(r):
		return 0
	case IsUp(r):
		return 1
	}
	return 2
}

// blockName is a container's name inside its project's stack, which says the
// project already.
func blockName(e *env.Env, r model.Resource) string {
	if c := e.Snap.Containers[r.ID.Key()]; c != nil && r.Group != "" && c.Compose.Service != "" {
		return c.Compose.Service
	}
	return r.Name
}

// stackHeads name the projects over their blocks, and open them.
type stackHeads map[string]*row

func (s *stackHeads) layout(gtx layout.Context, e *env.Env, project, host string) layout.Dimensions {
	th, name, says := e.Th, cmp.Or(project, i18n.T("On their own")), i18n.Tf("Project %s", project)
	where := ""
	if host == "" && Apart(e.Snap, store.PageContainers) {
		where = strings.ToLower(here)
		if project == "" {
			name, where = i18n.T("On this computer"), ""
		}
	}
	id := model.NewID(model.KindProject, project)
	if host != "" {
		name, says, id = i18n.Tf("On %s", host), i18n.Tf("Server %s", host), model.NewID(model.KindServer, host)
	}
	gtx.Constraints.Min = image.Point{}
	words := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: th.Sp.S1, Right: th.Sp.S1, Top: 2, Bottom: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Baseline, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
				layout.Rigid(kit.Text(th, th.T.Body, th.R.Fg2, name)),
				layout.Rigid(kit.Text(th, th.T.Caption, th.R.Fg3, where)))
		})
	}
	if project == "" && host == "" {
		return words(gtx)
	}
	if *s == nil {
		*s = make(stackHeads)
	}
	head := (*s)[string(id)]
	if head == nil {
		head = new(row)
		(*s)[string(id)] = head
	}
	if head.Clicked(gtx) {
		e.Nav.Select(id)
	}
	if head.menu(gtx) {
		e.Nav.OpenMenu(acts.For(e, id))
	}
	gtx.Constraints.Min.X = min(gtx.Constraints.Max.X, gtx.Dp(48))
	dims := head.Press.Layout(gtx, th, says, th.Spec().Corner.Nav, false, false, words)
	head.menuArea(gtx, dims.Size)
	return dims
}

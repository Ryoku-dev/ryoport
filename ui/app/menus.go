package app

import (
	"image"
	"math"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// pointerTrack remembers where the pointer was last pressed, which is where a
// menu opens. It lets every event through to what lies under it.
type pointerTrack struct {
	at      f32.Point
	pressed time.Time
}

// Update runs before anything is laid out. A press takes the keyboard from a
// field, and one in a field gives it back when that field is laid out: so what
// was typed is kept when the reader clicks anywhere else.
func (p *pointerTrack) Update(gtx layout.Context, e *env.Env) {
	for {
		got, ok := gtx.Event(pointer.Filter{Target: p, Kinds: pointer.Press})
		if !ok {
			break
		}
		if press, ok := got.(pointer.Event); ok {
			// the back button of a mouse
			if press.Buttons == pointer.ButtonQuaternary && !modal(e.Nav) && e.Nav.Return() {
				gtx.Execute(op.InvalidateCmd{})
			}
			p.at, p.pressed = press.Position, gtx.Now
			if !modal(e.Nav) && !e.Nav.Palette {
				gtx.Execute(key.FocusCmd{})
			}
		}
	}
}

func (p *pointerTrack) Layout(gtx layout.Context) {
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, p)
	area.Pop()
	pass.Pop()
}

const (
	doubleClick   = 350 * time.Millisecond
	doubleClickPx = 12
)

// lateClick catches the second half of a double click on a table's row. The
// first half opens the row, which moves everything, so without this the second
// would land on whatever took its place.
type lateClick struct {
	id    model.ID
	at    f32.Point
	until time.Time
}

func (l *lateClick) Layout(gtx layout.Context, e *env.Env, track pointerTrack) {
	if id, ok := e.Nav.TakeOpened(); ok {
		*l = lateClick{id: id, at: track.at, until: gtx.Now.Add(doubleClick)}
	}
	if l.id == "" {
		return
	}
	for {
		got, ok := gtx.Event(pointer.Filter{Target: l, Kinds: pointer.Press})
		if !ok {
			break
		}
		press, ok := got.(pointer.Event)
		if ok && math.Hypot(float64(press.Position.X-l.at.X), float64(press.Position.Y-l.at.Y)) < float64(gtx.Dp(doubleClickPx)) {
			acts.Main(e, l.id)
		}
		l.id = ""
		return
	}
	if gtx.Now.After(l.until) {
		l.id = ""
		return
	}
	gtx.Execute(op.InvalidateCmd{At: l.until.Add(time.Millisecond)})
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, l)
	area.Pop()
}

// menuOverlay is the menu of acts at the pointer.
type menuOverlay struct {
	popover kit.Popover
	menu    kit.Menu
	open    *env.Menu
	at      image.Point
	items   []kit.MenuItem
	index   []int
	fresh   bool
	// left is a menu that stands to the left of the pointer.
	left bool
}

// menuAt is where a menu tall and at most wide opens for a pointer at p. One
// too tall to hang under the pointer stands beside it: with an item under the
// pointer a second click would run that.
func menuAt(p, room image.Point, wide, tall, clear int) (at image.Point, left bool) {
	if p.Y <= room.Y-tall {
		return p, false
	}
	p.Y = max(0, room.Y-tall)
	if p.X+clear+wide <= room.X {
		p.X += clear
		return p, false
	}
	p.X -= clear
	return p, true
}

func (m *menuOverlay) Layout(gtx layout.Context, e *env.Env, at f32.Point) {
	if asked := e.Nav.Menu; asked != nil && asked != m.open {
		m.open, m.at = asked, at.Round()
		m.fresh = asked.FromKey
		switch {
		case asked.Top:
			m.at = image.Pt(gtx.Constraints.Max.X, gtx.Dp(56))
		case asked.FromKey:
			m.at = image.Pt(gtx.Constraints.Max.X*2/5, gtx.Constraints.Max.Y/4)
		}
		m.items, m.index = acts.Items(asked.Acts)
		if asked.Title != "" {
			m.items = append([]kit.MenuItem{{Label: asked.Title, Disabled: true}, {Divider: true}}, m.items...)
			m.index = append([]int{-1, -1}, m.index...)
		}
		// a menu that would run out at the foot stands higher, so its end is
		// in sight without scrolling
		size, tall := &e.Th.Spec().Size, 0
		for _, item := range m.items {
			if item.Divider {
				tall += 2*gtx.Dp(e.Th.Sp.S2) + gtx.Dp(1)
			} else {
				tall += gtx.Dp(unit.Dp(size.MenuItem + size.MenuItemGap))
			}
		}
		tall += gtx.Dp(unit.Dp(2*size.MenuPaddingVertical+size.PopoverAnchorGap)) + 2*gtx.Dp(e.Th.Sp.S3)
		m.at, m.left = menuAt(m.at, gtx.Constraints.Max, gtx.Dp(unit.Dp(size.MenuWidthMax)), tall, gtx.Dp(e.Th.Sp.S2))
		m.popover.Open = true
	} else if asked == nil {
		m.popover.Open = false
	}
	if m.open == nil {
		return
	}
	if m.popover.Open {
		m.keys(gtx, e)
	}
	offset := op.Offset(m.at).Push(gtx.Ops)
	child := gtx
	child.Constraints.Min = image.Point{}
	m.popover.Viewport = image.Rectangle{Min: m.at.Mul(-1), Max: gtx.Constraints.Max.Sub(m.at)}
	if m.left {
		m.popover.Viewport.Max.X = 0
	}
	m.popover.LayoutIn(child, e.Th,
		func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(1, 1)} },
		func(gtx layout.Context) layout.Dimensions {
			dims := m.menu.Layout(gtx, e.Th, m.items)
			if m.fresh {
				m.menu.FocusItem(gtx, 0) // shows which one Enter takes
				m.fresh = false
			}
			if i, ok := m.menu.Clicked(gtx); ok && i < len(m.index) && m.index[i] >= 0 {
				m.run(e, m.open.Acts[m.index[i]])
			}
			return dims
		},
	)
	offset.Pop()
	if !m.popover.Open && e.Nav.Menu == m.open {
		e.Nav.Menu = nil
	}
}

func (m *menuOverlay) run(e *env.Env, act env.Act) {
	m.popover.Open = false
	e.Nav.Menu = nil
	if !act.Off() {
		act.Run()
	}
}

// keys lets the letter beside an item choose it.
func (m *menuOverlay) keys(gtx layout.Context, e *env.Env) {
	for _, act := range m.open.Acts {
		if act.Key == "" || act.Off() {
			continue
		}
		for {
			got, ok := gtx.Event(key.Filter{Name: actKey(act.Key)})
			if !ok {
				break
			}
			if press, ok := got.(key.Event); ok && press.State == key.Press {
				m.run(e, act)
				return
			}
		}
	}
}

// actKey is the key an act's letter stands for.
func actKey(letter string) key.Name {
	if letter == "Del" {
		return key.NameDeleteForward
	}
	return key.Name(letter)
}

// promptOverlay asks for one line of text.
type promptOverlay struct {
	dialog         kit.Dialog
	field          kit.TextField
	accept, cancel kit.Plaque
	open           *env.Prompt
	problem        string
	focus          bool
}

func (p *promptOverlay) Layout(gtx layout.Context, e *env.Env) {
	if asked := e.Nav.Prompt; asked != nil && asked != p.open {
		p.open, p.problem, p.focus = asked, "", true
		p.field.SetText(asked.Value)
		p.field.SetCaret(len([]rune(asked.Value)), 0)
		p.dialog.Open = true
	} else if asked == nil {
		p.dialog.Open = false
	}
	asked := p.open
	if asked == nil {
		return
	}
	p.field.Submit, p.field.SingleLine = true, true
	submit := false
	for {
		got, ok := p.field.Update(gtx)
		if !ok {
			break
		}
		switch got.(type) {
		case widget.SubmitEvent:
			submit = true
		case widget.ChangeEvent:
			p.problem = ""
		}
	}
	if p.dialog.Open && (p.accept.Clicked(gtx) || submit) {
		text := strings.TrimSpace(p.field.Text())
		if asked.Check != nil {
			p.problem = asked.Check(text)
		}
		if p.problem == "" {
			p.dialog.Dismiss(gtx)
			e.Nav.Prompt = nil
			asked.Run(text)
		}
	}
	if p.cancel.Clicked(gtx) {
		p.dialog.Dismiss(gtx)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if asked.Body == "" {
					return layout.Dimensions{}
				}
				return kit.Label{Style: e.Th.T.Body, Color: e.Th.R.Paint(e.Th.Spec().Paint.DialogText)}.Layout(gtx, e.Th, asked.Body)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				p.field.Label, p.field.Placeholder, p.field.Error = asked.Label, asked.Placeholder, p.problem
				// its text comes selected, in light ink: the plane under it is dimmed
				th := *e.Th
				th.R.Sel = palette.Mix(th.R.Field, th.R.Sel, .3)
				dims := p.field.Layout(gtx, &th)
				if p.focus {
					p.focus = false
					p.field.Focus(gtx)
				}
				return dims
			}),
		)
	}
	p.dialog.Layout(gtx, e.Th, asked.Title, body,
		func(gtx layout.Context) layout.Dimensions {
			p.cancel.Kind, p.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
			return p.cancel.Layout(gtx, e.Th)
		},
		func(gtx layout.Context) layout.Dimensions {
			p.accept.Kind, p.accept.Label = kit.PlaqueGold, asked.Action
			return p.accept.Layout(gtx, e.Th)
		},
	)
	if !p.dialog.Open && e.Nav.Prompt == asked {
		e.Nav.Prompt = nil
	}
	if p.dialog.Closed() && e.Nav.Prompt == nil {
		p.open = nil
	}
}

const helpWide = unit.Dp(760)

// helpOverlay lists the keys.
type helpOverlay struct {
	dialog kit.Dialog
	close  kit.Plaque
	list   layout.List
}

var helpKeys = [...]struct {
	title string
	keys  [][2]string
}{
	{i18n.T("Anywhere"), [][2]string{
		{i18n.T("/ or Ctrl K"), i18n.T("Find or do anything")},
		{"Tab", i18n.T("Keep the list to what was typed")},
		{i18n.T("Ctrl 1 to 6"), i18n.T("Go to a section")},
		{"Ctrl N", i18n.T("Make or add something")},
		{"Ctrl S", i18n.T("Save the open form")},
		{"Ctrl R", i18n.T("Check everything again")},
		{"Esc", i18n.T("Go back one step")},
		{"Alt ←", i18n.T("Go to where you were before")},
		{"?", i18n.T("This list")},
	}},
	{i18n.T("In a list"), [][2]string{
		{i18n.T("↑ ↓ or J K"), i18n.T("Move")},
		{"Enter", i18n.T("Show the details")},
		{"Ctrl Enter", i18n.T("Start, open or connect")},
		{"X", i18n.T("Choose several rows")},
		{"Ctrl A", i18n.T("Choose every row")},
		{"M", i18n.T("Show everything it can do")},
	}},
	{i18n.T("On the current row"), [][2]string{
		{"S", i18n.T("Start or stop")},
		{"R", i18n.T("Restart; on a server, run a command")},
		{"P", i18n.T("Pause or resume")},
		{"T", i18n.T("Terminal")},
		{"O", i18n.T("Open its window or web page")},
		{"G", i18n.T("Give control back to an agent")},
		{"L", i18n.T("Logs")},
		{"F", i18n.T("Files or folder")},
		{"E", i18n.T("Change its settings")},
		{"B", i18n.T("Take a snapshot")},
		{"C", i18n.T("Clone a machine")},
		{"Del", i18n.T("Delete or remove")},
	}},
}

func (h *helpOverlay) Layout(gtx layout.Context, e *env.Env) {
	h.dialog.Open = e.Nav.Help
	if h.close.Clicked(gtx) {
		h.dialog.Dismiss(gtx)
		e.Nav.Help = false
	}
	// side by side the groups need no scrolling
	wide := gtx.Constraints.Max.X >= gtx.Dp(helpWide+80)
	h.dialog.Width = 0
	if wide {
		h.dialog.Width = helpWide
	}
	for h.dialog.Open {
		got, ok := gtx.Event(key.Filter{Name: key.NameDownArrow}, key.Filter{Name: key.NameUpArrow}, key.Filter{Name: key.NamePageDown}, key.Filter{Name: key.NamePageUp})
		if !ok {
			break
		}
		if press, ok := got.(key.Event); ok && press.State == key.Press {
			h.list.ScrollBy(map[key.Name]float32{key.NameDownArrow: .2, key.NameUpArrow: -.2, key.NamePageDown: 1, key.NamePageUp: -1}[press.Name])
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	body := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(460))
		h.list.Axis = layout.Vertical
		group := func(gtx layout.Context, i int) layout.Dimensions {
			rows := []layout.FlexChild{layout.Rigid(common.SectionTitle(e.Th, helpKeys[i].title, nil))}
			for _, line := range helpKeys[i].keys {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: e.Th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Dp(unit.Dp(116))
								gtx.Constraints.Max.X = gtx.Constraints.Min.X
								return kit.Text(e.Th, e.Th.T.Mono, e.Th.R.Fg, line[0])(gtx)
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return kit.Label{Style: e.Th.T.Body, Color: e.Th.R.Fg2}.Layout(gtx, e.Th, line[1])
							}),
						)
					})
				}))
			}
			return layout.Inset{Bottom: e.Th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		}
		if wide {
			// longer words wrap to more lines than fit, so it scrolls then
			columns := layout.Flex{Gap: gtx.Dp(e.Th.Sp.S6)}
			return h.list.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return columns.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return common.Stack(gtx, 0, func(gtx layout.Context) layout.Dimensions { return group(gtx, 0) }, func(gtx layout.Context) layout.Dimensions { return group(gtx, 1) })
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return group(gtx, 2) }),
				)
			})
		}
		return h.list.Layout(gtx, len(helpKeys), group)
	}
	h.dialog.Layout(gtx, e.Th, i18n.T("Keys"), body, func(gtx layout.Context) layout.Dimensions {
		h.close.Kind, h.close.Label = kit.PlaqueGold, i18n.T("Close")
		return h.close.Layout(gtx, e.Th)
	})
	if !h.dialog.Open {
		e.Nav.Help = false
	}
}

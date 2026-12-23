package acts

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
)

// Bar is a row of acts as buttons, with the menu that holds them all.
type Bar struct {
	buttons map[string]*barButton
	more    kit.IconPlaque
}

type barButton struct {
	kit.Plaque
	tip kit.Tooltip
}

// Layout draws the acts that have a place on the page, as many as fit in one
// row, and a button for the rest. A greyed one says why under the pointer.
func (b *Bar) Layout(gtx layout.Context, e *env.Env, acts []env.Act) layout.Dimensions {
	gap := gtx.Dp(e.Th.Sp.S2)
	gtx.Constraints.Min = image.Point{}
	measure := func(w layout.Widget) (layout.Dimensions, op.CallOp) {
		macro := op.Record(gtx.Ops)
		dims := w(gtx)
		return dims, macro.Stop()
	}
	var menu []env.Act
	clicked := b.more.Clicked(gtx)
	moreDims, more := measure(func(gtx layout.Context) layout.Dimensions {
		b.more.Small, b.more.Kind, b.more.Icon, b.more.Description = true, kit.PlaqueTonal, icons.MoreHoriz, "More actions"
		return b.more.Layout(gtx, e.Th)
	})
	x, full := 0, false
	for _, act := range acts {
		if act.Place == env.InMenu || full {
			menu = append(menu, act)
			continue
		}
		dims, call := measure(b.button(e, act))
		if x > 0 && x+dims.Size.X+gap+moreDims.Size.X > gtx.Constraints.Max.X {
			full, menu = true, append(menu, act)
			continue
		}
		offset := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
		x += dims.Size.X + gap
	}
	if len(menu) == 0 {
		return layout.Dimensions{Size: image.Pt(max(0, x-gap), moreDims.Size.Y)}
	}
	if clicked {
		e.Nav.OpenMenu(menu)
	}
	defer op.Offset(image.Pt(x, 0)).Push(gtx.Ops).Pop()
	more.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(x+moreDims.Size.X, moreDims.Size.Y)}
}

// All draws every act as a button, for the bar over several chosen rows.
func (b *Bar) All(e *env.Env, acts []env.Act) []layout.Widget {
	widgets := make([]layout.Widget, len(acts))
	for i, act := range acts {
		act.Place = env.AsButton
		widgets[i] = b.button(e, act)
	}
	return widgets
}

func (b *Bar) button(e *env.Env, act env.Act) layout.Widget {
	if b.buttons == nil {
		b.buttons = make(map[string]*barButton)
	}
	plaque := b.buttons[act.ID]
	if plaque == nil {
		plaque = new(barButton)
		b.buttons[act.ID] = plaque
	}
	return func(gtx layout.Context) layout.Dimensions {
		if plaque.Clicked(gtx) && !act.Off() {
			act.Run()
		}
		plaque.Small, plaque.Icon, plaque.Label = true, act.Icon, act.Label
		switch {
		case act.Place == env.AsMain:
			plaque.Kind = kit.PlaqueGold
		case act.Danger:
			plaque.Kind = kit.PlaqueDangerLine
		default:
			plaque.Kind = kit.PlaqueTonal
		}
		if act.Off() {
			return plaque.tip.Layout(gtx, e.Th, act.Label+": "+act.Why, func(gtx layout.Context) layout.Dimensions {
				return plaque.Layout(gtx.Disabled(), e.Th)
			})
		}
		return plaque.Layout(gtx, e.Th)
	}
}

// Items are the acts as a menu's items, parted where their group changes.
// index maps an item back to its act.
func Items(acts []env.Act) (items []kit.MenuItem, index []int) {
	last := -1
	for group := groupUse; group <= groupRemove; group++ {
		for i, act := range acts {
			if act.Group != group {
				continue
			}
			if last >= 0 && last != group {
				items, index = append(items, kit.MenuItem{Divider: true}), append(index, -1)
			}
			last = group
			label := act.Label
			if act.Off() {
				label += ": " + act.Why
			}
			items = append(items, kit.MenuItem{Icon: act.Icon, Label: label, Shortcut: act.Key, Danger: act.Danger, Disabled: act.Off()})
			index = append(index, i)
		}
	}
	return items, index
}

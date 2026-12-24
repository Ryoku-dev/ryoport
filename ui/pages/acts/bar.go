package acts

import (
	"image"
	"slices"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

// Bar is a row of acts as buttons, with the menu that holds them all.
type Bar struct {
	buttons map[string]*barButton
	more    kit.IconPlaque
	// pressed is the frame the menu was asked for in. A header is measured
	// again when its tabs need the room, and the last pass knows what is left.
	pressed uint64
}

type barButton struct {
	kit.Plaque
	small kit.IconPlaque
	tip   appkit.Tip
}

// Layout draws the acts that have a place on the page in one row, and a button
// for the rest. Where their words don't fit, the later ones are icons that say
// their name under the pointer; a greyed one says why.
func (b *Bar) Layout(gtx layout.Context, e *env.Env, acts []env.Act) layout.Dimensions {
	gap := gtx.Dp(e.Th.Sp.S2)
	gtx.Constraints.Min = image.Point{}
	measure := func(w layout.Widget) (layout.Dimensions, op.CallOp) {
		macro := op.Record(gtx.Ops)
		dims := w(gtx)
		return dims, macro.Stop()
	}
	var menu []env.Act
	if b.more.Clicked(gtx) {
		b.pressed = e.Frame + 1
	}
	moreDims, more := measure(func(gtx layout.Context) layout.Dimensions {
		b.more.Small, b.more.Kind, b.more.Icon, b.more.Description = true, kit.PlaqueTonal, icons.MoreHoriz, i18n.T("More actions")
		return b.more.Layout(gtx, e.Th)
	})
	left := 0
	for _, act := range acts {
		if act.Place != env.InMenu {
			left++
		}
	}
	x, full := 0, false
	for _, act := range acts {
		if act.Place == env.InMenu || full {
			menu = append(menu, act)
			continue
		}
		left--
		icon := moreDims.Size.X + gap
		dims, call := measure(b.button(e, act))
		if x > 0 && x+dims.Size.X+gap+left*icon+moreDims.Size.X > gtx.Constraints.Max.X {
			dims, call = measure(b.icon(e, act))
		}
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
	if b.pressed == e.Frame+1 {
		e.Nav.OpenMenu(menu)
	}
	defer op.Offset(image.Pt(x, 0)).Push(gtx.Ops).Pop()
	more.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(x+moreDims.Size.X, moreDims.Size.Y)}
}

// Late puts the first act whose ID starts with id last, so in a narrow header
// it gives up its place before Stop does.
func Late(list []env.Act, id string) []env.Act {
	at := slices.IndexFunc(list, func(act env.Act) bool { return strings.HasPrefix(act.ID, id) })
	if at < 0 {
		return list
	}
	late := list[at]
	return append(slices.Delete(slices.Clone(list), at, at+1), late)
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

func (b *Bar) of(act env.Act) *barButton {
	if b.buttons == nil {
		b.buttons = make(map[string]*barButton)
	}
	plaque := b.buttons[act.ID]
	if plaque == nil {
		plaque = new(barButton)
		b.buttons[act.ID] = plaque
	}
	return plaque
}

// icon is act as a button without its words, which it says under the pointer.
func (b *Bar) icon(e *env.Env, act env.Act) layout.Widget {
	plaque, says := b.of(act), act.Label
	if act.Off() {
		says += ": " + act.Why
	}
	return func(gtx layout.Context) layout.Dimensions {
		if plaque.small.Clicked(gtx) && !act.Off() {
			act.Run()
		}
		plaque.small.Small, plaque.small.Kind, plaque.small.Icon, plaque.small.Description = true, kit.PlaqueTonal, act.Icon, act.Label
		return plaque.tip.Layout(gtx, e.Th, e.Frame, e.Nav.Tip(says), func(gtx layout.Context) layout.Dimensions {
			if act.Off() {
				gtx = gtx.Disabled()
			}
			return plaque.small.Layout(gtx, e.Th)
		})
	}
}

func (b *Bar) button(e *env.Env, act env.Act) layout.Widget {
	plaque := b.of(act)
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
			return plaque.tip.Layout(gtx, e.Th, e.Frame, e.Nav.Tip(act.Label+": "+act.Why), func(gtx layout.Context) layout.Dimensions {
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

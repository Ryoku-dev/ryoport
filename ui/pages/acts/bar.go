package acts

import (
	"slices"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// Bar is a row of acts as buttons, with the menu that holds them all.
type Bar struct {
	buttons map[string]*kit.Plaque
	more    kit.IconPlaque
}

// Layout draws the acts that have a place on the page and a button for the
// rest. A greyed one keeps its reason in the menu.
func (b *Bar) Layout(gtx layout.Context, e *env.Env, acts []env.Act) layout.Dimensions {
	widgets := make([]layout.Widget, 0, 6)
	hidden := false
	for _, act := range acts {
		if act.Place == env.InMenu {
			hidden = true
			continue
		}
		widgets = append(widgets, b.button(e, act))
	}
	if hidden {
		if b.more.Clicked(gtx) {
			e.Nav.OpenMenu(slices.DeleteFunc(slices.Clone(acts), func(act env.Act) bool { return act.Place != env.InMenu }))
		}
		widgets = append(widgets, func(gtx layout.Context) layout.Dimensions {
			b.more.Small, b.more.Kind, b.more.Icon, b.more.Description = true, kit.PlaqueLine, icons.MoreHoriz, "More actions"
			return b.more.Layout(gtx, e.Th)
		})
	}
	return common.Acts(gtx, e.Th.Sp.S2, widgets...)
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
		b.buttons = make(map[string]*kit.Plaque)
	}
	plaque := b.buttons[act.ID]
	if plaque == nil {
		plaque = new(kit.Plaque)
		b.buttons[act.ID] = plaque
	}
	return func(gtx layout.Context) layout.Dimensions {
		if act.Off() {
			gtx = gtx.Disabled()
		}
		if plaque.Clicked(gtx) {
			act.Run()
		}
		plaque.Small, plaque.Icon, plaque.Label = true, act.Icon, act.Label
		switch {
		case act.Place == env.AsMain:
			plaque.Kind = kit.PlaqueGold
		case act.Danger:
			plaque.Kind = kit.PlaqueDangerLine
		default:
			plaque.Kind = kit.PlaqueLine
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

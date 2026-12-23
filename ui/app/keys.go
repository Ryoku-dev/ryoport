package app

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
)

type shortcutAction uint8

const (
	shortcutPalette shortcutAction = iota
	shortcutSearch
	shortcutNew
	shortcutDestination
	shortcutRefresh
	shortcutBack
	shortcutQuit
	shortcutHelp
	shortcutReturn
)

type shortcut struct {
	Name   key.Name
	Mods   key.Modifiers
	Action shortcutAction
	// Index is the rail destination a shortcutDestination goes to.
	Index int
}

var shortcuts = [...]shortcut{
	{Name: "K", Mods: key.ModShortcut, Action: shortcutPalette},
	{Name: "/", Action: shortcutSearch},
	{Name: "N", Mods: key.ModShortcut, Action: shortcutNew},
	{Name: "1", Mods: key.ModShortcut, Action: shortcutDestination, Index: 0},
	{Name: "2", Mods: key.ModShortcut, Action: shortcutDestination, Index: 1},
	{Name: "3", Mods: key.ModShortcut, Action: shortcutDestination, Index: 2},
	{Name: "4", Mods: key.ModShortcut, Action: shortcutDestination, Index: 3},
	{Name: "5", Mods: key.ModShortcut, Action: shortcutDestination, Index: 4},
	{Name: "6", Mods: key.ModShortcut, Action: shortcutDestination, Index: 5},
	{Name: "R", Mods: key.ModShortcut, Action: shortcutRefresh},
	{Name: key.NameEscape, Action: shortcutBack},
	{Name: "Q", Mods: key.ModShortcut, Action: shortcutQuit},
	{Name: "?", Mods: key.ModShift, Action: shortcutHelp},
	{Name: "?", Action: shortcutHelp},
	{Name: "/", Mods: key.ModShift, Action: shortcutHelp},
	{Name: key.NameF1, Action: shortcutHelp},
	{Name: key.NameLeftArrow, Mods: key.ModAlt, Action: shortcutReturn},
}

var shortcutFilters = func() []event.Filter {
	filters := make([]event.Filter, len(shortcuts))
	for i, shortcut := range shortcuts {
		filters[i] = key.Filter{Name: shortcut.Name, Required: shortcut.Mods}
	}
	return filters
}()

var modalShortcutFilters = []event.Filter{
	key.Filter{Name: key.NameEscape},
	key.Filter{Name: "Q", Required: key.ModShortcut},
}

type keys struct{}

func (keys) Layout(gtx layout.Context, e *env.Env, shell *shell) {
	filters := shortcutFilters
	if modal(e.Nav) {
		filters = modalShortcutFilters
	}
	for {
		event, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		keyEvent, ok := event.(key.Event)
		if !ok || keyEvent.State != key.Press {
			continue
		}
		found, ok := shortcutFor(keyEvent)
		if !ok {
			continue
		}
		action := found.Action
		if modal(e.Nav) && action != shortcutBack && action != shortcutQuit {
			continue
		}
		// a bare character is text while a field has the keyboard
		if len(found.Name) == 1 && !found.Mods.Contain(key.ModShortcut) && appkit.Typing(gtx, shell) {
			continue
		}
		switch action {
		case shortcutPalette:
			e.Nav.Palette = true
		case shortcutSearch:
			if e.Nav.Page == store.PageCreate || e.Nav.Page == store.PageActivity || e.Nav.Draft.Kind == env.DraftInstant || e.Nav.ReadingLog() {
				e.Nav.FocusSearch()
				gtx.Execute(op.InvalidateCmd{})
				break
			}
			// Home and Settings are searched with the palette
			if !e.Nav.Page.Section() {
				e.Nav.Palette = true
				break
			}
			if e.Class == env.Compact || e.Nav.Draft.Kind != env.DraftNone {
				e.Nav.Clear()
			}
			e.Nav.FocusSearch()
			e.Nav.Palette = false
			gtx.Execute(op.InvalidateCmd{})
		case shortcutNew:
			e.Nav.Menu = &env.Menu{Acts: acts.New(e, ""), FromKey: true, Top: true}
			e.Nav.Palette = false
			gtx.Execute(op.InvalidateCmd{})
		case shortcutDestination:
			if page := env.Destinations[found.Index].Page; env.Offers(page, e.Snap) {
				e.Nav.Go(page)
			}
		case shortcutRefresh:
			e.Ops.Refresh()
			if e.Nav.Page == store.PageCreate {
				shell.catalog.Refresh(e.Ops)
			}
		case shortcutBack:
			if e.Nav.Page == store.PageCreate && e.Nav.Confirm == nil && !e.Nav.Palette && shell.catalog.Back() {
				gtx.Execute(op.InvalidateCmd{})
			} else {
				e.Nav.Back()
			}
		case shortcutReturn:
			if e.Nav.Return() {
				gtx.Execute(op.InvalidateCmd{})
			}
		case shortcutHelp:
			e.Nav.Help = !e.Nav.Help
			gtx.Execute(op.InvalidateCmd{})
		case shortcutQuit:
			shell.window.Perform(system.ActionClose)
		}
	}
	if !modal(e.Nav) && !e.Nav.Palette {
		listKeys(gtx, e, shell)
	}
}

// modal reports whether a question or a menu is over the window.
func modal(n *env.Nav) bool {
	return n.Confirm != nil || n.Prompt != nil || n.Menu != nil || n.Help
}

var listFilters = func() []event.Filter {
	filters := []event.Filter{
		key.Filter{Name: key.NameUpArrow}, key.Filter{Name: key.NameDownArrow},
		key.Filter{Name: key.NameHome}, key.Filter{Name: key.NameEnd},
		key.Filter{Name: key.NamePageUp}, key.Filter{Name: key.NamePageDown},
		key.Filter{Name: key.NameReturn, Optional: key.ModShortcut}, key.Filter{Name: key.NameEnter, Optional: key.ModShortcut},
		key.Filter{Name: key.NameDeleteForward}, key.Filter{Name: "A", Required: key.ModShortcut},
	}
	for _, letter := range "JKXMSRPTOLFECB" {
		filters = append(filters, key.Filter{Name: key.Name(letter)})
	}
	return filters
}()

// listKeys moves through the list on screen and acts on its current row. The
// list itself needs no focus for it, so the keys go on working after a click
// on a button.
func listKeys(gtx layout.Context, e *env.Env, shell *shell) {
	for {
		got, ok := gtx.Event(listFilters...)
		if !ok {
			return
		}
		press, ok := got.(key.Event)
		if !ok || press.State != key.Press || e.Nav.Page == store.PageCreate || e.Nav.Draft.Kind != env.DraftNone {
			continue
		}
		letter := len(press.Name) == 1 && press.Modifiers == 0 || press.Name == key.NameDeleteForward
		if letter && appkit.Typing(gtx, shell) {
			continue
		}
		pageRows := 10
		switch press.Name {
		case key.NameUpArrow, "K":
			move(gtx, e.Nav, -1)
		case key.NameDownArrow, "J":
			move(gtx, e.Nav, 1)
		case key.NameHome:
			move(gtx, e.Nav, -farAway)
		case key.NameEnd:
			move(gtx, e.Nav, farAway)
		case key.NamePageUp, key.NamePageDown:
			way := 1
			if press.Name == key.NamePageUp {
				way = -1
			}
			if e.Nav.Selected == "" && len(e.Nav.Rows) > 0 {
				move(gtx, e.Nav, way*pageRows)
			} else {
				e.Nav.ScrollBy(.85 * float32(way))
			}
		case key.NameReturn, key.NameEnter:
			id := e.Nav.Cursor
			switch {
			case id == "":
				move(gtx, e.Nav, 1)
			case press.Modifiers != 0:
				acts.Main(e, id)
			default:
				e.Nav.Select(id)
			}
		case "A":
			if e.Nav.Selected != "" {
				break // the reader is in what is open, not in the list beside it
			}
			for _, id := range e.Nav.Rows {
				if !e.Nav.Marked[id] {
					e.Nav.Mark(id)
				}
			}
		case "X":
			if e.Nav.Cursor != "" {
				e.Nav.Mark(e.Nav.Cursor)
				e.Nav.Move(1)
			}
		case "M":
			if targets := e.Nav.Targets(); len(targets) == 1 {
				e.Nav.Menu = &env.Menu{Acts: acts.For(e, targets[0]), FromKey: true}
			} else if len(targets) > 1 {
				e.Nav.Menu = &env.Menu{Acts: acts.Bulk(e, targets), FromKey: true}
			}
		case key.NameDeleteForward:
			acts.Key(e, "Del", e.Nav.Targets())
		default:
			acts.Key(e, string(press.Name), e.Nav.Targets())
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

// farAway is further than any list or page is long.
const farAway = 10000

// move goes to another row, or scrolls a page that has no rows.
func move(gtx layout.Context, n *env.Nav, delta int) {
	if len(n.Rows) == 0 {
		n.ScrollBy(.15 * float32(delta))
		return
	}
	n.Move(delta)
	// a clicked row keeps the focus, and Enter would press that one again
	gtx.Execute(key.FocusCmd{})
}

func shortcutFor(event key.Event) (shortcut, bool) {
	if event.State != key.Press {
		return shortcut{}, false
	}
	for _, candidate := range shortcuts {
		if event.Name == candidate.Name && event.Modifiers == candidate.Mods {
			return candidate, true
		}
	}
	return shortcut{}, false
}

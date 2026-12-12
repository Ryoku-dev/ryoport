package app

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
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
	if e.Nav.Confirm != nil {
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
		if e.Nav.Confirm != nil && action != shortcutBack && action != shortcutQuit {
			continue
		}
		switch action {
		case shortcutPalette:
			e.Nav.Palette = true
			shell.rail.CloseNew()
		case shortcutSearch:
			shell.rail.CloseNew()
			if e.Nav.Page == store.PageCreate || e.Nav.Draft.Kind == env.DraftInstant {
				e.Nav.FocusSearch()
				gtx.Execute(op.InvalidateCmd{})
				break
			}
			// Home, Activity and Settings have no list to search: their
			// search is the palette, as Home's search field is.
			if !e.Nav.Page.Section() {
				e.Nav.Palette = true
				break
			}
			if e.Class == env.Compact {
				e.Nav.Clear()
			}
			e.Nav.FocusSearch()
			e.Nav.Palette = false
			gtx.Execute(op.InvalidateCmd{})
		case shortcutNew:
			shell.rail.ToggleNew()
			e.Nav.Palette = false
			gtx.Execute(op.InvalidateCmd{})
		case shortcutDestination:
			if page := env.Destinations[found.Index].Page; env.Offers(page, e.Snap) {
				e.Nav.Go(page)
				shell.rail.CloseNew()
			}
		case shortcutRefresh:
			e.Ops.Refresh()
			if e.Nav.Page == store.PageCreate {
				shell.catalog.Refresh(e.Ops)
			}
		case shortcutBack:
			if shell.rail.CloseNew() {
				break
			}
			if e.Nav.Page == store.PageCreate && e.Nav.Confirm == nil && !e.Nav.Palette && shell.catalog.Back() {
				gtx.Execute(op.InvalidateCmd{})
			} else {
				e.Nav.Back()
			}
		case shortcutQuit:
			shell.window.Perform(system.ActionClose)
		}
	}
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

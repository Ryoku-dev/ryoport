package app

import (
	"testing"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/control"
	"github.com/ryoku-dev/ryoport/internal/store"
)

// A machine an agent drives can be watched and not touched until the person
// takes control, which the page and the list both offer.
func TestAnAgentsMachineIsWatchedUntilTaken(t *testing.T) {
	const id, screen = "machine:ubuntu-24.04", "Open ubuntu-24.04"
	for _, one := range []struct {
		holder    control.Holder
		has, lack []string
	}{
		{control.Nobody, []string{screen, "Open"}, []string{"Take control", "Give back"}},
		{control.Agent, []string{"Take control"}, []string{screen, "Open", "Give back"}},
		{control.Person, []string{screen, "Give back"}, []string{"Take control"}},
	} {
		for _, width := range []int{640, 1000, 1536} {
			w := newTestWindow(t, design.Lithic, palette.Dark, width, 864)
			driven(w, one.holder, "")
			w.shell.nav.Select(id)
			for range 4 {
				w.frame()
			}
			for _, label := range one.has {
				if w.named(label).Empty() {
					t.Errorf("%q, %d wide: no %q", one.holder, width, label)
				}
			}
			for _, label := range one.lack {
				if !w.named(label).Empty() {
					t.Errorf("%q, %d wide: there is %q", one.holder, width, label)
				}
			}
		}
	}
	w := newTestWindow(t, design.Lithic, palette.Dark, 1536, 864)
	driven(w, control.Agent, "")
	w.shell.nav.Go(store.PageMachines)
	w.shell.nav.Cursor = id
	w.frame()
	w.press("O")
	if w.shell.nav.Selected != id {
		t.Errorf("O on the list opens %q, not the page to watch", w.shell.nav.Selected)
	}
}

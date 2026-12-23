package app

import (
	"image"
	"testing"

	"gioui.org/io/key"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
)

func (w *testWindow) named(label string) image.Rectangle {
	for _, node := range w.router.AppendSemantics(nil) {
		if node.Desc.Label == label {
			return node.Desc.Bounds
		}
	}
	return image.Rectangle{}
}

// Going through the tabs of a page leaves them where they are, so the next
// press lands on the tab it was meant for.
func TestTabsStayWhereTheyAre(t *testing.T) {
	for _, page := range []struct {
		id   model.ID
		tabs []string
	}{
		{"machine:ubuntu-24.04", []string{"Overview", "Hardware", "Snapshots", "Sharing"}},
		{"server:atlas", []string{"Overview", "Access", "Tunnels", "Apps"}},
		{"container:shop-web-1", []string{"Overview", "Logs", "Environment", "Storage"}},
	} {
		for width := 1280; width <= 2000; width += 40 {
			w := newTestWindow(t, design.Lithic, palette.Dark, width, 864)
			w.shell.nav.Select(page.id)
			var first image.Rectangle
			for _, tab := range page.tabs {
				w.shell.nav.SetTab(page.id.Kind(), tab)
				for range 3 {
					w.frame()
				}
				at := w.named(page.tabs[1])
				if first.Empty() {
					first = at
				}
				if at != first || at.Empty() {
					t.Errorf("%s, %d wide: on %s the tab %s is at %v, not %v", page.id, width, tab, page.tabs[1], at, first)
				}
			}
		}
	}
}

func (w *testWindow) press(name key.Name) {
	w.router.Queue(key.Event{Name: name, State: key.Press}, key.Event{Name: name, State: key.Release})
	for range 4 {
		w.frame()
	}
}

func (w *testWindow) write(text string) {
	w.router.Queue(key.EditEvent{Range: key.Range{Start: 0, End: 99}, Text: text})
	for range 4 {
		w.frame()
	}
}

// The bar is the one search. What is typed narrows the list on screen as it is
// typed; Tab keeps it so, Escape gives the whole list back, and what no row
// holds leaves the list alone.
func TestTheBarNarrowsTheList(t *testing.T) {
	w := newTestWindow(t, design.Lithic, palette.Dark, 1536, 864)
	nav := &w.shell.nav
	nav.Go(store.PageServers)
	w.frame()
	w.frame()
	all := nav.Found.All
	if all < 4 || nav.Found.Shown != all {
		t.Fatalf("the whole list shows %+v", nav.Found)
	}
	w.press("/")
	if !nav.Palette {
		t.Fatal("/ does not open the bar")
	}
	w.write("atlas")
	if len(nav.Rows) != 1 || nav.Rows[0] != "server:atlas" {
		t.Fatalf("atlas shows %v", nav.Rows)
	}
	w.write("restart paperless")
	if len(nav.Rows) != all {
		t.Errorf("an act leaves %d of %d rows", len(nav.Rows), all)
	}
	w.write("atlas")
	w.press(key.NameTab)
	if nav.Palette || nav.Query != "atlas" || len(nav.Rows) != 1 || nav.Cursor != "server:atlas" {
		t.Fatalf("Tab: open %v, kept %q, rows %v, on %q", nav.Palette, nav.Query, nav.Rows, nav.Cursor)
	}
	w.press("/")
	if nav.Typing != "atlas" || len(nav.Rows) != 1 {
		t.Errorf("the bar opens with %q on %v", nav.Typing, nav.Rows)
	}
	w.press(key.NameEscape)
	if nav.Palette || nav.Query != "" || len(nav.Rows) != all {
		t.Errorf("Escape: open %v, kept %q, %d rows", nav.Palette, nav.Query, len(nav.Rows))
	}
	nav.Narrow(store.PageServers, "atlas")
	w.frame()
	w.press(key.NameEscape)
	if nav.Query != "" || nav.Page != store.PageServers {
		t.Errorf("Escape on a narrowed list: %q on %s", nav.Query, nav.Page)
	}
	// Enter goes there, and the words are done with
	w.press("/")
	w.write("atlas")
	w.press(key.NameReturn)
	if nav.Selected != "server:atlas" || nav.Query != "" || nav.Palette {
		t.Errorf("Enter: %q open, kept %q", nav.Selected, nav.Query)
	}
}

// Words nothing on the page holds are not kept when the bar closes.
func TestTheBarKeepsOnlyWhatItFound(t *testing.T) {
	w := newTestWindow(t, design.Lithic, palette.Dark, 1536, 864)
	nav := &w.shell.nav
	for _, page := range []store.Page{store.PageHome, store.PageServers, store.PageActivity} {
		nav.Go(page)
		w.frame()
		w.press("/")
		w.write("zzzz")
		nav.Palette = false
		w.frame()
		w.frame()
		if nav.Query != "" || nav.Typing != "" {
			t.Errorf("%s keeps %q, %q", page, nav.Query, nav.Typing)
		}
	}
}

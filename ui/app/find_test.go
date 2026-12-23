package app

import (
	"image"
	"testing"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/model"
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

package env

import (
	"testing"

	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
)

func TestClosingALogGoesBackToWhatWasOpen(t *testing.T) {
	nas := model.NewID(model.KindServer, "nas")
	log := Draft{Kind: DraftRun, Targets: "nas", Title: "Log of web"}
	for _, start := range []func(*Nav){func(n *Nav) { n.Select(nas) }, func(n *Nav) { n.Go(store.PageHome) }} {
		var n Nav
		start(&n)
		page, selected := n.Page, n.Selected
		n.Open(log)
		if !n.ReadingLog() || n.Page != store.PageServers {
			t.Fatalf("the log is not open: %+v", n)
		}
		n.Open(Draft{Kind: DraftRun, Targets: "nas"})
		n.CloseDraft()
		if n.Page != page || n.Selected != selected || n.Draft != (Draft{}) {
			t.Errorf("closing led to %s %q, want %s %q", n.Page, n.Selected, page, selected)
		}
	}
}

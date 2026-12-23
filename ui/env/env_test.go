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

func TestEscapeFromWhatAServerRunsGoesBackToTheServer(t *testing.T) {
	n := &Nav{Page: store.PageServers}
	n.Select("server:nas")
	n.Select("container-on:nas/docker/web")
	if n.Page != store.PageContainers {
		t.Fatalf("page = %s", n.Page)
	}
	if n.Back(); n.Page != store.PageServers || n.Selected != "server:nas" {
		t.Errorf("back to %s %s, want the server", n.Page, n.Selected)
	}
	n = &Nav{Page: store.PageContainers}
	n.Select("container-on:nas/docker/web")
	if n.Back(); n.Page != store.PageContainers || n.Selected != "" {
		t.Errorf("back to %s %s, want the list", n.Page, n.Selected)
	}
}

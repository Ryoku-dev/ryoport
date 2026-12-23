package app

import (
	"testing"
	"time"

	"github.com/ryoku-dev/ryoport/internal/model"
)

func TestNoticeJoinsWhatWasDoneToSeveral(t *testing.T) {
	now := time.Unix(100, 0)
	var n notice
	for _, text := range []string{"Shut down arch-kernel", "Shut down fedora-43", "Shut down fedora-43", "Shut down db"} {
		n.say(now, model.EventOK, text, "")
	}
	if got := n.words(); got != "Shut down arch-kernel, fedora-43 and db" {
		t.Errorf("three alike read %q", got)
	}
	n.say(now, model.EventOK, "Restarted api on web-1", "")
	n.say(now, model.EventOK, "Restarted shop on web-1", "")
	if got := n.words(); got != "Restarted api and shop on web-1" {
		t.Errorf("two on one server read %q", got)
	}
	n.say(now, model.EventOK, "Restarted shop on nas", "")
	if got := n.words(); got != "Restarted shop on nas" {
		t.Errorf("one elsewhere reads %q", got)
	}
	n.say(now, model.EventOK, "Removed cirrus", "token")
	n.say(now, model.EventOK, "Removed dune", "other")
	if got := n.words(); got != "Removed dune" || n.undo != "other" {
		t.Errorf("each way back is one thing's: %q, %q", got, n.undo)
	}
	if n.until != now.Add(undoLife) {
		t.Errorf("the way back is gone after %v", n.until.Sub(now))
	}
}

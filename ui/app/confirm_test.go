package app

import (
	"testing"

	"gioui.org/io/key"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/ui/env"
)

// Enter is yes to a restart, no to what is lost for good, and yes again once
// the name was typed.
func TestConfirmEnter(t *testing.T) {
	for _, test := range []struct {
		name  string
		ask   env.Confirm
		typed string
		want  bool
	}{
		{"safe", env.Confirm{Title: "Restart db?", Action: "Restart", Safe: true}, "", true},
		{"danger", env.Confirm{Title: "Cut db off?", Action: "Force off"}, "", false},
		{"named", env.Confirm{Title: "Delete db?", Action: "Delete", TypeToConfirm: "db-1"}, "db-1", true},
		{"misnamed", env.Confirm{Title: "Delete db?", Action: "Delete", TypeToConfirm: "db-1"}, "db-", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := newTestWindow(t, design.Lithic, palette.Dark, 1280, 800)
			w.frame()
			ran := false
			test.ask.Run = func() { ran = true }
			w.shell.nav.Ask(test.ask)
			for range 4 {
				w.frame()
			}
			if test.typed != "" {
				w.router.Queue(key.EditEvent{Text: test.typed})
				w.frame()
			}
			w.router.Queue(key.Event{Name: key.NameReturn, State: key.Press}, key.Event{Name: key.NameReturn, State: key.Release})
			for range 3 {
				w.frame()
			}
			if ran != test.want {
				t.Errorf("Enter ran it: %v, want %v", ran, test.want)
			}
		})
	}
}

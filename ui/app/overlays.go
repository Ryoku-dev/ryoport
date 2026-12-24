package app

import (
	"io"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/clipboard"
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoport/ui/env"
)

type overlays struct {
	pointer    pointerTrack
	menu       menuOverlay
	prompt     promptOverlay
	help       helpOverlay
	late       lateClick
	confirm    confirmOverlay
	lastNotice uint64
}

func (o *overlays) Layout(gtx layout.Context, e *env.Env, shell *shell) {
	shell.dock.Layout(gtx, e, shell.palette)

	o.menu.Layout(gtx, e, o.pointer.at)
	o.prompt.Layout(gtx, e)
	o.help.Layout(gtx, e)
	o.confirm.Layout(gtx, e)
	if what, text, ok := e.Nav.TakeCopy(); ok {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(text))})
		e.Say(i18n.Tf("Copied %s", what), false)
	}
	o.late.Layout(gtx, e, o.pointer)
	o.pointer.Layout(gtx)
}

// hear passes on what the store has to say since the last frame.
func (o *overlays) hear(gtx layout.Context, e *env.Env, bar *notice) {
	previous := o.lastNotice
	for _, notice := range e.Snap.Notices {
		if notice.ID > previous {
			bar.say(gtx.Now, notice.Level, notice.Text, notice.Undo)
			o.lastNotice = max(o.lastNotice, notice.ID)
		}
	}
}

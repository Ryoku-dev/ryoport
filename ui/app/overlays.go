package app

import (
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/ui/env"
)

type overlays struct {
	pointer       pointerTrack
	menu          menuOverlay
	prompt        promptOverlay
	help          helpOverlay
	late          lateClick
	confirm       kit.Confirm
	activeConfirm *env.Confirm
	lastNotice    uint64
}

func (o *overlays) Layout(gtx layout.Context, e *env.Env, shell *shell) {
	shell.dock.Layout(gtx, e, shell.palette)

	o.menu.Layout(gtx, e, o.pointer.at)
	o.prompt.Layout(gtx, e)
	o.help.Layout(gtx, e)
	o.layoutConfirm(gtx, e)
	if what, text, ok := e.Nav.TakeCopy(); ok {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(text))})
		e.Say("Copied "+what, false)
	}
	o.late.Layout(gtx, e, o.pointer)
	o.pointer.Layout(gtx)
}

func (o *overlays) layoutConfirm(gtx layout.Context, e *env.Env) {
	requested := e.Nav.Confirm
	if requested != nil && o.activeConfirm != requested {
		o.activeConfirm = requested
		o.confirm.Dialog.Open = true
	}
	pending := o.activeConfirm
	if pending == nil {
		return
	}
	if requested == nil {
		o.confirm.Dialog.Open = false
	}
	o.confirm.Danger = !pending.Safe
	// Enter in the field where the name is typed writes a line break
	entered := false
	if typed := o.confirm.ConfirmationText(); strings.Contains(typed, "\n") {
		typed = strings.ReplaceAll(typed, "\n", "")
		o.confirm.SetConfirmationText(typed)
		entered = typed == pending.TypeToConfirm && o.confirm.Dialog.Open
	}
	if entered {
		o.confirm.Dialog.Dismiss(gtx)
		o.confirm.SetConfirmationText("")
	}
	if o.confirm.Layout(gtx, e.Th, pending.Title, pending.Body, pending.Action, pending.TypeToConfirm) || entered {
		run := pending.Run
		e.Nav.Confirm = nil
		if run != nil {
			run()
		}
	}
	if !o.confirm.Dialog.Open && e.Nav.Confirm == pending {
		e.Nav.Confirm = nil
	}
	if o.confirm.Closed() {
		o.activeConfirm = nil
	}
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

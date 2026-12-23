package app

import (
	"context"

	gioapp "gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/x/explorer"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/internal/vm"
)

const applicationID = "dev.ryoku.ryoport"

func init() {
	gioapp.ID = applicationID
}

// Run owns the window until the platform destroys it.
func Run(l Launch) error {
	var window gioapp.Window
	window.Option(
		gioapp.Title("Ryoport"),
		gioapp.Size(unit.Dp(1280), unit.Dp(800)),
		gioapp.MinSize(unit.Dp(640), unit.Dp(520)),
		gioapp.Decorated(false),
	)
	// Ryoport is a workspace and opens maximized. On Ryoku the compositor's
	// rule does that, and niri's tamer undoes a client's own request, so
	// only elsewhere does the window ask for it, once, before it maps.
	if !shellSettingsExist() {
		window.Option(gioapp.Maximized.Option())
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	posts := newPostQueue(window.Invalidate)
	state := store.New(store.Options{
		VM:         vm.Guarded(),
		Invalidate: window.Invalidate,
		Quit:       func() { window.Perform(system.ActionClose) },
	})
	state.Run(ctx)

	sh := newShell(&window, state, posts.Post, palette.ReadDesktop())
	sh.route(l.Select, l.Page)

	fileExplorer := explorer.NewExplorer(&window)
	sh.files = newFileChooser(fileExplorer, posts.Post)

	go func() {
		_ = palette.WatchDesktop(ctx, func(d palette.Desktop) {
			posts.Post(func() { sh.setDesktop(d) })
		})
	}()
	sh.listen(ctx, l.Messages, posts.Post)

	var ops op.Ops
	for {
		event := window.Event()
		fileExplorer.ListenEvents(event)
		switch event := event.(type) {
		case gioapp.ConfigEvent:
			kit.SetFocused(event.Config.Focused)
			sh.Config(event.Config)
		case gioapp.FrameEvent:
			posts.Drain()
			sh.Frame(event, &ops, state.Snapshot())
			event.Frame(&ops)
			// Gio drops an Invalidate made while a frame is being drawn, so
			// work posted during this one (a new desktop reading) asks again
			if posts.Pending() {
				window.Invalidate()
			}
		case gioapp.DestroyEvent:
			cancel()
			return nil
		}
	}
}

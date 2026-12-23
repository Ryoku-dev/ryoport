package app

import (
	"context"
	"image/color"
	"os"
	"sync"

	gioapp "gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/cli"
	"github.com/ryoku-dev/ryoport/internal/instance"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/internal/xdg"
	"github.com/ryoku-dev/ryoport/ui/env"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/activity"
	"github.com/ryoku-dev/ryoport/ui/pages/console"
	"github.com/ryoku-dev/ryoport/ui/pages/container"
	"github.com/ryoku-dev/ryoport/ui/pages/create"
	"github.com/ryoku-dev/ryoport/ui/pages/fleet"
	"github.com/ryoku-dev/ryoport/ui/pages/machine"
	palettepage "github.com/ryoku-dev/ryoport/ui/pages/palette"
	passthroughpage "github.com/ryoku-dev/ryoport/ui/pages/passthrough"
	"github.com/ryoku-dev/ryoport/ui/pages/server"
	"github.com/ryoku-dev/ryoport/ui/pages/settings"
)

type shell struct {
	window *gioapp.Window
	store  *store.Store
	post   func(func())
	frame  uint64

	theme *theme.Theme
	files env.Files
	nav   env.Nav
	logos *appkit.Logos

	rail        rail
	dock        dock
	edges       [4]appkit.Glide
	keys        keys
	decorations decorations
	overlays    overlays

	home             *fleet.Home
	machines         *fleet.View
	servers          *fleet.View
	containers       *fleet.View
	container        *container.View
	server           *server.View
	guest            *server.Guest
	serverDraft      *server.Draft
	containerDraft   *container.Draft
	run              *server.Run
	machine          *machine.View
	console          *console.View
	consoleDraft     *console.Draft
	passthrough      *passthroughpage.View
	passthroughDraft *passthroughpage.Draft
	catalog          *create.Catalog
	instant          *create.Instant
	importISO        *create.Import
	spawn            *create.Spawn
	activity         *activity.View
	settings         *settings.View
	palette          *palettepage.Palette

	config    gioapp.Config
	lastFocus store.Focus
	haveFocus bool
	// desktop is the latest reading of the Ryoku desktop's style; the
	// window wears it whenever it runs on a Ryoku desktop
	desktop        palette.Desktop
	shellJSON      bool
	shaper         *text.Shaper
	appearance     appearance
	density        string
	workStamp      workNavStamp
	workStampReady bool
	workEnter      anim.Tween
}

func newShell(window *gioapp.Window, state *store.Store, post func(func()), desktop palette.Desktop) *shell {
	th := theme.NewFor(desktop)
	appkit.Lift(th)
	s := &shell{
		window:           window,
		store:            state,
		post:             post,
		theme:            th,
		desktop:          desktop,
		shellJSON:        shellSettingsExist(),
		shaper:           th.Shaper,
		home:             fleet.NewHome(),
		machines:         fleet.New(store.PageMachines),
		servers:          fleet.New(store.PageServers),
		containers:       fleet.New(store.PageContainers),
		container:        container.New(),
		server:           server.New(),
		guest:            server.NewGuest(),
		serverDraft:      server.NewDraft(),
		containerDraft:   new(container.Draft),
		run:              server.NewRun(),
		machine:          machine.New(),
		console:          console.New(),
		consoleDraft:     console.NewDraft(),
		passthrough:      passthroughpage.New(),
		passthroughDraft: passthroughpage.NewDraft(),
		catalog:          create.New(),
		instant:          create.NewInstant(),
		importISO:        create.NewImport(),
		spawn:            create.NewSpawn(),
		activity:         activity.New(),
		settings:         settings.New(),
		palette:          palettepage.New(),
	}
	s.nav.Page = store.PageHome
	s.logos = appkit.NewLogos(window.Invalidate, th)
	s.decorations.window = window
	return s
}

// route opens the window where a launch asked: the resource --select names,
// in its section, and then the page --page names.
func (s *shell) route(selected model.ID, page store.Page) {
	if page == "" {
		page = store.PageHome
	}
	s.nav.Confirm = nil
	if selected != "" {
		s.nav.Select(selected)
	} else if page == s.nav.Page {
		s.nav.Clear()
	}
	if page != s.nav.Page {
		s.nav.Go(page)
	}
	s.nav.Palette, s.nav.Typing = false, ""
	if page == store.PageCreate {
		s.store.LoadCatalog(false)
	}
}

func (s *shell) listen(ctx context.Context, messages <-chan instance.Message, post func(func())) {
	if messages == nil {
		return
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case message, ok := <-messages:
				if !ok {
					return
				}
				selected, page := cli.ParseWindow(message.Args)
				post(func() {
					s.route(selected, page)
					s.window.Perform(system.ActionRaise)
				})
			}
		}
	}()
}

// appearance is everything the window's theme is built from.
type appearance struct {
	ready   bool
	desktop bool
	mode    string
	reduce  bool
}

func shellSettingsExist() bool {
	_, err := os.Stat(xdg.RyokuShellSettings())
	return err == nil
}

// setDesktop takes a new reading of the desktop's style and colours.
func (s *shell) setDesktop(d palette.Desktop) {
	s.desktop = d
	s.shellJSON = shellSettingsExist()
	if s.appearance.desktop {
		s.buildTheme()
	}
}

// buildTheme makes the theme for the current appearance. On a Ryoku desktop
// the window wears the desktop's design, colours and reduced motion; anywhere
// else it draws Lithic in the dark or light signature the reader chose.
func (s *shell) buildTheme() {
	if s.appearance.desktop {
		s.theme = theme.NewFor(s.desktop, theme.WithShaper(s.shaper))
	} else {
		mode := palette.Dark
		if s.appearance.mode == "light" {
			mode = palette.Light
		}
		s.theme = theme.New(palette.FromPalette(palette.Load(mode), palette.Look{}), theme.WithShaper(s.shaper))
		anim.SetReduce(s.appearance.reduce)
	}
	appkit.Lift(s.theme)
	s.density = ""
}

func (s *shell) Frame(frame gioapp.FrameEvent, ops *op.Ops, snapshot *store.Snapshot) {
	gtx := gioapp.NewContext(ops, frame)
	if snapshot == nil {
		return
	}
	s.applySettings(snapshot)
	s.logos.Letter = s.theme.T.Row
	s.frame++

	e := &env.Env{
		Th:      s.theme,
		Desktop: s.appearance.desktop,
		Visible: s.config.Mode != gioapp.Minimized,
		Focused: s.config.Focused,
		Snap:    snapshot,
		Ops:     s.store,
		Nav:     &s.nav,
		Logos:   s.logos,
		Say: func(text string, wrong bool) {
			level := model.EventInfo
			if wrong {
				level = model.EventWarn
			}
			s.dock.notice.say(frame.Now, level, text, "")
			gtx.Execute(op.InvalidateCmd{})
		},
		Class: windowClass(frame.Metric.PxToDp(gtx.Constraints.Max.X)),
		Now:   frame.Now,
		Frame: s.frame,
		Files: s.files,
		Post:  s.post,
	}

	beforeNavigation := navigationStamp(s.nav)
	s.prepareWorkTransition(gtx, beforeNavigation)
	paint.Fill(gtx.Ops, windowPlane(e.Th))
	s.overlays.pointer.Update(gtx, e)
	s.overlays.hear(gtx, e, &s.dock.notice)
	s.nav.Settle()
	s.nav.Rows = nil // the list drawn in this frame says which rows there are
	s.Layout(gtx, e)
	s.overlays.Layout(gtx, e, s)
	// Gio hands a key to the first caller that asks for it in a frame, so the
	// window's shortcuts ask last: an open menu, the palette or a focused field
	// takes Escape and Enter first, and only what they leave reaches Back.
	s.keys.Layout(gtx, e, s)
	if navigationStamp(s.nav) != beforeNavigation {
		gtx.Execute(op.InvalidateCmd{})
	}
	s.reportFocus(e)
}

// windowPlane is what the rail and the plates lie on.
func windowPlane(th *theme.Theme) color.NRGBA {
	if th.Spec().Look.Engraved {
		return th.R.Ground
	}
	return th.Planes().Side
}

type navStamp struct {
	page     store.Page
	selected model.ID
	draft    env.Draft
	palette  bool
	confirm  *env.Confirm
}

func navigationStamp(nav env.Nav) navStamp {
	return navStamp{
		page: nav.Page, selected: nav.Selected, draft: nav.Draft,
		palette: nav.Palette, confirm: nav.Confirm,
	}
}

func (s *shell) applySettings(snapshot *store.Snapshot) {
	settings := snapshot.Settings.Appearance
	want := appearance{ready: true, desktop: s.onDesktop(snapshot), mode: settings.Mode, reduce: settings.ReduceMotion}
	if want.desktop {
		// the desktop decides both; the app's own choice is kept for elsewhere
		want.mode, want.reduce = "", false
	}
	if want != s.appearance {
		s.appearance = want
		s.buildTheme()
	}
	if settings.Density != s.density {
		s.density = settings.Density
		if s.density == "compact" {
			s.theme.Density = theme.Compact
		} else {
			s.theme.Density = theme.Comfortable
		}
	}
}

// onDesktop reports whether Ryoport runs on a Ryoku desktop, whose style the
// window then wears.
func (s *shell) onDesktop(snapshot *store.Snapshot) bool {
	return s.shellJSON || snapshot.Host.Ryoku
}

type postQueue struct {
	mu         sync.Mutex
	pending    []func()
	invalidate func()
}

func newPostQueue(invalidate func()) *postQueue {
	return &postQueue{invalidate: invalidate}
}

func (q *postQueue) Post(f func()) {
	if f == nil {
		return
	}
	q.mu.Lock()
	q.pending = append(q.pending, f)
	q.mu.Unlock()
	q.invalidate()
}

// Pending reports work posted since the last Drain.
func (q *postQueue) Pending() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.pending) > 0
}

func (q *postQueue) Drain() {
	q.mu.Lock()
	pending := q.pending
	q.pending = nil
	q.mu.Unlock()
	for _, f := range pending {
		f()
	}
}

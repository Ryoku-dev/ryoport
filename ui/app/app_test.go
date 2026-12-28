package app

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"

	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

func TestWindowClass(t *testing.T) {
	tests := []struct {
		width unit.Dp
		want  env.Class
	}{
		{width: 640, want: env.Compact},
		{width: 759, want: env.Compact},
		{width: 760, want: env.Medium},
		{width: 1279, want: env.Medium},
		{width: 1280, want: env.Expanded},
		{width: 1920, want: env.Expanded},
	}
	for _, test := range tests {
		if got := windowClass(test.width); got != test.want {
			t.Errorf("windowClass(%v) = %v, want %v", test.width, got, test.want)
		}
	}
}

func TestChooseWork(t *testing.T) {
	serverID := model.NewID(model.KindServer, "ally")
	machineID := model.NewID(model.KindMachine, "debian")
	consoleID := model.NewID(model.KindConsole, "router")
	passthroughID := model.NewID(model.KindPassthrough, "gpu")
	containerID := model.NewID(model.KindContainer, "web")
	snapshot := &store.Snapshot{Resources: []model.Resource{
		{ID: serverID, Kind: model.KindServer},
		{ID: machineID, Kind: model.KindMachine},
		{ID: consoleID, Kind: model.KindConsole},
		{ID: passthroughID, Kind: model.KindPassthrough},
		{ID: containerID, Kind: model.KindContainer},
	}}
	tests := []struct {
		name string
		nav  env.Nav
		want workView
	}{
		{name: "home", nav: env.Nav{Page: store.PageHome}, want: workHome},
		{name: "machines", nav: env.Nav{Page: store.PageMachines}, want: workSection},
		{name: "servers", nav: env.Nav{Page: store.PageServers}, want: workSection},
		{name: "containers", nav: env.Nav{Page: store.PageContainers}, want: workSection},
		{name: "server", nav: env.Nav{Page: store.PageServers, Selected: serverID}, want: workServer},
		{name: "console", nav: env.Nav{Page: store.PageServers, Selected: consoleID}, want: workConsole},
		{name: "machine", nav: env.Nav{Page: store.PageMachines, Selected: machineID}, want: workMachine},
		{name: "passthrough", nav: env.Nav{Page: store.PageMachines, Selected: passthroughID}, want: workPassthrough},
		{name: "container", nav: env.Nav{Page: store.PageContainers, Selected: containerID}, want: workContainer},
		{name: "selection of another section", nav: env.Nav{Page: store.PageServers, Selected: machineID}, want: workSection},
		{name: "missing selection", nav: env.Nav{Page: store.PageServers, Selected: "server:missing"}, want: workSection},
		{name: "catalog", nav: env.Nav{Page: store.PageCreate}, want: workCatalog},
		{name: "activity", nav: env.Nav{Page: store.PageActivity, Draft: env.Draft{Kind: env.DraftServer}}, want: workActivity},
		{name: "settings", nav: env.Nav{Page: store.PageSettings}, want: workSettings},
		{name: "container draft", nav: env.Nav{Page: store.PageContainers, Draft: env.Draft{Kind: env.DraftContainer}}, want: workContainerDraft},
		{name: "server draft", nav: env.Nav{Page: store.PageServers, Draft: env.Draft{Kind: env.DraftServer}}, want: workServerDraft},
		{name: "console draft", nav: env.Nav{Page: store.PageServers, Draft: env.Draft{Kind: env.DraftConsole}}, want: workConsoleDraft},
		{name: "passthrough draft", nav: env.Nav{Page: store.PageMachines, Draft: env.Draft{Kind: env.DraftPassthrough}}, want: workPassthroughDraft},
		{name: "instant draft", nav: env.Nav{Page: store.PageMachines, Draft: env.Draft{Kind: env.DraftInstant}}, want: workInstantDraft},
		{name: "import draft", nav: env.Nav{Page: store.PageMachines, Draft: env.Draft{Kind: env.DraftImport}}, want: workImportDraft},
		{name: "spawn draft", nav: env.Nav{Page: store.PageMachines, Draft: env.Draft{Kind: env.DraftSpawn}}, want: workSpawnDraft},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := chooseWork(test.nav, snapshot); got != test.want {
				t.Fatalf("chooseWork() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestTheListStandsBesideWhatIsOpen(t *testing.T) {
	machineID := model.NewID(model.KindMachine, "debian")
	snapshot := &store.Snapshot{Resources: []model.Resource{
		{ID: machineID, Kind: model.KindMachine},
	}}
	tests := []struct {
		name string
		nav  env.Nav
		want bool
	}{
		{name: "section list", nav: env.Nav{Page: store.PageMachines}},
		{name: "selected resource", nav: env.Nav{Page: store.PageMachines, Selected: machineID}, want: true},
		{name: "missing resource", nav: env.Nav{Page: store.PageMachines, Selected: "machine:missing"}},
		{name: "draft", nav: env.Nav{Page: store.PageMachines, Draft: env.Draft{Kind: env.DraftInstant}}, want: true},
		{name: "home is not a section", nav: env.Nav{Page: store.PageHome}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := besideList(test.nav, snapshot); got != test.want {
				t.Fatalf("besideList() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestShortcutTable(t *testing.T) {
	tests := []struct {
		name  key.Name
		mods  key.Modifiers
		want  shortcutAction
		page  store.Page
		found bool
	}{
		{name: "K", mods: key.ModShortcut, want: shortcutPalette, found: true},
		{name: "/", want: shortcutSearch, found: true},
		{name: "N", mods: key.ModShortcut, want: shortcutNew, found: true},
		{name: "1", mods: key.ModShortcut, want: shortcutDestination, page: store.PageHome, found: true},
		{name: "2", mods: key.ModShortcut, want: shortcutDestination, page: store.PageMachines, found: true},
		{name: "3", mods: key.ModShortcut, want: shortcutDestination, page: store.PageServers, found: true},
		{name: "4", mods: key.ModShortcut, want: shortcutDestination, page: store.PageContainers, found: true},
		{name: "5", mods: key.ModShortcut, want: shortcutDestination, page: store.PageActivity, found: true},
		{name: "6", mods: key.ModShortcut, want: shortcutDestination, page: store.PageSettings, found: true},
		{name: "R", mods: key.ModShortcut, want: shortcutRefresh, found: true},
		{name: key.NameEscape, want: shortcutBack, found: true},
		{name: "Q", mods: key.ModShortcut, want: shortcutQuit, found: true},
		{name: "K", found: false},
		{name: "/", mods: key.ModShortcut, found: false},
		{name: "7", mods: key.ModShortcut, found: false},
	}
	for _, test := range tests {
		event := key.Event{Name: test.name, Modifiers: test.mods, State: key.Press}
		got, found := shortcutFor(event)
		if found != test.found || found && got.Action != test.want {
			t.Errorf("shortcutFor(%q, %v) = (%v, %v), want (%v, %v)", test.name, test.mods, got.Action, found, test.want, test.found)
		}
		if found && got.Action == shortcutDestination && env.Destinations[got.Index].Page != test.page {
			t.Errorf("Ctrl %s goes to %s, want %s", test.name, env.Destinations[got.Index].Page, test.page)
		}
	}
	if _, found := shortcutFor(key.Event{Name: "K", Modifiers: key.ModShortcut, State: key.Release}); found {
		t.Error("key release matched a shortcut")
	}
}

// A launch with --select lands in the resource's section with it open; one
// with only --page lands on that page.
func TestRouteOpensTheSectionOfTheSelection(t *testing.T) {
	s := &shell{}
	s.nav.Page = store.PageHome
	s.route("container:web", store.PageContainers)
	if s.nav.Page != store.PageContainers || s.nav.Selected != "container:web" {
		t.Fatalf("route(--select container:web) = %s, %q", s.nav.Page, s.nav.Selected)
	}
	s.route("", store.PageActivity)
	if s.nav.Page != store.PageActivity || s.nav.Selected != "" {
		t.Fatalf("route(--page activity) = %s, %q", s.nav.Page, s.nav.Selected)
	}
	s.route("", store.PageContainers)
	if s.nav.Selected != "" {
		t.Fatalf("Containers opened %q in place of its list", s.nav.Selected)
	}
	for _, want := range []struct {
		page     store.Page
		selected model.ID
	}{{store.PageActivity, ""}, {store.PageContainers, "container:web"}, {store.PageHome, ""}} {
		if !s.nav.Return() || s.nav.Page != want.page || s.nav.Selected != want.selected {
			t.Fatalf("Return went to %s, %q, want %s, %q", s.nav.Page, s.nav.Selected, want.page, want.selected)
		}
	}
	if s.nav.Return() {
		t.Fatal("Return went back past the start")
	}
}

// On a Ryoku desktop the window wears the desktop's design and colours and
// ignores the app's own dark or light choice; elsewhere that choice decides.
func TestAppearanceFollowsTheDesktopOnlyOnRyoku(t *testing.T) {
	desktop := palette.ReadDesktop(palette.WithEnv(false), palette.WithDirs(t.TempDir(), t.TempDir(), ""))
	desktop.Design = design.Material
	s := &shell{desktop: desktop, shaper: theme.NewShaper(nil)}
	snapshot := &store.Snapshot{}
	snapshot.Settings.Appearance.Mode = "light"
	snapshot.Settings.Appearance.Density = "compact"

	s.applySettings(snapshot)
	if s.theme.Design != design.Lithic || s.theme.R.Dark {
		t.Fatalf("off Ryoku: design %v dark %v, want Lithic light", s.theme.Design, s.theme.R.Dark)
	}
	if s.theme.Density != theme.Compact {
		t.Fatal("density was not applied")
	}

	snapshot.Host.Ryoku = true
	s.applySettings(snapshot)
	if s.theme.Design != design.Material || s.theme.R.Dark != desktop.Roles.Dark {
		t.Fatalf("on Ryoku: design %v dark %v, want the desktop's", s.theme.Design, s.theme.R.Dark)
	}
	if s.theme.Density != theme.Compact {
		t.Fatal("density did not survive the desktop's theme")
	}
}

// A menu never opens with an item under the pointer: the same click again
// would run it.
func TestMenuKeepsClearOfThePointer(t *testing.T) {
	room := image.Pt(1500, 860)
	for _, p := range []image.Point{{100, 100}, {700, 600}, {1400, 800}} {
		at, left := menuAt(p, room, 360, 500, 8)
		menu := image.Rect(at.X, at.Y+1, at.X+360, at.Y+500)
		if left {
			menu = image.Rect(at.X-360, at.Y, at.X, at.Y+500)
		}
		if p.In(menu) || !menu.In(image.Rectangle{Max: room.Add(image.Pt(0, 1))}) {
			t.Errorf("a menu for %v lies at %v", p, menu)
		}
	}
}

// measureGtx is room to lay text out in, without a window.
func measureGtx(size image.Point) layout.Context {
	return layout.Context{
		Ops:         new(op.Ops),
		Constraints: layout.Exact(size),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
}

// A whole word of a rail label must stand inside the room the library gives it:
// a tile is the rail less two pads, and its label that less two more.
func TestRailWidthHoldsWholeWords(t *testing.T) {
	old := env.Destinations[5]
	t.Cleanup(func() { env.Destinations[5] = old })
	for _, style := range []design.Style{design.Lithic, design.Material, design.Adwaita, design.Fluent} {
		e := &env.Env{Th: newTestWindow(t, style, palette.Dark, 1280, 800).shell.theme}
		gtx := measureGtx(image.Pt(1280, 800))
		for _, word := range []string{"Configurações", "Einstellungen", "Impostazioni", "Contenedores", "Контейнеры", "Виртуальные"} {
			env.Destinations[5].Label = word
			wide, room := common.TextWidth(gtx, e.Th, e.Th.T.Caption, word), railWidth(gtx, e)-4*gtx.Dp(e.Th.Sp.S1)
			if wide > room {
				t.Errorf("%v: %q is %d wide and the rail leaves %d", style, word, wide, room)
			}
		}
	}
}

// English needs nothing beyond the style's own rail width.
func TestRailWidthKeepsTheTokenInEnglish(t *testing.T) {
	e := &env.Env{Th: newTestWindow(t, design.Lithic, palette.Dark, 1280, 800).shell.theme}
	gtx := measureGtx(image.Pt(1280, 800))
	if want, got := gtx.Dp(unit.Dp(e.Th.Spec().Size.RailExpanded)), railWidth(gtx, e); got != want {
		t.Errorf("railWidth() = %d, want the token's %d", got, want)
	}
}

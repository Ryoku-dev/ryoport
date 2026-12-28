package fleet

import (
	"fmt"
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/i18n"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

func homeFixture() *env.Env {
	at := time.Unix(1_700_000_000, 0)
	snapshot := &store.Snapshot{
		Rev: 1,
		Resources: []model.Resource{
			{ID: "container:web", Kind: model.KindContainer, Name: "web", State: model.StateRunning, Group: "shop"},
			{ID: "machine:debian", Kind: model.KindMachine, Name: "debian", State: model.StateRunning, Pinned: true},
			{ID: "machine:arch", Kind: model.KindMachine, Name: "arch", State: model.StateStopped},
			{ID: "server:mika", Kind: model.KindServer, Name: "mika", State: model.StateNeedsAuth},
			{ID: "server:dune", Kind: model.KindServer, Name: "dune", State: model.StateOffline},
			{ID: "server:ally", Kind: model.KindServer, Name: "ally", State: model.StateOnline},
		},
		Alerts: []model.Alert{{ID: "kvm-unavailable", Severity: model.SeverityWarn, Title: "KVM is unavailable", Fix: model.FixEnableKVM}},
		Events: []model.Event{{Text: "Started debian", Target: "machine:debian", At: at, Level: model.EventOK}},
	}
	th := theme.New(palette.FromPalette(palette.Load(palette.Dark), palette.Look{}))
	return &env.Env{Th: th, Snap: snapshot, Nav: &env.Nav{Page: store.PageHome}, Now: at.Add(time.Minute), Visible: true}
}

func homeGtx(router *input.Router, e *env.Env, ops *op.Ops, width, height int) layout.Context {
	return layout.Context{
		Ops: ops, Constraints: layout.Exact(image.Pt(width, height)),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: e.Now, Source: router.Source(),
	}
}

func homeFrame(router *input.Router, home *Home, e *env.Env, width, height int) []input.SemanticDesc {
	var ops op.Ops
	e.Frame++
	e.Now = e.Now.Add(2 * time.Second)
	home.Layout(homeGtx(router, e, &ops, width, height), e)
	router.Frame(&ops)
	var found []input.SemanticDesc
	for _, node := range router.AppendSemantics(nil) {
		if node.Desc.Class == semantic.Button && !node.Desc.Bounds.Empty() {
			found = append(found, node.Desc)
		}
	}
	return found
}

func TestHomeListsAllThatNeedsYouAndOpensARow(t *testing.T) {
	for _, width := range []int{480, 900, 1400} {
		e := homeFixture()
		if needs := Attention(e); len(needs) != 3 {
			t.Fatalf("%d things need you, want the engine, mika and dune", len(needs))
		}
		home, router := NewHome(), new(input.Router)
		homeFrame(router, home, e, width, 1600)
		var at image.Point
		for _, button := range homeFrame(router, home, e, width, 1600) {
			if button.Bounds.Min.X < 0 || button.Bounds.Max.X > width {
				t.Errorf("%d dp: %q at %v leaves the window", width, button.Label, button.Bounds)
			}
			if button.Label == "web, Running" {
				at = button.Bounds.Min.Add(image.Pt(60, 10))
			}
		}
		if at == (image.Point{}) {
			t.Fatalf("%d dp: no row for web", width)
		}
		spot := f32.Pt(float32(at.X), float32(at.Y))
		router.Queue(
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: spot},
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: spot},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: spot},
		)
		homeFrame(router, home, e, width, 1600)
		if e.Nav.Page != store.PageContainers || e.Nav.Selected != "container:web" {
			t.Fatalf("%d dp: the web row went to %s with %q open", width, e.Nav.Page, e.Nav.Selected)
		}
	}
}

func TestDeckPutsWhatRunsAndWhatBrokeFirst(t *testing.T) {
	d := deckOf(homeFixture())
	if got := ids(d.machines); len(got) != 2 || got[0] != "machine:debian" {
		t.Errorf("machines = %v, want the one that runs in front", got)
	}
	if got := ids(d.servers); len(got) != 3 || got[2] != "server:ally" {
		t.Errorf("servers = %v, want those that need you before the rest", got)
	}
	if len(d.stacks) != 1 || d.stacks[0].project != "shop" {
		t.Errorf("stacks = %v", d.stacks)
	}
}

// A start card is as tall as the words it holds, however long they are: the
// page falls back to the scrolling list rather than cut a body short.
func TestStartCardsGiveRoomToTheirWords(t *testing.T) {
	const (
		key  = "Those you run with Docker or Podman show here by themselves."
		body = "Docker не работает. Он запускает приложения в контейнерах, изолированно от остальной части компьютера. Запустите его, чтобы видеть и запускать их здесь."
	)
	tests := []struct {
		width, height int
	}{
		{width: 1192, height: 790},
		{width: 870, height: 570},
		{width: 480, height: 800},
		{width: 320, height: 800},
	}
	for _, test := range tests {
		t.Run(fmt.Sprintf("%dx%d", test.width, test.height), func(t *testing.T) {
			e := homeFixture()
			e.Snap.Resources = nil
			e.Snap.Loaded = map[store.Source]bool{store.SourceMachines: true}
			e.Snap.Host.Containers = docker.Caps{Installed: true, Reachable: true}
			title := i18n.T("Containers")
			words := i18n.Table()
			words[key] = body
			t.Cleanup(func() { delete(words, key) })
			home, router := NewHome(), new(input.Router)
			home.start.asked = true // no catalogue to load here
			// the list draws only what it shows, and this card is its last
			home.start.list.Position = layout.Position{First: 3, BeforeEnd: true}
			for range 3 {
				homeFrame(router, home, e, test.width, test.height)
			}
			var card input.SemanticDesc
			for _, button := range homeFrame(router, home, e, test.width, test.height) {
				if button.Label == title {
					card = button
				}
			}
			if card.Bounds.Empty() {
				t.Fatalf("no card for %q", title)
			}
			gtx := homeGtx(router, e, new(op.Ops), test.width, test.height)
			need := wordsHigh(gtx, e.Th, card.Bounds.Dx(), title, body)
			if need > card.Bounds.Dy() {
				t.Errorf("the card is %d high and its words stand %d", card.Bounds.Dy(), need)
			}
			if wordsHigh(gtx, e.Th, card.Bounds.Dx(), title, body+" "+body) <= need {
				t.Error("a longer body is no higher, so it is cut")
			}
		})
	}
}

// The systems card is as tall as its words and its marks: a low window with a
// long title still leaves every system room for its name.
func TestStartSystemsKeepTheirNames(t *testing.T) {
	const (
		title    = "Make your first machine"
		sentence = "A computer inside this one, to try a system or keep work apart. Pick one and Ryoport downloads it and sets it up."
	)
	tests := []struct {
		width, height int
	}{
		{width: 960, height: 570},
		{width: 480, height: 800},
	}
	for _, test := range tests {
		t.Run(fmt.Sprintf("%dx%d", test.width, test.height), func(t *testing.T) {
			e := homeFixture()
			e.Snap.Resources = nil
			e.Snap.Loaded = map[store.Source]bool{store.SourceMachines: true}
			words := i18n.Table()
			words[title], words[sentence] = "Créez votre première machine",
				"Un ordinateur dans celui-ci, pour essayer un système ou isoler du travail. Choisissez-en un et Ryoport le télécharge et le configure."
			t.Cleanup(func() { delete(words, title); delete(words, sentence) })
			home, router := NewHome(), new(input.Router)
			home.start.asked = true // no catalogue to load here
			for range 3 {
				homeFrame(router, home, e, test.width, test.height)
			}
			gtx := homeGtx(router, e, new(op.Ops), test.width, test.height)
			name, low := i18n.Tf("New %s machine", "Ubuntu"), gtx.Dp(systemLow)
			var drawn int
			for _, button := range homeFrame(router, home, e, test.width, test.height) {
				if button.Label != name || !button.Bounds.In(image.Rect(0, 0, test.width, test.height)) {
					continue
				}
				drawn++
				if button.Bounds.Dy() < low {
					t.Errorf("%q is %d high, want %d", name, button.Bounds.Dy(), low)
				}
			}
			if drawn == 0 {
				t.Fatalf("%q was not drawn whole", name)
			}
		})
	}
}

func TestAlarmLineStaysWhole(t *testing.T) {
	th := theme.New(palette.FromPalette(palette.Load(palette.Dark), palette.Look{}))
	how := sentence{text: "3 von 7 erreichbar, ", alarm: "4 brauchen dich"}
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(1<<20, 1<<20)}}
	full := alarmLine(th, how)(gtx)
	gtx.Constraints.Max.X = full.Size.X * 93 / 100
	got := alarmLine(th, how)(gtx)
	style := common.FitStyle(gtx, th, th.T.Body, how.text, how.alarm)
	if whole := common.TextWidth(gtx, th, style, how.text) + common.TextWidth(gtx, th, style, how.alarm); got.Size.X != whole || whole > gtx.Constraints.Max.X {
		t.Errorf("the line is %d wide in %d, its words %d", got.Size.X, gtx.Constraints.Max.X, whole)
	}
	if got.Size.Y >= full.Size.Y {
		t.Errorf("the line is %d high, no smaller than %d", got.Size.Y, full.Size.Y)
	}
}

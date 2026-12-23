package palette

import (
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

const maxVisibleResults = 9
const resultHeight = 42

type Palette struct {
	search   kit.Search
	list     appkit.List
	scrim    kit.Click
	clicks   map[string]*appkit.Press
	selected int
	query    string
}

type entry struct {
	key      string
	label    string
	detail   string
	shortcut string
	// terms are found too, but count for less than the label.
	terms string
	icon  *widget.Icon
	run   func()

	main, grave bool
}

func New() *Palette {
	return &Palette{clicks: make(map[string]*appkit.Press)}
}

func (p *Palette) Open(gtx layout.Context) {
	p.search.Focus(gtx)
	// what was looked for last time is there to use again, or to type over
	p.search.SetCaret(p.search.Len(), 0)
}

func (p *Palette) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Nav == nil || e.Snap == nil || e.Ops == nil || !e.Nav.Palette {
		return layout.Dimensions{}
	}

	query := strings.TrimSpace(p.search.Text())
	entries := p.entries(e, query)
	items := make([]rankItem, len(entries))
	for i, item := range entries {
		items[i] = rankItem{Label: item.label, Terms: item.terms, Main: item.main, Grave: item.grave}
	}
	results := rank(query, items)
	if query != p.query {
		p.query = query
		p.selected = 0
	}
	if len(results) == 0 {
		p.selected = 0
	} else if p.selected >= len(results) {
		p.selected = len(results) - 1
	}

	p.prepareClicks(entries)
	for _, result := range results {
		item := entries[result]
		if p.clicks[item.key].Clicked(gtx) {
			p.execute(e, item)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}
	if result, run, closed := p.handleKeys(gtx, e, results); closed {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	} else if run {
		p.execute(e, entries[result])
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	for p.scrim.Clicked(gtx) {
	}

	return p.overlay(gtx, e, entries, results)
}

func (p *Palette) handleKeys(gtx layout.Context, e *env.Env, results []int) (int, bool, bool) {
	focus := &p.search.Editor
	for {
		event, ok := gtx.Event(
			key.Filter{Focus: focus, Name: key.NameUpArrow},
			key.Filter{Focus: focus, Name: key.NameDownArrow},
			key.Filter{Focus: focus, Name: key.NameReturn},
			key.Filter{Focus: focus, Name: key.NameEnter},
			key.Filter{Focus: focus, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		ke, ok := event.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameUpArrow:
			if p.selected > 0 {
				p.selected--
				p.list.ScrollTo(p.selected)
			}
		case key.NameDownArrow:
			if p.selected+1 < len(results) {
				p.selected++
				p.list.ScrollTo(p.selected)
			}
		case key.NameReturn, key.NameEnter:
			if len(results) > 0 {
				return results[p.selected], true, false
			}
		case key.NameEscape:
			e.Nav.Back()
			return 0, false, true
		}
	}
	return 0, false, false
}

func (p *Palette) overlay(gtx layout.Context, e *env.Env, entries []entry, results []int) layout.Dimensions {
	window := gtx.Constraints.Max
	margin := gtx.Dp(16)
	width := min(gtx.Dp(520), max(0, window.X-2*margin))
	padding := gtx.Dp(e.Th.Sp.S3)
	searchHeight := gtx.Dp(appkit.SearchHeight(e.Th))
	searchGap := gtx.Dp(e.Th.Sp.S2)
	rowHeight := gtx.Dp(resultHeight)
	rowGap := gtx.Dp(4)
	visible := min(len(results), maxVisibleResults)
	listHeight := gtx.Dp(68)
	if visible > 0 {
		listHeight = visible*rowHeight + max(0, visible-1)*rowGap
	}
	fixedHeight := 2*padding + searchHeight + searchGap
	maxHeight := max(0, window.Y-2*margin)
	listHeight = min(listHeight, max(0, maxHeight-fixedHeight))
	height := fixedHeight + listHeight

	overlay := op.Record(gtx.Ops)
	scrimGTX := gtx
	scrimGTX.Constraints = layout.Exact(window)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	p.scrim.Layout(scrimGTX, func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, e.Th.R.Scrim, clip.Rect{Max: window}.Op())
		return layout.Dimensions{Size: window}
	})
	pass.Pop()

	x := (window.X - width) / 2
	// it hangs from one place, so it does not jump as the results change
	y := max(margin, min(window.Y/10, window.Y-margin-height))
	offset := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	slabRect := image.Rect(0, 0, width, height)
	kit.DialogSurface(gtx, e.Th, slabRect)

	slabGTX := gtx
	slabGTX.Constraints = layout.Exact(slabRect.Size())
	layout.UniformInset(e.Th.Sp.S3).Layout(slabGTX, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				p.search.Placeholder, p.search.Hint = "Find anything, or say what to do", "Esc"
				return appkit.Search(gtx, e.Th, &p.search)
			}),
			layout.Rigid(layout.Spacer{Height: e.Th.Sp.S2}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if len(results) == 0 {
					return p.empty(gtx, e)
				}
				p.list.Clear = len(results) > maxVisibleResults
				return p.list.Layout(gtx, e.Th, len(results), func(gtx layout.Context, i int) layout.Dimensions {
					bottom := unit.Dp(0)
					if i+1 < len(results) {
						bottom = 4
					}
					item := entries[results[i]]
					return layout.Inset{Bottom: bottom}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return p.resultRow(gtx, e, item, i == p.selected)
					})
				})
			}),
		)
	})
	offset.Pop()
	op.Defer(gtx.Ops, overlay.Stop())
	return layout.Dimensions{Size: window}
}

func (p *Palette) resultRow(gtx layout.Context, e *env.Env, item entry, selected bool) layout.Dimensions {
	height := gtx.Dp(resultHeight)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	gtx.Constraints.Min.Y = height
	gtx.Constraints.Max.Y = height
	click := p.clicks[item.key]
	corner := e.Th.Spec().Corner.Row
	dims := click.Layout(gtx, e.Th, item.label, corner, selected, false, func(gtx layout.Context) layout.Dimensions {
		semantic.DescriptionOp(item.detail).Add(gtx.Ops)
		ink, quiet := e.Th.R.Fg, e.Th.R.Fg3
		if selected {
			ink, quiet = appkit.SelectionInks(e.Th)
		}

		return layout.Inset{Top: e.Th.Sp.S1, Bottom: e.Th.Sp.S1, Left: e.Th.Sp.S2, Right: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, 5)
			if item.icon != nil {
				children = append(children,
					layout.Rigid(appkit.Icon(e.Th, item.icon, 20, ink)),
					layout.Rigid(layout.Spacer{Width: 13}.Layout),
				)
			}
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0 // or one line alone stands at the top of the row
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(kit.Text(e.Th, e.Th.T.Row, ink, item.label)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if item.detail == "" {
							return layout.Dimensions{}
						}
						return kit.Text(e.Th, e.Th.T.Caption, quiet, item.detail)(gtx)
					}),
				)
			}))
			if item.shortcut != "" {
				children = append(children,
					layout.Rigid(layout.Spacer{Width: 13}.Layout),
					layout.Rigid(kit.Text(e.Th, e.Th.T.MonoSm, quiet, item.shortcut)),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
	if click.Clicked(gtx) {
		p.execute(e, item)
	}
	return dims
}

func (p *Palette) empty(gtx layout.Context, e *env.Env) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(kit.Text(e.Th, e.Th.T.Row, e.Th.R.Fg, "Nothing matches")),
			layout.Rigid(layout.Spacer{Height: 4}.Layout),
			layout.Rigid(kit.Text(e.Th, e.Th.T.Caption, e.Th.R.Fg3, "Try a name, or a word like start, clone or logs.")),
		)
	})
}

func (p *Palette) execute(e *env.Env, item entry) {
	e.Nav.Palette = false
	if item.run != nil {
		item.run()
	}
}

func (p *Palette) prepareClicks(entries []entry) {
	for _, item := range entries {
		if p.clicks[item.key] == nil {
			p.clicks[item.key] = new(appkit.Press)
		}
	}
	if len(p.clicks) <= len(entries)+32 {
		return
	}
	for key := range p.clicks {
		found := false
		for _, item := range entries {
			if item.key == key {
				found = true
				break
			}
		}
		if !found {
			delete(p.clicks, key)
		}
	}
}

// entries are what the palette can find. Without a query that is where to go
// and what can be done here; with one it is every act on everything.
func (p *Palette) entries(e *env.Env, query string) []entry {
	var out []entry
	here := e.Nav.Selected
	if here == "" {
		here = e.Nav.Cursor
	}
	if here != "" && query == "" {
		out = append(out, actEntries(e, here, here.Key(), "")...)
	}
	add := func(id model.ID, name, detail, terms string, icon *widget.Icon) {
		out = append(out, entry{key: "resource:" + string(id), label: name, detail: detail, terms: terms, icon: icon, run: func() { e.Nav.Select(id) }})
		if query != "" {
			out = append(out, actEntries(e, id, name, terms)...)
		}
	}
	projects := make(map[string]int)
	for _, r := range e.Snap.Resources {
		detail := kindLabel(r.Kind)
		if r.Detail != "" {
			detail += ", " + r.Detail
		}
		add(r.ID, r.Name, detail, strings.Join(append([]string{detail, r.Group, known(e, r)}, r.Tags...), " "), common.KindIcon(r.Kind))
		if r.Kind == model.KindContainer && r.Group != "" {
			projects[r.Group]++
		}
	}
	for _, name := range slices.Sorted(maps.Keys(projects)) {
		add(model.NewID(model.KindProject, name), name, "Compose project, "+strconv.Itoa(projects[name])+" containers", "compose project stack", icons.Hub)
	}
	for _, alias := range slices.Sorted(maps.Keys(e.Snap.Servers)) {
		server := e.Snap.Servers[alias]
		for _, app := range server.Host.Apps {
			out = append(out, entry{key: "app:" + app.URL, label: "Open " + app.Name, detail: app.URL + ", on " + server.Alias, terms: "web page site browser " + server.Alias, icon: icons.OpenInNew, run: func() { e.Ops.OpenURL(app.URL) }})
		}
	}
	for _, act := range acts.New(e, "") {
		out = append(out, entry{key: "new:" + act.ID, label: act.Label, terms: "create make vm virtual", icon: act.Icon, run: act.Run})
	}
	for _, kind := range []struct {
		kind model.Kind
		what string
	}{{model.KindMachine, "machines"}, {model.KindContainer, "containers"}} {
		if act, ok := acts.StopAll(e, kind.kind); ok && query != "" {
			out = append(out, entry{key: "stop-all:" + string(kind.kind), label: act.Label + " all running " + kind.what, terms: "stop shut down everything", icon: act.Icon, run: act.Run, main: true})
		}
	}
	for _, d := range env.Destinations {
		if env.Offers(d.Page, e.Snap) {
			out = append(out, entry{key: "page:" + string(d.Page), label: "Go to " + d.Label, detail: d.Detail, shortcut: d.Shortcut, terms: d.Detail, icon: d.Icon, run: func() { e.Nav.Go(d.Page) }})
		}
	}
	return append(out,
		entry{key: "action:refresh", label: "Check everything again", detail: "Machines, servers, consoles and containers", shortcut: "Ctrl R", terms: "refresh reload", icon: icons.Refresh, run: e.Ops.Refresh},
		entry{key: "action:keys", label: "Show the keys", detail: "Every key and what it does", shortcut: "?", terms: "help shortcuts keyboard", icon: icons.Description, run: func() { e.Nav.Help = true }},
		entry{key: "action:check-update", label: "Check for updates", detail: "Look for a newer Ryoport", terms: "release version", icon: icons.Update, run: e.Ops.CheckUpdate},
	)
}

// synonyms are other words for what an act does.
var synonyms = map[string]string{
	"connect": "ssh shell terminal sign in", "terminal": "ssh shell console", "stop": "stop power off", "run": "command execute",
	"open": "screen window view", "files": "sftp browse", "settings": "memory cores cpu disk resize edit", "snapshot": "backup save",
	"rollback": "rollback restore revert undo snapshot", "serial": "tty console terminal", "start-disposable": "disposable temporary throwaway sandbox live",
	"start": "boot power on run", "force": "kill power off", "clone": "copy duplicate", "seal": "reset pristine golden", "template": "golden image",
}

// known is what else a server is found by: the services on it.
func known(e *env.Env, r model.Resource) string {
	server := e.Snap.Servers[r.ID.Key()]
	if r.Kind != model.KindServer || server == nil || server.Probe == nil {
		return ""
	}
	return strings.Join(append(slices.Collect(maps.Keys(server.Probe.Services)), server.Probe.FailedNames...), " ")
}

// actEntries are the acts on one thing, named with it. One that cannot run now
// is left out: the page and its menu say why.
func actEntries(e *env.Env, id model.ID, name, terms string) []entry {
	var out []entry
	for _, act := range acts.For(e, id) {
		if !act.Off() {
			out = append(out, entry{
				key: "act:" + string(id) + ":" + act.ID, label: strings.TrimSuffix(act.Label, "…") + ": " + name,
				terms: terms + " " + synonyms[act.ID], shortcut: act.Key, icon: act.Icon, run: act.Run, main: act.Place == env.AsMain, grave: act.Danger,
			})
		}
	}
	return out
}

func kindLabel(kind model.Kind) string {
	switch kind {
	case model.KindMachine:
		return "machine"
	case model.KindPassthrough:
		return "passthrough machine"
	case model.KindServer:
		return "server"
	case model.KindConsole:
		return "console"
	case model.KindContainer:
		return "container"
	default:
		return "resource"
	}
}

package palette

import (
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
	"github.com/ryoku-dev/ryoport/ui/pages/fleet"
	"github.com/ryoku-dev/ryoport/ui/pages/server"
)

const (
	resultHeight = 44
	resultGap    = 4
	// beside a list that narrows, only the best few show, so the list does too
	resultsBeside = 5
	// eventsMost is how many past events are among the results.
	eventsMost = 3
)

type Palette struct {
	search   kit.Search
	list     appkit.List
	clicks   map[string]*appkit.Press
	selected int
	query    string
	// opened is set until something is typed after the bar opened.
	opened bool
	// High is how tall the bar wants to be, in pixels.
	High int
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

	main, grave, here, thing, page, past, kept bool
}

func New() *Palette {
	return &Palette{clicks: make(map[string]*appkit.Press)}
}

// Open starts with what the list on screen is narrowed to, to change or to
// type over.
func (p *Palette) Open(gtx layout.Context, e *env.Env) {
	p.search.SetText(e.Nav.Typing)
	p.search.Focus(gtx)
	p.search.SetCaret(p.search.Len(), 0)
	p.query, p.opened = strings.TrimSpace(e.Nav.Typing), true
	p.selected, p.list.Position = 0, layout.Position{}
}

func (p *Palette) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Nav == nil || e.Snap == nil || e.Ops == nil || !e.Nav.Palette {
		return layout.Dimensions{}
	}

	if p.opened && p.search.Text() != e.Nav.Typing {
		p.opened = false
		if p.search.Text() == "/" {
			// the key that opened the bar is not what they look for
			p.search.SetText(e.Nav.Typing)
			p.search.SetCaret(p.search.Len(), 0)
		}
	}
	query := strings.TrimSpace(p.search.Text())
	entries := p.entries(e, query)
	items := make([]rankItem, len(entries))
	for i, item := range entries {
		items[i] = rankItem{Label: item.label, Terms: item.terms, Main: item.main, Grave: item.grave, Here: item.here, Thing: item.thing, Page: item.page, Past: item.past, Kept: item.kept}
	}
	past := 0
	results := slices.DeleteFunc(rank(query, items), func(i int) bool {
		if entries[i].past {
			past++
		}
		return entries[i].past && past > eventsMost
	})
	if e.Nav.Typing != query || query != p.query {
		// the page was drawn before the bar
		gtx.Execute(op.InvalidateCmd{})
	}
	e.Nav.Typing = query
	if query != p.query {
		p.query = query
		p.selected = 0
		p.list.Position = layout.Position{}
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
	return p.lines(gtx, e, entries, results)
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
			key.Filter{Focus: focus, Name: key.NameTab},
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
			gtx.Execute(op.InvalidateCmd{})
			return 0, false, true
		case key.NameTab:
			// on to the list, which keeps to what was typed
			if e.Nav.Found.All > 0 {
				e.Nav.Palette = false
				if len(e.Nav.Rows) > 0 {
					e.Nav.Cursor = e.Nav.Rows[0]
				}
				gtx.Execute(key.FocusCmd{})
				gtx.Execute(op.InvalidateCmd{})
				return 0, false, true
			}
		}
	}
	return 0, false, false
}

// lines lays out the field, where the bar was, and over it what it finds.
func (p *Palette) lines(gtx layout.Context, e *env.Env, entries []entry, results []int) layout.Dimensions {
	th, found := e.Th, e.Nav.Found
	field := appkit.SearchHeight(th)
	under := max(0, BarHeight-field) / 2
	shown := len(results)
	if found.All > 0 {
		shown = min(shown, resultsBeside)
	}
	rows := unit.Dp(max(2, shown)*(resultHeight+resultGap) - resultGap)
	p.High = gtx.Dp(th.Sp.S3 + rows + th.Sp.S2 + field + under)
	line := gtx.Dp(captionHigh)
	if found.All > 0 {
		p.High += line
	}
	return layout.Inset{Top: th.Sp.S3, Bottom: under, Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if len(results) == 0 {
					return p.empty(gtx, e)
				}
				p.list.Clear = true
				return p.list.Layout(gtx, th, len(results), func(gtx layout.Context, i int) layout.Dimensions {
					bottom := unit.Dp(0)
					if i+1 < len(results) {
						bottom = resultGap
					}
					item := entries[results[i]]
					return layout.Inset{Bottom: bottom}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return p.resultRow(gtx, e, item, i == p.selected)
					})
				})
			}),
			layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if found.All == 0 {
					return layout.Dimensions{}
				}
				gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, line))
				return p.layoutFound(gtx, e, found)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				p.search.Placeholder, p.search.Hint = i18n.T("Find anything, or say what to do"), "Esc"
				return appkit.Search(gtx, th, &p.search)
			}),
		)
	})
}

// BarHeight is how tall the bar is while it rests.
const (
	BarHeight   = unit.Dp(48)
	captionHigh = unit.Dp(24)
)

// layoutFound says what the words do to the list on screen, and which keys
// keep that or undo it.
func (p *Palette) layoutFound(gtx layout.Context, e *env.Env, found env.Found) layout.Dimensions {
	th, says, keys := e.Th, i18n.Tf("Type to narrow %s, and to find anything else", found.What), i18n.T("Esc closes")
	switch {
	case p.query != "" && found.Shown == 0:
		says, keys = i18n.Tf("Not found in %s, so the list stays whole", found.What), i18n.T("Esc closes")
	case p.query != "":
		says, keys = i18n.Tf("The list shows %s of %s", strconv.Itoa(found.Shown), strconv.Itoa(found.All)), i18n.T("Tab keeps it, Esc clears")
	}
	return layout.Inset{Left: th.Sp.S1, Right: th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Flex{Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
			layout.Flexed(1, kit.Text(th, th.T.Caption, th.R.Fg2, says)),
			layout.Rigid(kit.Text(th, th.T.Caption, th.R.Fg3, keys)),
		)
	})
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
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = 0
						return kit.Text(e.Th, e.Th.T.MonoSm, quiet, item.shortcut)(gtx)
					}),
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
			layout.Rigid(kit.Text(e.Th, e.Th.T.Row, e.Th.R.Fg, i18n.T("Nothing matches"))),
			layout.Rigid(layout.Spacer{Height: 4}.Layout),
			layout.Rigid(kit.Text(e.Th, e.Th.T.Caption, e.Th.R.Fg3, i18n.T("Try a name, or a word like start, clone or logs."))),
		)
	})
}

func (p *Palette) execute(e *env.Env, item entry) {
	// the words led here and are done with
	e.Nav.Palette, e.Nav.Typing = false, ""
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
		out = append(out, actEntries(e, here, e.Snap.NameOf(here), "")...)
	}
	elsewhere := hostedNames(e)
	add := func(id model.ID, name, detail, terms string, icon *widget.Icon) {
		out = append(out, entry{key: "resource:" + string(id), label: name, detail: detail, terms: terms, icon: icon, thing: true, page: e.Nav.Page.Lists(id.Kind()), run: func() { e.Nav.Select(id) }})
		if query != "" {
			whose := name
			if kind := id.Kind(); elsewhere[name] && (kind == model.KindMachine || kind == model.KindContainer) {
				whose = i18n.Tf("%s on this computer", whose)
			}
			if id.Kind().Hosted() {
				whose = e.Snap.NameOf(id)
			}
			own := actEntries(e, id, whose, terms)
			for i := range own {
				own[i].here = id == here
			}
			out = append(out, own...)
		}
	}
	projects := make(map[string]int)
	for _, r := range e.Snap.Resources {
		what := kindLabel(r.Kind)
		switch {
		case r.Host != "":
			what += i18n.Tf(" on %s", r.Host)
		case r.Group != "" && r.Kind == model.KindContainer:
			what += i18n.Tf(" in %s", r.Group)
		}
		state, _ := common.StateWords(e, r)
		detail := recase(what, unicode.ToUpper) + ", " + recase(state, unicode.ToLower)
		add(r.ID, r.Name, detail, strings.Join(append([]string{what, r.Detail, r.Group, known(e, r)}, r.Tags...), " "), common.KindIcon(r.Kind))
		if r.Kind == model.KindContainer && r.Group != "" {
			projects[r.Group]++
		}
	}
	for _, name := range slices.Sorted(maps.Keys(projects)) {
		add(model.NewID(model.KindProject, name), name, i18n.Tf("Compose project, %d containers", projects[name]), i18n.T("compose project stack"), icons.Hub)
	}
	for _, alias := range slices.Sorted(maps.Keys(e.Snap.Servers)) {
		server := e.Snap.Servers[alias]
		for _, app := range server.Host.Apps {
			out = append(out, entry{key: "app:" + app.URL, label: i18n.Tf("Open %s", app.Name), detail: i18n.Tf("%s, on %s", app.URL, server.Alias), terms: "web page site browser " + server.Alias, icon: icons.OpenInNew, run: func() { e.Ops.OpenURL(app.URL) }})
		}
	}
	if query != "" {
		out = append(out, remoteEntries(e)...)
		for _, set := range server.Sets(e.Snap) {
			out = append(out, entry{key: "run:" + set.Name, label: i18n.Tf("Run a command: %s", set.Name), detail: strings.Join(set.Aliases, ", "), terms: "command execute group every " + set.Name, icon: icons.Terminal, run: func() {
				e.Nav.Open(env.Draft{Kind: env.DraftRun, Targets: strings.Join(set.Aliases, " ")})
			}})
		}
	}
	if len([]rune(query)) > 1 {
		out = append(out, keptEntries(e)...)
		out = append(out, pastEntries(e)...)
	}
	for _, act := range acts.New(e, "") {
		out = append(out, entry{key: "new:" + act.ID, label: act.Label, terms: "create make vm virtual", icon: act.Icon, run: act.Run})
	}
	for _, kind := range []struct {
		kind model.Kind
		what string
	}{{model.KindMachine, i18n.T("Stop all running machines")}, {model.KindContainer, i18n.T("Stop all running containers")}} {
		if act, ok := acts.StopAll(e, kind.kind); ok && query != "" {
			out = append(out, entry{key: "stop-all:" + string(kind.kind), label: kind.what, terms: "stop shut down everything", icon: act.Icon, run: act.Run, main: true})
		}
	}
	for _, d := range env.Destinations {
		if env.Offers(d.Page, e.Snap) {
			out = append(out, entry{key: "page:" + string(d.Page), label: i18n.Tf("Go to %s", d.Label), detail: d.Detail, shortcut: d.Shortcut, terms: d.Detail, icon: d.Icon, run: func() { e.Nav.Go(d.Page) }})
		}
	}
	return append(out,
		entry{key: "action:refresh", label: i18n.T("Check everything again"), detail: i18n.T("Machines, servers, consoles and containers"), shortcut: "Ctrl R", terms: "refresh reload", icon: icons.Refresh, run: e.Ops.Refresh},
		entry{key: "action:keys", label: i18n.T("Show the keys"), detail: i18n.T("Every key and what it does"), shortcut: "?", terms: "help shortcuts keyboard", icon: icons.Description, run: func() { e.Nav.Help = true }},
		entry{key: "action:check-update", label: i18n.T("Check for updates"), detail: i18n.T("Look for a newer Ryoport"), terms: "release version", icon: icons.Update, run: e.Ops.CheckUpdate},
	)
}

// keptEntries are the engine's images, volumes and networks. Each leads to its
// own line in the list of them.
func keptEntries(e *env.Env) []entry {
	kept := e.Snap.Storage
	if e.Snap.Host.Containers.Reachable && kept.At.IsZero() && kept.Error == "" && !kept.Loading {
		e.Ops.RefreshStorage()
	}
	var out []entry
	for _, shelf := range fleet.Kept(e.Snap) {
		for _, name := range shelf.Names {
			here := e.Nav.Page == store.PageContainers && e.Nav.Tab(env.EngineTab) == shelf.Tab
			out = append(out, entry{key: "kept:" + shelf.Tab + ":" + name, label: name, detail: shelf.What, terms: shelf.What + " " + shelf.Tab, icon: icons.HardDrive, thing: here, page: here, kept: true, run: func() {
				e.Nav.Narrow(store.PageContainers, name)
				e.Nav.SetTab(env.EngineTab, shelf.Tab)
			}})
		}
	}
	return out
}

// pastEntries are what happened, the newest first and each once.
func pastEntries(e *env.Env) []entry {
	var out []entry
	events := slices.Clone(e.Snap.Events)
	slices.SortStableFunc(events, func(a, b model.Event) int { return b.At.Compare(a.At) })
	seen := make(map[string]bool)
	for _, event := range events {
		if seen[event.Text] {
			continue
		}
		seen[event.Text] = true
		out = append(out, entry{key: "past:" + event.Text, label: event.Text, detail: i18n.Tf("Happened %s", format.Ago(event.At, e.Now)), terms: "history activity event " + event.Detail, icon: icons.History, past: true, run: func() {
			e.Nav.Narrow(store.PageActivity, event.Text)
		}})
	}
	return out
}

// remoteEntries are the acts on what the servers run: their services, those
// that failed first, their containers and their machines.
func remoteEntries(e *env.Env) []entry {
	var out []entry
	for _, alias := range slices.Sorted(maps.Keys(e.Snap.Servers)) {
		s := e.Snap.Servers[alias]
		if s.Probe == nil || !s.Probe.OK {
			continue
		}
		add := func(kind, name, detail string, act env.Act, main bool) {
			out = append(out, entry{key: "on:" + alias + ":" + kind + ":" + name + ":" + act.ID, label: i18n.Tf("%s: %s on %s", act.Label, name, alias), detail: detail, terms: kind + " " + synonyms[act.ID], icon: act.Icon, run: act.Run, main: main})
		}
		units := slices.Clone(s.Probe.FailedNames)
		for _, unit := range slices.Sorted(maps.Keys(s.Probe.Services)) {
			if !slices.Contains(units, unit) && !slices.Contains(units, unit+".service") {
				units = append(units, unit)
			}
		}
		for i, unit := range units {
			failed, detail := i < len(s.Probe.FailedNames), i18n.T("Service")
			if failed {
				detail = i18n.T("Failed service")
			}
			add(i18n.T("service unit systemd"), unit, detail, env.Act{ID: "restart", Label: i18n.T("Restart"), Icon: icons.RestartAlt, Run: func() { server.RestartUnit(e, s, unit) }}, failed)
			add(i18n.T("service unit systemd"), unit, detail, env.Act{ID: "logs", Label: i18n.T("Logs"), Icon: icons.Description, Run: func() { server.UnitLog(e, s, unit) }}, failed)
		}
	}
	return out
}

// hostedNames are the names of what the servers run.
func hostedNames(e *env.Env) map[string]bool {
	names := make(map[string]bool)
	for _, r := range e.Snap.Resources {
		if r.Host != "" {
			names[r.Name] = true
		}
	}
	return names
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
	words := append(slices.Collect(maps.Keys(server.Probe.Services)), server.Probe.FailedNames...)
	for _, guest := range server.Probe.Guests {
		words = append(words, guest.Name)
	}
	return strings.Join(words, " ")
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
	case model.KindMachine, model.KindHostedMachine:
		return i18n.T("machine")
	case model.KindPassthrough:
		return i18n.T("passthrough machine")
	case model.KindServer:
		return i18n.T("server")
	case model.KindConsole:
		return i18n.T("console")
	case model.KindContainer, model.KindHostedContainer:
		return i18n.T("container")
	default:
		return i18n.T("resource")
	}
}

// recase sets the first letter, in whatever alphabet it is.
func recase(s string, to func(rune) rune) string {
	first, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(to(first)) + s[size:]
}

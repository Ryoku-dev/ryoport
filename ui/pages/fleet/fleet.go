// Package fleet is a section's list pane: its title and sentence, a search
// scoped to the section, and its resources in groups.
package fleet

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type entryKind uint8

const (
	entryHeader entryKind = iota
	entryResource
)

type listEntry struct {
	kind     entryKind
	title    string
	count    int
	resource model.Resource
}

type rowState struct {
	row    kit.Tablet
	action kit.Plaque
}

// View is one section's list pane. Each section keeps its own, so its search,
// scroll and keyboard place survive a visit to another section.
type View struct {
	page    store.Page
	search  kit.Search
	segment kit.Segmented
	rows    appkit.RowList

	primary   kit.Plaque
	secondary kit.Plaque

	rowStates map[model.ID]*rowState
	visible   []model.Resource
	entries   []listEntry
	cursor    model.ID
	query     string
	show      serverShow
	rev       uint64
	keyTag    struct{}
}

// New makes the list pane of section page.
func New(page store.Page) *View {
	return &View{page: page, rowStates: make(map[model.ID]*rowState)}
}

func (v *View) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Th == nil || e.Snap == nil || e.Nav == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	if v.rev != e.Snap.Rev {
		for id := range v.rowStates {
			if _, ok := e.Snap.Resource(id); !ok {
				delete(v.rowStates, id)
			}
		}
		v.rev = e.Snap.Rev
	}

	v.handleEvents(gtx, e)
	focusSearch := e.Nav.Draft.Kind != env.DraftInstant && e.Nav.TakeFocusSearch()

	return layout.Inset{Top: 16, Right: e.Th.Sp.S3, Bottom: e.Th.Sp.S3, Left: e.Th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.layoutTools(gtx, e, focusSearch)
			}),
			layout.Rigid(layout.Spacer{Height: e.Th.Sp.S3}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return v.layoutRows(gtx, e)
			}),
		)
	})
}

func (v *View) handleEvents(gtx layout.Context, e *env.Env) {
	if v.primary.Clicked(gtx) {
		v.runEmpty(e, true)
	}
	if v.secondary.Clicked(gtx) {
		v.runEmpty(e, false)
	}

	for _, resource := range v.visible {
		state := v.rowStates[resource.ID]
		if state == nil {
			continue
		}
		action := state.action.Clicked(gtx)
		clicked := state.row.Clicked(gtx)
		double := state.row.DoubleClicked(gtx)
		if action {
			v.activate(e, resource)
			continue
		}
		if clicked {
			v.cursor = resource.ID
			gtx.Execute(key.FocusCmd{Tag: &v.keyTag})
			e.Nav.Select(resource.ID)
		}
		if double {
			v.activate(e, resource)
		}
	}
	v.handleKeys(gtx, e)
}

// joins says whether the entries above and below entry i are resources: a header starts a
// new run.
func joins(entries []listEntry, i int) (above, below bool) {
	above = i > 0 && entries[i-1].kind == entryResource
	below = i+1 < len(entries) && entries[i+1].kind == entryResource
	return above, below
}

// runEmpty runs one of the empty section's two offers.
func (v *View) runEmpty(e *env.Env, primary bool) {
	switch v.page {
	case store.PageMachines:
		if primary {
			e.Nav.Go(store.PageCreate)
			if e.Ops != nil {
				e.Ops.LoadCatalog(false)
			}
			return
		}
		e.Nav.Open(env.Draft{Kind: env.DraftImport})
	case store.PageServers:
		if primary {
			e.Nav.Open(env.Draft{Kind: env.DraftServer})
			return
		}
		e.Nav.Open(env.Draft{Kind: env.DraftConsole})
	}
}

func (v *View) handleKeys(gtx layout.Context, e *env.Env) {
	filters := []key.Filter{
		{Focus: &v.keyTag, Name: key.NameUpArrow},
		{Focus: &v.keyTag, Name: key.NameDownArrow},
		{Focus: &v.keyTag, Name: key.NameReturn, Optional: key.ModCtrl | key.ModCommand},
		{Focus: &v.keyTag, Name: key.NameEnter, Optional: key.ModCtrl | key.ModCommand},
		{Focus: &v.keyTag, Name: key.Name("/")},
	}
	for {
		event, ok := gtx.Event(filters[0], filters[1], filters[2], filters[3], filters[4])
		if !ok {
			return
		}
		pressed, ok := event.(key.Event)
		if !ok || pressed.State != key.Press {
			continue
		}
		switch pressed.Name {
		case key.NameUpArrow:
			v.cursor = moveSelection(v.visible, v.cursor, -1)
			v.revealCursor()
		case key.NameDownArrow:
			v.cursor = moveSelection(v.visible, v.cursor, 1)
			v.revealCursor()
		case key.NameReturn, key.NameEnter:
			id := v.cursor
			if id == "" {
				id = moveSelection(v.visible, e.Nav.Selected, 0)
				v.cursor = id
			}
			resource, found := resourceByID(v.visible, id)
			if !found {
				continue
			}
			if pressed.Modifiers.Contain(key.ModCtrl) || pressed.Modifiers.Contain(key.ModCommand) {
				e.Nav.Select(resource.ID)
			} else {
				v.activate(e, resource)
			}
		case key.Name("/"):
			e.Nav.FocusSearch()
		}
	}
}

func (v *View) revealCursor() {
	index := -1
	for i, entry := range v.entries {
		if entry.kind == entryResource && entry.resource.ID == v.cursor {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	position := &v.rows.Position
	if index < position.First {
		position.First = index
		position.Offset = 0
		return
	}
	if position.Count > 0 && index >= position.First+position.Count {
		position.First = max(0, index-position.Count+1)
		position.Offset = 0
	}
}

func (v *View) activate(e *env.Env, resource model.Resource) {
	if resource.Primary == model.VerbSetPass || resource.Kind == model.KindServer && resource.State == model.StateNeedsAuth {
		v.cursor = resource.ID
		e.Nav.AskPassword(resource.ID)
		return
	}
	if e.Ops != nil {
		e.Ops.Primary(resource.ID)
	}
}

func (v *View) layoutTools(gtx layout.Context, e *env.Env, focusSearch bool) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.Text(e.Th, e.Th.T.Section, e.Th.R.Fg, sectionTitle(v.page))),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S1}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.layoutSentence(gtx, e)
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S3}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if focusSearch {
				v.search.Focus(gtx)
			}
			v.search.Placeholder, v.search.Hint = searchPlaceholder(v.page), "/"
			dims := appkit.Search(gtx, e.Th, &v.search)
			v.query = v.search.Text()
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if v.page != store.PageServers || !hasServersAndConsoles(e.Snap.Resources) {
				v.show = showAll
				return layout.Dimensions{}
			}
			return layout.Inset{Top: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				v.segment.Labels, v.segment.Selected = serverShowLabels[:], int(v.show)
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				dims := v.segment.Layout(gtx, e.Th)
				// the library sets the choice during Layout, so it is read
				// right after, or the list would follow a frame late
				if index, ok := v.segment.Changed(); ok {
					v.show = serverShow(index)
				}
				return dims
			})
		}),
	)
}

func (v *View) layoutSentence(gtx layout.Context, e *env.Env) layout.Dimensions {
	spans, attention := sectionSentence(v.page, e.Snap)
	children := make([]layout.FlexChild, 0, len(spans))
	for i, span := range spans {
		ink := e.Th.R.Fg2
		if i == attention {
			ink = e.Th.R.Amber
		}
		text := span.Text
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: e.Th.T.Label, Color: ink, MaxLines: 1}.Layout(gtx, e.Th, text)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
}

func (v *View) layoutRows(gtx layout.Context, e *env.Env) layout.Dimensions {
	event.Op(gtx.Ops, &v.keyTag)
	v.visible = v.visible[:0]
	v.entries = v.entries[:0]
	// an engine that does not answer lists nothing: say why, as the pane does
	if v.page == store.PageContainers && !e.Snap.Host.Containers.Reachable {
		return v.layoutEmpty(gtx, e)
	}
	if !e.Snap.Loaded[sectionSource(v.page)] {
		return kit.Skeleton{Active: true, Rows: 6}.Layout(gtx, e.Th)
	}
	if sectionCount(v.page, e.Snap.Resources) == 0 {
		return v.layoutEmpty(gtx, e)
	}

	filtered := filterResources(e.Snap.Resources, v.page, v.show, v.query)
	if len(filtered) == 0 {
		return kit.Empty{Icon: icons.Search, Title: "No matches", Body: "Try another search."}.Layout(gtx, e.Th)
	}

	groups := groupResources(filtered)
	if v.page == store.PageContainers {
		groups = groupByProject(filtered)
	}
	for _, group := range groups {
		v.entries = append(v.entries, listEntry{kind: entryHeader, title: group.Title, count: len(group.Resources)})
		for _, resource := range group.Resources {
			v.visible = append(v.visible, resource)
			v.entries = append(v.entries, listEntry{kind: entryResource, resource: resource})
			if v.rowStates[resource.ID] == nil {
				v.rowStates[resource.ID] = &rowState{}
			}
		}
	}

	// a group's rows are one run: in Material they meet as segments, 2 apart
	v.rows.Grouped = true
	for i, entry := range v.entries {
		if entry.kind == entryResource {
			row := &v.rowStates[entry.resource.ID].row
			row.JoinsAbove, row.JoinsBelow = joins(v.entries, i)
		}
	}

	selected := -1
	for i, entry := range v.entries {
		if entry.kind == entryResource && e.Nav.Shows(entry.resource.ID) {
			selected = i
			break
		}
	}
	// row heights do not hang on the width, so the last frame says if it scrolls
	at := v.rows.Position
	v.rows.Clear = at.BeforeEnd || at.First > 0 || at.Offset > 0
	return v.rows.Layout(gtx, e.Th, len(v.entries), selected, func(gtx layout.Context, index int) layout.Dimensions {
		return v.layoutEntry(gtx, e, v.entries[index])
	})
}

func (v *View) layoutEmpty(gtx layout.Context, e *env.Env) layout.Dimensions {
	v.primary.Small, v.secondary.Small = true, true
	switch v.page {
	case store.PageServers:
		v.primary.Kind, v.primary.Icon, v.primary.Label = kit.PlaqueGold, icons.Dns, "Add a server"
		v.secondary.Kind, v.secondary.Icon, v.secondary.Label = kit.PlaqueLine, icons.SettingsEthernet, "Add a console"
		return kit.Empty{Icon: icons.Dns, Title: "No servers yet", Body: "Add a server you reach over SSH, or a serial, Telnet, RDP or VNC console.", Actions: []*kit.Plaque{&v.primary, &v.secondary}}.Layout(gtx, e.Th)
	case store.PageContainers:
		if !e.Snap.Host.Containers.Reachable {
			title, body := engineProblem(e.Snap)
			return kit.Empty{Icon: icons.DeployedCode, Title: title, Body: body}.Layout(gtx, e.Th)
		}
		return kit.Empty{Icon: icons.DeployedCode, Title: "No containers yet", Body: "Containers you run with Docker or Podman show here as soon as the engine reports them."}.Layout(gtx, e.Th)
	}
	v.primary.Kind, v.primary.Icon, v.primary.Label = kit.PlaqueGold, icons.Add, "Create a machine"
	v.secondary.Kind, v.secondary.Icon, v.secondary.Label = kit.PlaqueLine, icons.Upload, "Import an ISO"
	return kit.Empty{Icon: icons.Computer, Title: "No machines yet", Body: "Make one from the catalogue or import an ISO.", Actions: []*kit.Plaque{&v.primary, &v.secondary}}.Layout(gtx, e.Th)
}

func (v *View) layoutEntry(gtx layout.Context, e *env.Env, entry listEntry) layout.Dimensions {
	if entry.kind == entryHeader {
		return kit.GroupHeader(e.Th, entry.title, entry.count)(gtx)
	}

	resource := entry.resource
	state := v.rowStates[resource.ID]
	selected := e.Nav.Shows(resource.ID)
	focused := resource.ID == v.cursor && gtx.Focused(&v.keyTag)
	ink, factsInk := e.Th.R.Fg2, e.Th.R.Fg3
	if selected {
		ink, factsInk = appkit.SelectionInks(e.Th)
	}
	facts := resource.Detail
	claim, proof := common.StateWords(e, resource)
	progress := -1.0
	indeterminate := false
	if jobFacts, jobClaim, jobProof, jobProgress, unknown, ok := common.BecomingWords(e, resource); ok {
		facts, claim, proof = jobFacts, jobClaim, jobProof
		progress, indeterminate = jobProgress, unknown
	}
	mono := resource.Kind == model.KindServer || resource.Kind == model.KindConsole || resource.Kind == model.KindContainer
	marks := kit.ResourceMarks(resource.Disposable, resource.Instant, resource.Sealed)
	var factsWidget layout.Widget
	if len(marks) > 0 {
		factsWidget = kit.MarkedFacts(e.Th, facts, mono, marks, factsInk)
	}
	label, icon := common.PrimaryLabel(resource)
	var action *kit.Plaque
	if label != "" {
		action = &state.action
		action.Small = true
		action.Kind, action.Icon, action.Label = kit.PlaqueGold, icon, label
	}
	state.row.Listed = true
	dims := state.row.Layout(gtx, e.Th, kit.TabletContent{
		Mark:        common.Mark(e, resource, 32, ink),
		Title:       resource.Name,
		Facts:       facts,
		FactsMono:   mono,
		FactsWidget: factsWidget,
		Claim:       claim,
		Proof:       proof,
		Tone:        appkit.Tone(resource.State.Tone()),
		Progress:    progress,
		Action:      action,
	}, selected, focused)
	if indeterminate {
		v.layoutIndeterminateBlade(gtx, e, dims.Size)
	}
	return dims
}

func (v *View) layoutIndeterminateBlade(gtx layout.Context, e *env.Env, size image.Point) {
	height := max(1, gtx.Dp(2))
	segment := max(1, size.X/4)
	start := 0
	if e.Focused && !anim.Reduced() {
		phase := anim.Phase(gtx, 4*e.Th.Motion.Field)
		start = int(float32(size.X+segment)*phase) - segment
	}
	track := image.Rect(0, size.Y-height, size.X, size.Y)
	stack := clip.Rect(track).Push(gtx.Ops)
	kit.FillBlade(gtx, e.Th, image.Rect(start, track.Min.Y, start+segment, track.Max.Y), e.Th.R.Lapis)
	stack.Pop()
}

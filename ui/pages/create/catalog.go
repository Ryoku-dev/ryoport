package create

import (
	"slices"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type catalogSource int

const (
	allImages catalogSource = iota
	installMedia
	cloudImages
)

var catalogSources = []string{i18n.T("All"), i18n.T("Installers"), i18n.T("Cloud images")}

type catalogID struct {
	source catalogSource
	slug   string
}

type catalogEntry struct {
	id               catalogID
	name             string
	rank             int
	quick            bool
	release, edition string
	system           build.OS
	image            build.CloudImage
}

type Catalog struct {
	search                              kit.Search
	sources                             kit.Filters
	back                                kit.IconPlaque
	localISO, install, retry            kit.Plaque
	refresh                             kit.IconPlaque
	shelf                               catalogShelf
	setup                               catalogSetup
	source                              catalogSource
	selected                            catalogID
	cursor                              int
	query                               string
	snapshot                            *store.Snapshot
	hits                                []catalogEntry
	counts                              []int
	narrow, choosing, focus, focusSetup bool
	lastFrame                           uint64
	// picked says the reader chose the selected entry. Until then the first
	// one is selected, also when install media arrive after the cloud images.
	picked bool
	// wanted is a system to choose once it is in the catalogue.
	wanted string
}

func New() *Catalog {
	c := &Catalog{focus: true}
	c.search.Submit = true
	c.shelf.marks = make(map[catalogID]*catalogMark)
	c.setup.instant = NewInstant()
	return c
}

func (c *Catalog) Refresh(ops store.Ops) {
	ops.LoadCatalog(true)
}

// Back returns keyboard focus to the same search and highlighted result.
func (c *Catalog) Back() bool {
	if !c.choosing {
		return false
	}
	c.choosing, c.focusSetup, c.focus = false, false, true
	return true
}

func (c *Catalog) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if c.lastFrame != 0 && c.lastFrame+1 != e.Frame {
		c.setup.follow = false
		c.focus = true
	}
	c.lastFrame = e.Frame
	c.setup.followJob(e)
	if e.Nav.TakeFocusSearch() {
		c.choosing, c.focusSetup, c.focus = false, false, true
	}
	c.narrow = gtx.Constraints.Max.X < gtx.Dp(870)
	if system := e.Nav.TakeSystem(); system != "" {
		c.search.SetText("")
		c.source, c.snapshot, c.wanted = allImages, nil, system
	}
	c.updateResults(e.Snap)
	c.takeWanted(e.Snap)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.header(gtx, e) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(e.Th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions { return c.workspace(gtx, e) })
		}),
	)
}

// takeWanted chooses the system the catalogue was opened for, which may come
// some time after the page does.
func (c *Catalog) takeWanted(snap *store.Snapshot) {
	if c.wanted == "" || c.query != "" {
		c.wanted = ""
		return
	}
	at := slices.IndexFunc(c.hits, func(entry catalogEntry) bool { return entry.id == catalogID{installMedia, c.wanted} })
	if at >= 0 {
		c.cursor, c.selected, c.picked, c.choosing = at, c.hits[at].id, true, c.narrow
		c.shelf.reveal(at)
	}
	if at >= 0 || snap.Loaded[store.SourceCatalog] {
		c.wanted = ""
	}
}

func (c *Catalog) header(gtx layout.Context, e *env.Env) layout.Dimensions {
	if c.back.Clicked(gtx) && (!c.narrow || !c.Back()) {
		e.Nav.Back()
	}
	if c.localISO.Clicked(gtx) {
		e.Nav.OpenFromCatalogue(env.Draft{Kind: env.DraftImport})
	}
	c.back.Kind, c.back.Small, c.back.Icon = kit.PlaqueTonal, true, icons.ArrowBack
	c.back.Description = i18n.T("Back to machines")
	title := i18n.T("New machine")
	if c.narrow && c.choosing {
		title, c.back.Description = i18n.T("Set it up"), i18n.T("Back to catalogue")
	}
	c.localISO.Kind, c.localISO.Small = kit.PlaqueTonal, true
	c.localISO.Icon, c.localISO.Label = icons.Album, i18n.T("Import ISO")
	return common.Top(gtx, e, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.back.Layout(gtx, e.Th) }),
			layout.Rigid(kit.Text(e.Th, e.Th.T.Section, e.Th.R.Fg, title)),
		)
	}, nil, func(gtx layout.Context) layout.Dimensions { return c.localISO.Layout(gtx, e.Th) })
}

func (c *Catalog) workspace(gtx layout.Context, e *env.Env) layout.Dimensions {
	browse := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.toolbar(gtx, e) }),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return c.results(gtx, e) }),
		)
	}
	setup := func(gtx layout.Context) layout.Dimensions {
		if len(c.hits) == 0 {
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}
		entry := c.hits[c.cursor]
		if entry.id.source == cloudImages && !c.focus &&
			(gtx.Focused(&c.setup.instant.name.Editor) || gtx.Focused(&c.setup.instant.packages.Editor)) {
			c.choosing = true
		}
		dims := c.setup.Layout(gtx, e, entry, c.focusSetup)
		c.focusSetup = false
		return dims
	}
	if c.narrow {
		if c.choosing && len(c.hits) > 0 {
			return setup(gtx)
		}
		return browse(gtx)
	}
	width := min(gtx.Dp(588), max(gtx.Dp(382), gtx.Constraints.Max.X*37/100))
	return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(e.Th.Sp.S4)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Constraints.Max.X - width - gtx.Dp(e.Th.Sp.S4)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			return browse(gtx)
		}),
		layout.Flexed(1, setup),
	)
}

func (c *Catalog) toolbar(gtx layout.Context, e *env.Env) layout.Dimensions {
	if gtx.Focused(&c.search.Editor) && !c.focusSetup {
		c.choosing = false
	}
	if c.focus {
		c.search.Focus(gtx)
		c.focus = false
	}
	c.handleSearch(gtx, e)
	c.search.Placeholder, c.search.Hint = i18n.T("Search systems, versions or editions"), "/"
	search := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(356))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		dims := appkit.Search(gtx, e.Th, &c.search)
		c.updateResults(e.Snap)
		return dims
	}
	filters := func(gtx layout.Context) layout.Dimensions {
		c.sources.Labels, c.sources.Counts = catalogSources, c.counts
		c.sources.Selected = int(c.source)
		dims := c.sources.Layout(gtx, e.Th)
		if selected, changed := c.sources.Changed(); changed {
			c.filterSource(e.Snap, catalogSource(selected))
		}
		return dims
	}
	refresh := func(gtx layout.Context) layout.Dimensions {
		if c.refresh.Clicked(gtx) {
			c.Refresh(e.Ops)
		}
		c.refresh.Kind, c.refresh.Small, c.refresh.Icon = kit.PlaqueQuiet, true, icons.Refresh
		c.refresh.Description = i18n.T("Refresh the installers")
		return c.refresh.Layout(gtx, e.Th)
	}
	row := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S2)}
	spacer := layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Min} })
	if gtx.Constraints.Max.X >= gtx.Dp(790) {
		return row.Layout(gtx, layout.Rigid(search), layout.Rigid(filters), spacer, layout.Rigid(refresh))
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return row.Layout(gtx, layout.Rigid(search), spacer, layout.Rigid(refresh))
		}),
		layout.Rigid(filters),
	)
}

func (c *Catalog) results(gtx layout.Context, e *env.Env) layout.Dimensions {
	snap := e.Snap
	if c.source != cloudImages && len(snap.Catalog.OS) == 0 && len(c.hits) == 0 {
		return c.catalogStatus(gtx, e)
	}
	if len(c.hits) == 0 {
		body := i18n.T("Try a different name, version or edition.")
		c.retry.Kind, c.retry.Small, c.retry.Label = kit.PlaqueTonal, true, i18n.T("Clear search")
		if c.counts[allImages] > 0 {
			body, c.retry.Label = i18n.T("Another source has matching images."), i18n.T("Show matches")
		}
		if c.retry.Clicked(gtx) {
			if c.counts[allImages] == 0 {
				c.search.SetText("")
			}
			c.filterSource(snap, allImages)
		}
		return kit.Empty{Icon: icons.Search, Title: i18n.T("No matches"), Body: body, Actions: []*kit.Plaque{&c.retry}}.Layout(gtx, e.Th)
	}
	var children []layout.FlexChild
	if c.source != cloudImages {
		switch {
		case snap.Errors[store.SourceCatalog] != "":
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.mediaError(gtx, e) }))
		case !snap.Loaded[store.SourceCatalog]:
			children = append(children, layout.Rigid(kit.Text(e.Th, e.Th.T.Detail, e.Th.R.Fg2, i18n.T("Loading the installers…"))))
		}
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return c.layoutShelf(gtx, e)
	}))
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx, children...)
}

func (c *Catalog) mediaError(gtx layout.Context, e *env.Env) layout.Dimensions {
	c.install.Kind, c.install.Small = kit.PlaqueTonal, true
	c.install.Label = i18n.T("Retry")
	message := i18n.T("Couldn’t refresh the installers")
	if !e.Snap.Host.Engine.Quickget {
		message, c.install.Label = i18n.T("Installers need Quickget"), i18n.T("Install VM engine")
	}
	if c.install.Clicked(gtx) {
		if e.Snap.Host.Engine.Quickget {
			c.Refresh(e.Ops)
		} else {
			e.Ops.InstallEngine()
		}
	}
	return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		layout.Flexed(1, kit.Text(e.Th, e.Th.T.Detail, e.Th.R.Fg2, message)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.install.Layout(gtx, e.Th) }),
	)
}

func (c *Catalog) catalogStatus(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e.Snap.Errors[store.SourceCatalog] != "" {
		return c.mediaError(gtx, e)
	}
	return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return kit.Working{Active: e.Focused}.Layout(gtx, e.Th) }),
		layout.Rigid(kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg2, i18n.T("Loading the installers…"))),
	)
}

func (c *Catalog) filterSource(snap *store.Snapshot, source catalogSource) {
	c.source, c.snapshot, c.picked = source, nil, c.selected.slug != ""
	c.choosing, c.focusSetup, c.focus = false, false, true
	c.shelf.list.ScrollTo(0)
	c.updateResults(snap)
	c.shelf.reveal(c.cursor)
}

func (c *Catalog) updateResults(snap *store.Snapshot) {
	query := strings.TrimSpace(c.search.Text())
	if query == c.query && snap == c.snapshot {
		return
	}
	changed := query != c.query
	c.query, c.snapshot = query, snap
	c.hits, c.counts = catalogResults(snap.Catalog, c.source, query)
	c.shelf.setGroups(c.hits)
	if changed {
		c.shelf.list.ScrollTo(0)
		c.setup.follow = false
		c.picked = false
	}
	if !c.picked {
		c.selected = catalogID{}
	}
	c.cursor = slices.IndexFunc(c.hits, func(entry catalogEntry) bool { return entry.id == c.selected })
	if c.cursor < 0 && c.source != allImages && c.selected.slug != "" {
		c.cursor = slices.IndexFunc(c.hits, func(entry catalogEntry) bool { return entry.id.slug == c.selected.slug })
	}
	if c.cursor < 0 {
		c.cursor = 0
		if len(c.hits) == 0 {
			c.choosing, c.focusSetup, c.setup.follow = false, false, false
			c.selected = catalogID{}
			return
		}
	}
	if c.selected != c.hits[c.cursor].id {
		c.setup.follow = false
	}
	c.selected = c.hits[c.cursor].id
}

func (c *Catalog) choose(gtx layout.Context, index int, setup bool) {
	if c.selected != c.hits[index].id {
		c.setup.follow = false
	}
	c.cursor, c.selected, c.picked = index, c.hits[index].id, true
	c.choosing, c.focusSetup = setup, setup
	gtx.Execute(op.InvalidateCmd{})
}

func (c *Catalog) handleSearch(gtx layout.Context, e *env.Env) {
	down, along := 0, 0
	filters := []event.Filter{
		key.Filter{Focus: &c.search.Editor, Name: key.NameUpArrow},
		key.Filter{Focus: &c.search.Editor, Name: key.NameDownArrow},
	}
	// left and right are the caret's while there are words after it
	if _, caret := c.search.Selection(); caret == c.search.Len() {
		filters = append(filters, key.Filter{Focus: &c.search.Editor, Name: key.NameRightArrow})
		if c.cursor > 0 {
			filters = append(filters, key.Filter{Focus: &c.search.Editor, Name: key.NameLeftArrow})
		}
	}
	for {
		value, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if press, ok := value.(key.Event); ok && press.State == key.Press {
			switch press.Name {
			case key.NameUpArrow:
				down--
			case key.NameDownArrow:
				down++
			case key.NameLeftArrow:
				along--
			case key.NameRightArrow:
				along++
			}
		}
	}
	submit := false
	for {
		value, ok := c.search.Update(gtx)
		if !ok {
			break
		}
		if _, ok := value.(widget.SubmitEvent); ok {
			submit = true
		}
	}
	c.updateResults(e.Snap)
	if len(c.hits) == 0 || (down == 0 && along == 0 && !submit) {
		return
	}
	index := c.shelf.under(min(max(0, c.cursor+along), len(c.hits)-1), down, len(c.hits))
	c.choose(gtx, index, submit)
	c.shelf.reveal(index)
}

func stringIndex(values []string, value string) int {
	if index := slices.Index(values, value); index >= 0 {
		return index
	}
	if len(values) > 0 {
		return 0
	}
	return -1
}

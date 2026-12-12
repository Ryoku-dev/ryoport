package overview

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// Home's widths, in dp of its own pane: three columns from a 1280 dp window,
// two from an 860 dp one, one below.
const (
	homeMaxWidth   = 1560
	homeThreeWide  = 1100
	homeTwoWide    = 700
	homeSparkWidth = 150
	homeSparkFrom  = 480
)

type homeBlock uint8

const (
	blockHeader homeBlock = iota
	blockTiles
	blockPinned
	blockColumns
	blockNeeds
	blockRunning
	blockComputer
	blockRecent
)

// sectionSummary is what a section tile says: how many are up out of how
// many, the CPU they use together over time (or each server's state), and
// the first thing in it that needs you.
type sectionSummary struct {
	page    store.Page
	title   string
	icon    *widget.Icon
	total   int
	up      int
	spark   []float64
	peak    float64
	tones   []model.Tone
	problem string
}

type eventSlot struct {
	index int
	event model.Event
}

// resourceRow is a running row or a pinned tile: the button that opens the
// resource and the plaque that runs its primary action.
type resourceRow struct {
	press  pressable
	action kit.Plaque
}

// Home is the full-window dashboard: what needs you, what runs, how this
// computer is doing, and a way to every section.
type Home struct {
	list     appkit.List
	masthead kit.Masthead
	search   kit.Search
	tiles    [3]pressable
	alerts   alertRows
	running  map[model.ID]*resourceRow
	pins     map[model.ID]*resourceRow
	cpu, mem easedChart
	events   map[eventSlot]*kit.Click
	all      kit.Click

	haveRev  bool
	rev      uint64
	sections []sectionSummary
	needs    []attentionItem
	up       []model.Resource
	pinned   []model.Resource
	recent   []eventSlot
	blocks   []homeBlock
}

func NewHome() *Home {
	return &Home{
		running: make(map[model.ID]*resourceRow),
		pins:    make(map[model.ID]*resourceRow),
		events:  make(map[eventSlot]*kit.Click),
	}
}

func (h *Home) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Th == nil || e.Snap == nil || e.Nav == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	h.refresh(e.Snap)
	h.handle(gtx, e)

	return layout.Inset{Top: e.Th.Sp.S4, Bottom: e.Th.Sp.S5, Left: e.Th.Sp.S5, Right: e.Th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		width := min(gtx.Constraints.Max.X, gtx.Dp(homeMaxWidth))
		return centered(gtx, width, func(gtx layout.Context) layout.Dimensions {
			wide := gtx.Metric.PxToDp(width)
			columns := 1
			switch {
			case wide >= homeThreeWide:
				columns = 3
			case wide >= homeTwoWide:
				columns = 2
			}
			h.prepareBlocks(columns)
			return h.list.Layout(gtx, e.Th, len(h.blocks), func(gtx layout.Context, index int) layout.Dimensions {
				block := h.blocks[index]
				// the right inset keeps cards clear of the scroll rail
				return layout.Inset{Bottom: e.Th.Sp.S5, Right: e.Th.Sp.S4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return h.layoutBlock(gtx, e, block, columns)
				})
			})
		})
	})
}

func (h *Home) prepareBlocks(columns int) {
	h.blocks = append(h.blocks[:0], blockHeader, blockTiles)
	if len(h.pinned) > 0 {
		h.blocks = append(h.blocks, blockPinned)
	}
	if columns > 1 {
		h.blocks = append(h.blocks, blockColumns)
		return
	}
	if len(h.needs) > 0 {
		h.blocks = append(h.blocks, blockNeeds)
	}
	h.blocks = append(h.blocks, blockRunning, blockComputer, blockRecent)
}

func (h *Home) layoutBlock(gtx layout.Context, e *env.Env, block homeBlock, columnCount int) layout.Dimensions {
	switch block {
	case blockHeader:
		return h.layoutHeader(gtx, e)
	case blockTiles:
		return h.layoutTiles(gtx, e, columnCount)
	case blockPinned:
		return h.layoutPinned(gtx, e)
	case blockColumns:
		left := float32(.58)
		if columnCount == 3 {
			left = 2. / 3
		}
		return columns(gtx, e, left,
			func(gtx layout.Context) layout.Dimensions {
				return stack(gtx, e.Th.Sp.S5,
					func(gtx layout.Context) layout.Dimensions { return h.layoutNeeds(gtx, e) },
					func(gtx layout.Context) layout.Dimensions { return h.layoutRunning(gtx, e) },
				)
			},
			func(gtx layout.Context) layout.Dimensions {
				return stack(gtx, e.Th.Sp.S5,
					func(gtx layout.Context) layout.Dimensions { return h.layoutComputer(gtx, e) },
					func(gtx layout.Context) layout.Dimensions { return h.layoutRecent(gtx, e) },
				)
			},
		)
	case blockNeeds:
		return h.layoutNeeds(gtx, e)
	case blockRunning:
		return h.layoutRunning(gtx, e)
	case blockComputer:
		return h.layoutComputer(gtx, e)
	case blockRecent:
		return h.layoutRecent(gtx, e)
	}
	return layout.Dimensions{}
}

func (h *Home) refresh(snapshot *store.Snapshot) {
	if h.haveRev && snapshot.Rev == h.rev {
		return
	}
	h.haveRev, h.rev = true, snapshot.Rev
	h.needs = attention(snapshot, nil)
	h.alerts.prune(h.needs)
	h.up, h.pinned = h.up[:0], h.pinned[:0]
	for _, resource := range snapshot.Resources {
		if resource.Pinned {
			h.pinned = append(h.pinned, resource)
		}
		if runningNow(resource) {
			h.up = append(h.up, resource)
		}
	}
	for id := range h.running {
		if !containsID(h.up, id) {
			delete(h.running, id)
		}
	}
	for id := range h.pins {
		if !containsID(h.pinned, id) {
			delete(h.pins, id)
		}
	}
	count := min(6, len(snapshot.Events))
	h.recent = h.recent[:0]
	for index, event := range snapshot.Events[:count] {
		h.recent = append(h.recent, eventSlot{index: index, event: event})
	}
	for slot := range h.events {
		if slot.index >= count || snapshot.Events[slot.index] != slot.event {
			delete(h.events, slot)
		}
	}
	h.sections = summarize(snapshot, h.needs, h.sections[:0])
}

func containsID(resources []model.Resource, id model.ID) bool {
	for _, resource := range resources {
		if resource.ID == id {
			return true
		}
	}
	return false
}

// summarize builds the section tiles, Containers only while an engine is
// installed, as the rail shows it.
func summarize(snapshot *store.Snapshot, needs []attentionItem, out []sectionSummary) []sectionSummary {
	out = append(out,
		sectionSummary{page: store.PageMachines, title: "Machines", icon: icons.Computer},
		sectionSummary{page: store.PageServers, title: "Servers", icon: icons.Dns},
	)
	if snapshot.Host.Containers.Installed {
		out = append(out, sectionSummary{page: store.PageContainers, title: "Containers", icon: icons.DeployedCode})
	}
	for i := range out {
		summary := &out[i]
		var series []*model.Series
		for _, resource := range snapshot.Resources {
			if !summary.page.Lists(resource.Kind) {
				continue
			}
			summary.total++
			if runningNow(resource) {
				summary.up++
				if cpu := snapshot.Series(resource.ID, model.MetricCPU); cpu != nil {
					series = append(series, cpu)
				}
			}
			if summary.page == store.PageServers {
				summary.tones = append(summary.tones, resource.State.Tone())
			}
		}
		summary.spark, summary.peak = sumSeries(series)
		for _, item := range needs {
			if sectionOfAlert(item.alert) == summary.page {
				summary.problem = item.alert.Title
				break
			}
		}
	}
	return out
}

// sumSeries adds series sample by sample from the newest back, so machines
// started at different times line up at now.
func sumSeries(series []*model.Series) ([]float64, float64) {
	length := 0
	for _, s := range series {
		length = max(length, s.Len())
	}
	if length < 2 {
		return nil, 0
	}
	sum := make([]float64, length)
	for _, s := range series {
		values := s.Values()
		offset := length - len(values)
		for i, value := range values {
			sum[offset+i] += value
		}
	}
	peak := 0.
	for _, value := range sum {
		peak = max(peak, value)
	}
	return sum, peak
}

// sectionOfAlert is the section an alert is about: its target's, or for an
// alert about this computer, the engine it names.
func sectionOfAlert(alert model.Alert) store.Page {
	if alert.Target != "" {
		return store.PageFor(alert.Target.Kind())
	}
	switch {
	case alert.Fix == model.FixStartContainers || alert.Fix == model.FixJoinDockerGroup || strings.HasPrefix(alert.ID, "containers"):
		return store.PageContainers
	case alert.Fix == model.FixInstallEngine || alert.Fix == model.FixEnableKVM || alert.Fix == model.FixOpenHubGPU:
		return store.PageMachines
	}
	return ""
}

func (h *Home) handle(gtx layout.Context, e *env.Env) {
	for i := range h.sections {
		if h.tiles[i].click.Clicked(gtx) {
			e.Nav.Go(h.sections[i].page)
		}
	}
	h.alerts.handle(gtx, e, h.needs)
	for _, resource := range h.up {
		if row := h.running[resource.ID]; row != nil {
			if row.press.click.Clicked(gtx) {
				e.Nav.Select(resource.ID)
			}
			if row.action.Clicked(gtx) {
				activateResource(e, resource)
			}
		}
	}
	for _, resource := range h.pinned {
		if row := h.pins[resource.ID]; row != nil {
			if row.press.click.Clicked(gtx) {
				e.Nav.Select(resource.ID)
			}
			if row.action.Clicked(gtx) {
				activateResource(e, resource)
			}
		}
	}
	for _, slot := range h.recent {
		if click := h.events[slot]; click != nil && slot.event.Target != "" && click.Clicked(gtx) {
			e.Nav.Select(slot.event.Target)
		}
	}
	if h.all.Clicked(gtx) {
		e.Nav.Go(store.PageActivity)
	}
}

func (h *Home) layoutHeader(gtx layout.Context, e *env.Env) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			h.masthead.Number, h.masthead.Where = "00", "Home"
			h.masthead.Facts = h.masthead.Facts[:0]
			return h.masthead.Layout(gtx, e.Th, -1)
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			spans, attention := common.FleetSentence(e.Snap)
			if attention >= 0 && attention < len(spans) {
				spans[attention].Color = e.Th.R.Amber
			}
			return common.Sentence(gtx, e.Th, e.Th.T.Sentence, e.Th.R.Fg, spans)
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S2}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			proof := func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: e.Th.T.Proof, Color: e.Th.R.Fg2, MaxLines: 2}.Layout(gtx, e.Th, fleetProof(e.Snap))
			}
			if len(h.needs) > 0 {
				return proof(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S4)}.Layout(gtx,
				layout.Rigid(kit.Claim(e.Th, palette.Alive, "All good, nothing needs you")),
				layout.Flexed(1, proof),
			)
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return h.layoutSearch(gtx, e)
		}),
	)
}

// layoutSearch is a search field that is the palette's door: focusing it,
// with a click or Tab, opens the palette, which searches everything.
func (h *Home) layoutSearch(gtx layout.Context, e *env.Env) layout.Dimensions {
	if gtx.Focused(&h.search.Editor) {
		h.search.SetText("")
		gtx.Execute(op.InvalidateCmd{})
		if !e.Nav.Palette {
			e.Nav.Palette = true
		}
	}
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(440))
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	h.search.Placeholder, h.search.Hint = "Search machines, servers, containers and actions", "Ctrl K"
	return appkit.Search(gtx, e.Th, &h.search)
}

// fleetProof backs the sentence with counts. It says nothing about when
// things were checked: Home only redraws when something changes, so an
// "ago" would go stale on screen.
func fleetProof(snapshot *store.Snapshot) string {
	servers, serversUp := 0, 0
	machines, machinesStopped := 0, 0
	consoles, consolesUp := 0, 0
	containers, containersUp := 0, 0
	for _, resource := range snapshot.Resources {
		switch resource.Kind {
		case model.KindServer:
			servers++
			if runningNow(resource) {
				serversUp++
			}
		case model.KindMachine, model.KindPassthrough:
			machines++
			if resource.State == model.StateStopped {
				machinesStopped++
			}
		case model.KindConsole:
			consoles++
			if runningNow(resource) {
				consolesUp++
			}
		case model.KindContainer:
			containers++
			if runningNow(resource) {
				containersUp++
			}
		}
	}
	var facts []string
	if servers > 0 {
		facts = append(facts, countOf(serversUp, servers, "server")+" up")
	}
	if machines > 0 {
		word := " machines"
		if machinesStopped == 1 {
			word = " machine"
		}
		facts = append(facts, strconv.Itoa(machinesStopped)+word+" stopped")
	}
	if consoles > 0 {
		facts = append(facts, countOf(consolesUp, consoles, "console")+" reachable")
	}
	if containers > 0 {
		facts = append(facts, countOf(containersUp, containers, "container")+" running")
	}
	if len(facts) == 0 {
		return "No machines, servers or containers yet."
	}
	return strings.Join(facts, ", ") + "."
}

func (h *Home) layoutTiles(gtx layout.Context, e *env.Env, columnCount int) layout.Dimensions {
	tile := func(gtx layout.Context, index int) layout.Dimensions {
		return h.layoutTile(gtx, e, index)
	}
	if columnCount == 1 {
		return appkit.Columns(gtx, 240, e.Th.Sp.S4, len(h.sections), tile)
	}
	return equalRow(gtx, e.Th.Sp.S4, len(h.sections), tile)
}

func (h *Home) layoutTile(gtx layout.Context, e *env.Env, index int) layout.Dimensions {
	summary := h.sections[index]
	tone := model.ToneIdle
	if summary.problem != "" {
		tone = model.ToneAttention
	}
	return h.tiles[index].Layout(gtx, e.Th, e.Th.Cut.Mid, summary.title, tone, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(e.Th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							size := gtx.Dp(22)
							gtx.Constraints = layout.Exact(image.Pt(size, size))
							return summary.icon.Layout(gtx, e.Th.R.Fg2)
						}),
						layout.Flexed(1, kit.Text(e.Th, e.Th.T.Title, e.Th.R.Fg, summary.title)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							size := gtx.Dp(18)
							gtx.Constraints = layout.Exact(image.Pt(size, size))
							return icons.ArrowForward.Layout(gtx, e.Th.R.Fg3)
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: e.Th.Sp.S3}.Layout),
				layout.Rigid(tileClaim(e, summary)),
				layout.Rigid(layout.Spacer{Height: e.Th.Sp.S3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if summary.page == store.PageServers {
						return reachLine(gtx, e, summary.tones)
					}
					return spark(gtx, e, summary.spark, max(summary.peak, .1), 36, "CPU shows while something runs.")
				}),
				layout.Rigid(layout.Spacer{Height: e.Th.Sp.S3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if summary.problem == "" {
						return kit.Label{Style: e.Th.T.Caption, Color: e.Th.R.Fg3, MaxLines: 1}.Layout(gtx, e.Th, "Nothing here needs you")
					}
					return kit.Label{Style: e.Th.T.Caption, Color: e.Th.R.Amber, MaxLines: 1}.Layout(gtx, e.Th, summary.problem)
				}),
			)
		})
	}, nil)
}

func tileClaim(e *env.Env, summary sectionSummary) layout.Widget {
	if summary.total == 0 {
		return kit.Claim(e.Th, palette.Idle, "None yet")
	}
	tone := palette.Idle
	if summary.up > 0 {
		tone = palette.Alive
	}
	word := " running of "
	if summary.page == store.PageServers {
		word = " up of "
	}
	return kit.Claim(e.Th, tone, strconv.Itoa(summary.up)+word+strconv.Itoa(summary.total))
}

// sparkHeight is how tall an engraved chart of plot height dp stands, its
// tick and label room included, so an empty chart's words take the same.
func sparkHeight(gtx layout.Context, e *env.Env, plot unit.Dp) int {
	return gtx.Dp(plot) + gtx.Dp(tokens.SizeChartTick) + gtx.Sp(e.Th.T.MonoSm.Line)
}

// spark is a small engraved chart, or the words that say why there is none
// in the same room, so tiles stay level.
func spark(gtx layout.Context, e *env.Env, values []float64, top float64, plot unit.Dp, empty string) layout.Dimensions {
	if len(values) >= 2 {
		return kit.EngravedChart{Values: values, Min: 0, Max: top, Height: plot}.Layout(gtx, e.Th)
	}
	size := image.Pt(gtx.Constraints.Max.X, sparkHeight(gtx, e, plot))
	child := gtx
	child.Constraints = layout.Exact(size)
	layout.W.Layout(child, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return kit.Label{Style: e.Th.T.Caption, Color: e.Th.R.Fg3, MaxLines: 2}.Layout(gtx, e.Th, empty)
	})
	return layout.Dimensions{Size: size}
}

// reachLine is a flake per server and console in its state's stone, in the
// room a spark takes: the section's reachability at a glance.
func reachLine(gtx layout.Context, e *env.Env, tones []model.Tone) layout.Dimensions {
	if len(tones) == 0 {
		return spark(gtx, e, nil, 1, 36, "Add a server to see it here.")
	}
	size := image.Pt(gtx.Constraints.Max.X, sparkHeight(gtx, e, 36))
	flake := unit.Dp(14)
	child := gtx
	child.Constraints.Min = image.Point{}
	record := op.Record(gtx.Ops)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(child, func() []layout.FlexChild {
		row := func(from, to int) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				children := make([]layout.FlexChild, 0, to-from)
				for _, tone := range tones[from:to] {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.Flake(gtx, e.Th, appkit.Tone(tone), 1, flake)
					}))
				}
				return layout.Inset{Bottom: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx, children...)
				})
			})
		}
		perRow := max(1, (size.X+gtx.Dp(e.Th.Sp.S2))/(gtx.Dp(flake*1.4)+gtx.Dp(e.Th.Sp.S2)))
		var rows []layout.FlexChild
		for from := 0; from < len(tones) && len(rows) < 2; from += perRow {
			rows = append(rows, row(from, min(len(tones), from+perRow)))
		}
		return rows
	}()...)
	call := record.Stop()
	offset := op.Offset(image.Pt(0, max(0, size.Y-dims.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()
	return layout.Dimensions{Size: size}
}

func (h *Home) layoutPinned(gtx layout.Context, e *env.Env) layout.Dimensions {
	return section(gtx, e, "Pinned", func(gtx layout.Context) layout.Dimensions {
		return appkit.Columns(gtx, 260, e.Th.Sp.S3, len(h.pinned), func(gtx layout.Context, index int) layout.Dimensions {
			resource := h.pinned[index]
			row := h.pins[resource.ID]
			if row == nil {
				row = new(resourceRow)
				h.pins[resource.ID] = row
			}
			return h.layoutResource(gtx, e, resource, row, e.Th.Cut.Mid, 40, false)
		})
	})
}

func (h *Home) layoutNeeds(gtx layout.Context, e *env.Env) layout.Dimensions {
	if len(h.needs) == 0 {
		return layout.Dimensions{}
	}
	return section(gtx, e, "Needs you", func(gtx layout.Context) layout.Dimensions {
		return h.alerts.Layout(gtx, e, h.needs)
	})
}

func (h *Home) layoutRunning(gtx layout.Context, e *env.Env) layout.Dimensions {
	return section(gtx, e, "Running now", func(gtx layout.Context) layout.Dimensions {
		if len(h.up) == 0 {
			return quietSlab(gtx, e, "Nothing is running right now. Start a machine or connect to a server from its section.")
		}
		return flatColumn(gtx, len(h.up), func(gtx layout.Context, index int) layout.Dimensions {
			resource := h.up[index]
			row := h.running[resource.ID]
			if row == nil {
				row = new(resourceRow)
				h.running[resource.ID] = row
			}
			return h.layoutResource(gtx, e, resource, row, appkit.RowCut(e.Th), 34, true)
		})
	})
}

// layoutResource draws one resource as a button that opens it in its
// section, with its primary action beside it and, on a running row wide
// enough, a live CPU spark.
func (h *Home) layoutResource(gtx layout.Context, e *env.Env, resource model.Resource, row *resourceRow, cut unit.Dp, mark unit.Dp, withSpark bool) layout.Dimensions {
	label, icon := common.PrimaryLabel(resource)
	var trailing layout.Widget
	if label != "" {
		trailing = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: e.Th.Sp.S3, Left: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				row.action.Small = true
				row.action.Kind, row.action.Icon, row.action.Label = kit.PlaqueGold, icon, label
				return row.action.Layout(gtx, e.Th)
			})
		}
	}
	return row.press.Layout(gtx, e.Th, cut, resource.Name, resource.State.Tone(), 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: e.Th.Sp.S3, Bottom: e.Th.Sp.S3, Left: e.Th.Sp.S4, Right: e.Th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			text := func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
					layout.Rigid(common.Mark(e, resource, mark, e.Th.R.Fg)),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return kit.Label{Style: e.Th.T.Title, Color: e.Th.R.Fg, MaxLines: 1}.Layout(gtx, e.Th, elideName(resource.Name, 42))
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return kit.Label{Style: e.Th.T.Caption, Color: e.Th.R.Fg2, MaxLines: 1}.Layout(gtx, e.Th, runningProof(e, resource))
							}),
						)
					}),
				)
			}
			series := e.Snap.Series(resource.ID, model.MetricCPU)
			if !withSpark || series == nil || series.Len() < 2 || gtx.Metric.PxToDp(gtx.Constraints.Max.X) < homeSparkFrom {
				return text(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S4)}.Layout(gtx,
				layout.Flexed(1, text),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(homeSparkWidth)
					gtx.Constraints.Max.X = gtx.Constraints.Min.X
					return kit.EngravedChart{Values: series.Values(), Min: 0, Max: 1, Height: 24}.Layout(gtx, e.Th)
				}),
			)
		})
	}, trailing)
}

func (h *Home) layoutComputer(gtx layout.Context, e *env.Env) layout.Dimensions {
	return section(gtx, e, "This computer", func(gtx layout.Context) layout.Dimensions {
		return appkit.Card(gtx, e.Th, e.Th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(e.Th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				stats := e.Snap.HostStats
				if stats.SampledAt.IsZero() {
					return kit.Label{Style: e.Th.T.Body, Color: e.Th.R.Fg2, MaxLines: 2}.Layout(gtx, e.Th, "This computer's figures appear in a moment.")
				}
				return stack(gtx, e.Th.Sp.S4,
					func(gtx layout.Context) layout.Dimensions {
						cpu := "Sampling"
						if stats.CPUValid {
							cpu = format.Percent(stats.CPUFraction)
						}
						cores := strconv.Itoa(stats.Cores) + " cores"
						if stats.Cores == 1 {
							cores = "1 core"
						}
						return hostChart(gtx, e, &h.cpu, "CPU", cpu+", "+cores, stats.CPUHistory)
					},
					func(gtx layout.Context) layout.Dimensions {
						value := bytes(stats.MemoryUsed) + " used of " + bytes(stats.MemoryTotal)
						return hostChart(gtx, e, &h.mem, "Memory", value, stats.MemoryHistory)
					},
					func(gtx layout.Context) layout.Dimensions { return diskMeter(gtx, e, stats) },
					func(gtx layout.Context) layout.Dimensions { return hostLines(gtx, e) },
				)
			})
		})
	})
}

// hostChart is a figure over its engraved history, the last minutes Home
// was open.
func hostChart(gtx layout.Context, e *env.Env, chart *easedChart, label, value string, series *model.Series) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return figureLine(gtx, e, label, value) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if series == nil || series.Len() < 2 {
				return spark(gtx, e, nil, 1, 48, "The chart fills in while Home is open.")
			}
			return chart.Layout(gtx, e.Th, series, kit.EngravedChart{Min: 0, Max: 1, Height: 48})
		}),
	)
}

// hostLines are the engines this computer runs, each a flake and its words.
func hostLines(gtx layout.Context, e *env.Env) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			line, tone := engineLine(e.Snap)
			return factLine(gtx, e, tone, line)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			line, tone := gpuLine(e.Snap)
			return factLine(gtx, e, tone, line)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			line, tone, ok := containerEngineLine(e.Snap)
			if !ok {
				return layout.Dimensions{}
			}
			return factLine(gtx, e, tone, line)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !e.Snap.Host.OnBattery {
				return layout.Dimensions{}
			}
			return factLine(gtx, e, model.ToneAttention, "On battery, so every check runs half as often")
		}),
	)
}

func (h *Home) layoutRecent(gtx layout.Context, e *env.Env) layout.Dimensions {
	return section(gtx, e, "Recent activity", func(gtx layout.Context) layout.Dimensions {
		return appkit.Card(gtx, e.Th, e.Th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: e.Th.Sp.S2, Bottom: e.Th.Sp.S2, Left: e.Th.Sp.S3, Right: e.Th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				rows := make([]layout.Widget, 0, len(h.recent)+2)
				if len(h.recent) == 0 {
					rows = append(rows, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: e.Th.Sp.S2, Bottom: e.Th.Sp.S2}.Layout(gtx, kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg2, "No activity yet."))
					})
				}
				for _, slot := range h.recent {
					rows = append(rows, func(gtx layout.Context) layout.Dimensions { return h.layoutEvent(gtx, e, slot) })
				}
				rows = append(rows, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: e.Th.Sp.S2, Bottom: e.Th.Sp.S1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return h.all.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							semantic.Button.Add(gtx.Ops)
							semantic.LabelOp("All activity").Add(gtx.Ops)
							ink := e.Th.R.Fg2
							if h.all.Hovered() {
								ink = e.Th.R.Fg
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
								layout.Rigid(kit.Text(e.Th, e.Th.T.Label, ink, "All activity")),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									size := gtx.Dp(16)
									gtx.Constraints = layout.Exact(image.Pt(size, size))
									return icons.ArrowForward.Layout(gtx, ink)
								}),
							)
						})
					})
				})
				return stack(gtx, 0, rows...)
			})
		})
	})
}

func (h *Home) layoutEvent(gtx layout.Context, e *env.Env, slot eventSlot) layout.Dimensions {
	event := slot.event
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: e.Th.Sp.S2, Bottom: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Flake(gtx, e.Th, appkit.Tone(eventTone(event.Level)), 1, 9)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: e.Th.T.Body, Color: e.Th.R.Fg, MaxLines: 2}.Layout(gtx, e.Th, event.Text)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: e.Th.T.MonoSm, Color: e.Th.R.Fg3, MaxLines: 1, Align: text.End}.Layout(gtx, e.Th, format.Ago(event.At, e.Now))
				}),
			)
		})
	}
	var dims layout.Dimensions
	if event.Target == "" {
		dims = body(gtx)
	} else {
		click := h.events[slot]
		if click == nil {
			click = new(kit.Click)
			h.events[slot] = click
		}
		dims = click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(event.Text).Add(gtx.Ops)
			return body(gtx)
		})
	}
	drawHairline(gtx, e.Th.R.Vein, dims.Size.X)
	return dims
}

package fleet

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

const (
	shelfContainers = "Containers"
	shelfImages     = "Images"
	shelfVolumes    = "Volumes"
	shelfNetworks   = "Networks"
)

var shelfTabs = []string{shelfContainers, shelfImages, shelfVolumes, shelfNetworks}

// shelf is what the engine keeps besides containers: images, volumes and
// networks, what uses each and how to get their room back.
type shelf struct {
	tabs    kit.Tabs
	list    appkit.RowList
	rows    map[string]*shelfRow
	prune   kit.Plaque
	refresh kit.Plaque
}

type shelfRow struct {
	appkit.Press
	remove, copy actButton
}

// item is one line of a shelf.
type item struct {
	id, name string
	mono     bool
	cells    []string
	// keep is why it cannot be removed.
	keep   string
	remove env.Confirm
	copied string
}

func (s *shelf) tab(e *env.Env) string {
	if tab := e.Nav.Tab(env.EngineTab); slices.Contains(shelfTabs, tab) {
		return tab
	}
	return shelfContainers
}

func (s *shelf) layoutTabs(gtx layout.Context, e *env.Env) layout.Dimensions {
	s.tabs.Labels, s.tabs.Selected = common.Words(shelfTabs), slices.Index(shelfTabs, s.tab(e))
	dims := s.tabs.Layout(gtx, e.Th)
	if i, ok := s.tabs.Changed(); ok {
		// words that narrowed one shelf say nothing about the next
		e.Nav.SetTab(env.EngineTab, shelfTabs[i])
		e.Nav.Query = ""
	}
	return dims
}

func (s *shelf) Layout(gtx layout.Context, e *env.Env, tab string) layout.Dimensions {
	th, kept := e.Th, e.Snap.Storage
	if kept.Stale(e.Now) && kept.Error == "" || s.refresh.Clicked(gtx) {
		e.Ops.RefreshStorage()
	}
	if kept.At.IsZero() {
		if kept.Error != "" {
			s.refresh.Small, s.refresh.Kind, s.refresh.Icon, s.refresh.Label = true, kit.PlaqueTonal, icons.Refresh, i18n.T("Try again")
			return kit.Empty{Icon: icons.HardDrive, Title: i18n.T("The engine didn't say"), Body: kept.Error, Actions: []*kit.Plaque{&s.refresh}}.Layout(gtx, th)
		}
		return kit.Skeleton{Active: true, Rows: 6}.Layout(gtx, th)
	}
	titles, widths, items := shelfItems(e, tab)
	every := items
	items = env.Sift(e.Nav, strings.ToLower(tab), func(words string) []item {
		needle := strings.ToLower(strings.TrimSpace(words))
		return slices.DeleteFunc(slices.Clone(every), func(it item) bool { return !strings.Contains(strings.ToLower(it.name), needle) })
	})
	if len(items) == 0 {
		return kit.Empty{Icon: icons.HardDrive, Title: i18n.Tf("No %s", strings.ToLower(tab)), Body: i18n.T("Nothing to show here.")}.Layout(gtx, th)
	}
	if gtx.Constraints.Max.X < gtx.Dp(640) {
		titles, widths = titles[:2], widths[:2]
	}
	if s.rows == nil {
		s.rows = make(map[string]*shelfRow)
	}
	s.list.Grouped, s.list.Dense, s.list.Clear = true, true, true
	line := func(gtx layout.Context, name layout.Widget, cells []layout.Widget) layout.Dimensions {
		children := []layout.FlexChild{layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: th.Sp.S3, Right: th.Sp.S3}.Layout(gtx, name)
		})}
		for i, cell := range cells {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(widths[i])-gtx.Dp(th.Sp.S3), gtx.Constraints.Max.Y)}
				dims := cell(gtx)
				dims.Size.X = gtx.Dp(widths[i])
				return dims
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutUnused(gtx, e, tab) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return appkit.Sheet(gtx, th, func(gtx layout.Context) layout.Dimensions {
				cells := make([]layout.Widget, len(titles)-1)
				for i := range cells {
					cells[i] = kit.Text(th, th.T.Detail, th.R.Fg3, titles[i+1])
				}
				trail := s.list.Gutter(th) + 2*slotWidth
				return layout.Inset{Top: th.Sp.S2, Bottom: th.Sp.S2, Right: trail}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return line(gtx, kit.Text(th, th.T.Detail, th.R.Fg3, titles[0]), cells)
				})
			}, func(gtx layout.Context) layout.Dimensions {
				dims := s.list.Layout(gtx, th, len(items), -1, func(gtx layout.Context, i int) layout.Dimensions {
					it := items[i]
					r := s.rows[tab+it.id]
					if r == nil {
						r = new(shelfRow)
						s.rows[tab+it.id] = r
					}
					r.Trail = func(gtx layout.Context) layout.Dimensions {
						copied := env.Act{ID: "copy", Label: i18n.T("Copy its name"), Icon: icons.ContentCopy, Run: func() { e.Nav.Copy(it.name, it.copied) }}
						remove := env.Act{ID: "remove", Label: i18n.T("Remove"), Icon: icons.Delete, Why: it.keep, Run: func() { e.Nav.Ask(it.remove) }}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return r.copy.layout(gtx, e, copied) }),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return r.remove.layout(gtx, e, remove) }),
						)
					}
					gtx = full(gtx, rowHeight(th))
					return r.Row(gtx, th, it.name, i == 0, i == len(items)-1, false, func(gtx layout.Context) layout.Dimensions {
						style := th.T.Row
						if it.mono {
							style = th.T.Mono
						}
						cells := make([]layout.Widget, len(titles)-1)
						for n := range cells {
							cells[n] = kit.Text(th, th.T.Body, th.R.Fg2, it.cells[n])
						}
						return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
							return line(gtx, kit.Text(th, style, th.R.Fg, it.name), cells)
						})
					})
				})
				dims.Size.Y = min(dims.Size.Y, s.list.Height())
				return dims
			})
		}),
	)
}

// unusedNamed is how many of the images to remove the question names.
const unusedNamed = 12

// layoutUnused offers the room nothing needs.
func (s *shelf) layoutUnused(gtx layout.Context, e *env.Env, tab string) layout.Dimensions {
	images, bytes := e.Snap.Storage.Unused()
	if tab != shelfImages || bytes == 0 {
		return layout.Dimensions{}
	}
	if s.prune.Clicked(gtx) {
		var names []string
		for _, image := range e.Snap.Storage.Images {
			if image.Users == 0 {
				names = append(names, image.Label())
			}
		}
		if len(names) > unusedNamed {
			names = append(names[:unusedNamed], i18n.Tf("%s more", strconv.Itoa(len(names)-unusedNamed)))
		}
		e.Nav.Ask(env.Confirm{
			Title: i18n.Tf("Free up %s?", format.Bytes(bytes)), Action: i18n.T("Remove unused images"), Run: e.Ops.PruneImages,
			Body: pruneWords(images, strings.Join(names, ", ")),
		})
	}
	return layout.Inset{Bottom: e.Th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
			layout.Flexed(1, kit.Text(e.Th, e.Th.T.Body, e.Th.R.Fg2, i18n.Tf("%s is held by images and build cache nothing uses.", format.Bytes(bytes)))),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				s.prune.Small, s.prune.Kind, s.prune.Icon, s.prune.Label = true, kit.PlaqueTonal, icons.Delete, i18n.T("Free up space…")
				return s.prune.Layout(gtx, e.Th)
			}),
		)
	})
}

func shelfItems(e *env.Env, tab string) (titles []string, widths []unit.Dp, items []item) {
	kept := e.Snap.Storage
	used := func(n int) string {
		if n == 0 {
			return i18n.T("Nothing")
		}
		return countContainers(n)
	}
	switch tab {
	case shelfImages:
		for _, image := range kept.Images {
			it := item{id: image.ID, name: image.Label(), mono: true, cells: []string{format.Bytes(image.Size), used(image.Users), format.Ago(image.Created, e.Now)}, copied: image.Label()}
			if image.Users > 0 {
				it.keep = i18n.Tf("%s made from it", countContainers(image.Users))
			}
			body := i18n.T("It is downloaded or built again when something needs it.")
			if len(image.Tags) > 1 {
				body = i18n.Tf("All its %s tags go: %s. %s", strconv.Itoa(len(image.Tags)), strings.Join(image.Tags, ", "), body)
			}
			it.remove = env.Confirm{Title: i18n.Tf("Remove %s?", image.Label()), Body: body, Action: i18n.T("Remove image"), Run: func() { e.Ops.RemoveImage(image) }}
			items = append(items, it)
		}
		slices.SortStableFunc(items, func(a, b item) int { return strings.Compare(a.name, b.name) })
		return []string{i18n.T("Image"), i18n.T("Size"), i18n.T("Used by"), i18n.T("Made")}, []unit.Dp{100, 130, 110}, items
	case shelfVolumes:
		for _, volume := range kept.Volumes {
			size := i18n.T("Not measured")
			if volume.Size >= 0 {
				size = format.Bytes(volume.Size)
			}
			it := item{id: volume.Name, name: volume.Name, mono: true, cells: []string{size, volumeUsers(e.Snap, volume), orDash(volume.Project)}, copied: volume.Name}
			if volume.Users > 0 {
				it.keep = i18n.Tf("in use by %s", volumeUsers(e.Snap, volume))
			}
			it.remove = env.Confirm{Title: i18n.Tf("Delete the volume %s?", volume.Name), Body: i18n.T("What is stored in it is lost. It cannot be brought back."), Action: i18n.T("Delete volume"), TypeToConfirm: volume.Name, Run: func() { e.Ops.RemoveVolume(volume.Name) }}
			items = append(items, it)
		}
		return []string{i18n.T("Volume"), i18n.T("Size"), i18n.T("Used by"), i18n.T("Project")}, []unit.Dp{110, 200, 130}, items
	}
	for _, network := range kept.Networks {
		reach := i18n.T("Reaches the internet")
		switch {
		case network.Driver == "null":
			reach = i18n.T("No network")
		case network.Driver == "host":
			reach = i18n.T("This computer's own")
		case network.Internal:
			reach = i18n.T("Closed in")
		}
		it := item{id: network.ID, name: network.Name, mono: true, cells: []string{network.Driver, network.Subnet, orDash(network.Project), reach}, copied: network.Name}
		if network.BuiltIn() {
			it.keep = i18n.T("the engine needs it")
		}
		it.remove = env.Confirm{Title: i18n.Tf("Remove the network %s?", network.Name), Body: i18n.T("The engine refuses while a container is on it."), Action: i18n.T("Remove network"), Run: func() { e.Ops.RemoveNetwork(network) }}
		items = append(items, it)
	}
	return []string{i18n.T("Network"), i18n.T("Type"), i18n.T("Addresses"), i18n.T("Project"), i18n.T("Access")}, []unit.Dp{90, 160, 130, 160}, items
}

func orDash(value string) string {
	if value == "" {
		return i18n.T("None")
	}
	return value
}

// volumeUsers names the containers a volume is mounted in, when the list of
// containers says so, or counts them.
func volumeUsers(s *store.Snapshot, volume docker.Volume) string {
	var names []string
	for name, c := range s.Containers {
		if slices.ContainsFunc(c.Mounts, func(m docker.Mount) bool { return m.Type == "volume" && m.Name == volume.Name }) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	switch {
	case len(names) > 0:
		return strings.Join(names, ", ")
	case volume.Users > 0:
		return countContainers(volume.Users)
	}
	return i18n.T("Nothing")
}

// Shelf is one of the lists of what the engine keeps: its tab, what one of it
// is called, and their names.
type Shelf struct {
	Tab, What string
	Names     []string
}

// Kept are the engine's images, volumes and networks by name.
func Kept(s *store.Snapshot) []Shelf {
	out := []Shelf{{Tab: shelfImages, What: i18n.T("Image")}, {Tab: shelfVolumes, What: i18n.T("Volume")}, {Tab: shelfNetworks, What: i18n.T("Network")}}
	for _, image := range s.Storage.Images {
		out[0].Names = append(out[0].Names, image.Label())
	}
	for _, volume := range s.Storage.Volumes {
		out[1].Names = append(out[1].Names, volume.Name)
	}
	for _, network := range s.Storage.Networks {
		out[2].Names = append(out[2].Names, network.Name)
	}
	return out
}

func pruneWords(images int, names string) string {
	if images == 1 {
		return i18n.Tf("This removes 1 image no container uses (%s) and the build cache. Containers and volumes stay. An image is downloaded or built again when something needs it.", names)
	}
	return i18n.Tf("This removes %d images no container uses (%s) and the build cache. Containers and volumes stay. An image is downloaded or built again when something needs it.", images, names)
}

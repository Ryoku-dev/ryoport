package create

import (
	"image"
	"image/color"
	"net/url"
	"strconv"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

type catalogTable struct {
	list       appkit.RowList
	rows       map[catalogID]*catalogRow
	quickCount int
}

type catalogRow struct {
	kit.Click
	hover anim.Tween
}

// The alphabetic separator is a list row, never a keyboard destination.
func (t *catalogTable) position(index int) int {
	if t.quickCount > 0 && index >= t.quickCount {
		return index + 1
	}
	return index
}

func (t *catalogTable) reveal(index int) {
	index = t.position(index)
	pos := t.list.Position
	switch {
	case pos.Count == 0 || index < pos.First || index == pos.First && pos.Offset > 0:
		t.list.ScrollTo(index)
	case index >= pos.First+pos.Count-1:
		t.list.ScrollTo(max(0, index-pos.Count+2))
	}
}

func (t *catalogTable) setGroups(hits []catalogEntry) {
	t.quickCount = 0
	for t.quickCount < len(hits) && hits[t.quickCount].quick {
		t.quickCount++
	}
}

func (c *Catalog) layoutTable(gtx layout.Context, e *env.Env) layout.Dimensions {
	t, hits, selected := &c.table, c.hits, c.cursor
	count := t.position(len(hits)-1) + 1
	title := "Operating system"
	if t.quickCount > 0 && t.list.Position.First < t.quickCount {
		title = "Quick picks"
	}
	gtx.Constraints.Min.Y = 0
	return appkit.Card(gtx, e.Th, e.Th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(e.Th.Sp.S2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return tableHeader(gtx, e, title, c.source)
				}),
				layout.Rigid(catalogRule(e)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = 0
					return t.list.Layout(gtx, e.Th, count, t.position(selected), func(gtx layout.Context, i int) layout.Dimensions {
						if t.quickCount > 0 && i >= t.quickCount {
							if i == t.quickCount {
								return layout.Inset{Left: e.Th.Sp.S3, Top: e.Th.Sp.S3, Bottom: e.Th.Sp.S2}.Layout(gtx, kit.Text(e.Th, e.Th.T.Detail, e.Th.R.Fg2, "More systems · A–Z"))
							}
							i--
						}
						entry := hits[i]
						if i == selected {
							entry = c.setup.current(entry)
						}
						row := t.rows[entry.id]
						if row == nil {
							row = new(catalogRow)
							t.rows[entry.id] = row
						}
						if row.Clicked(gtx) {
							c.choose(gtx, i, c.narrow)
						}
						return row.Layout(gtx, e, entry, i == selected, c.source)
					})
				}),
			)
		})
	})
}

func catalogRule(e *env.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, max(1, gtx.Dp(1)))
		kit.Fill(gtx, e.Th, image.Rectangle{Max: size}, 0, e.Th.R.Vein)
		return layout.Dimensions{Size: size}
	}
}

func tableHeader(gtx layout.Context, e *env.Env, title string, filter catalogSource) layout.Dimensions {
	second, third, last := "Source", "Image", "Details"
	switch filter {
	case installMedia:
		second, third, last = "Release", "Edition / language", "Options"
	case cloudImages:
		second, last = "Image source", "Download size"
	}
	cell := func(label string) layout.Widget { return kit.Text(e.Th, e.Th.T.Detail, e.Th.R.Fg2, label) }
	return layout.Inset{Top: e.Th.Sp.S2, Bottom: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return catalogColumns(gtx, e, filter, cell(title), cell(second), cell(third), cell(last))
	})
}

func wideTable(gtx layout.Context) bool {
	return gtx.Constraints.Max.X >= gtx.Dp(760)
}

func catalogColumns(gtx layout.Context, e *env.Env, filter catalogSource, name, second, third, last layout.Widget) layout.Dimensions {
	wide := wideTable(gtx)
	return layout.Inset{Left: e.Th.Sp.S3, Right: e.Th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		row := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S2)}
		switch {
		case filter == cloudImages && gtx.Constraints.Max.X >= gtx.Dp(585):
			return row.Layout(gtx, layout.Flexed(.38, name), layout.Flexed(.37, second), layout.Flexed(.25, last))
		case filter == cloudImages || (filter == installMedia && !wide):
			return row.Layout(gtx, layout.Flexed(.64, name), layout.Flexed(.36, last))
		case wide:
			return row.Layout(gtx, layout.Flexed(.32, name), layout.Flexed(.21, second), layout.Flexed(.26, third), layout.Flexed(.21, last))
		case gtx.Constraints.Max.X < gtx.Dp(535):
			return row.Layout(gtx, layout.Flexed(.64, name), layout.Flexed(.36, second))
		default:
			return row.Layout(gtx, layout.Flexed(.46, name), layout.Flexed(.25, second), layout.Flexed(.29, last))
		}
	})
}

func (r *catalogRow) Layout(gtx layout.Context, e *env.Env, entry catalogEntry, selected bool, filter catalogSource) layout.Dimensions {
	th := e.Th
	height := th.RowHeight()
	oneLine := wideTable(gtx) || filter == cloudImages
	if oneLine {
		height = tokens.SizeFactsRowHeight
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
	gtx.Constraints = layout.Exact(size)
	title, quiet := th.R.Fg, th.R.Fg2
	if selected {
		title, quiet = appkit.SelectionInks(th)
	}
	source, icon := "Install media", icons.Album
	release := entry.release
	if entry.edition != "" {
		release += " · " + editionName(entry.edition)
	}
	details := optionCount(len(entry.system.Releases), "release")
	if len(entry.system.Releases) == 1 && len(entry.system.Editions[entry.release]) > 1 {
		details = optionCount(len(entry.system.Editions[entry.release]), "edition")
	}
	if entry.id.source == cloudImages {
		source, icon = "Cloud image", icons.Cloud
		release, details = cloudSize(entry.image.Size), "Preinstalled"
	}
	version := release
	switch filter {
	case installMedia:
		version = editionName(entry.edition)
		if version == "" {
			version = "Default"
		}
	case cloudImages:
		details = release
	}
	return r.surface(gtx, e, entry.name+", "+source+", "+release, selected, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		name := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
				layout.Rigid(catalogLogo(e, entry, 26, title)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if oneLine {
						return kit.Text(th, th.T.Row, title, entry.name)(gtx)
					}
					return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx,
						layout.Rigid(kit.Text(th, th.T.Row, title, entry.name)),
						layout.Rigid(kit.Text(th, th.T.Caption, quiet, release)),
					)
				}),
			)
		}
		kind := func(gtx layout.Context) layout.Dimensions {
			switch filter {
			case installMedia:
				return kit.Text(th, th.T.Body, quiet, entry.release)(gtx)
			case cloudImages:
				host := "Selected at download"
				if parsed, err := url.Parse(entry.image.URL); err == nil && parsed.Hostname() != "" {
					host = parsed.Hostname()
				}
				return kit.Text(th, th.T.Body, quiet, host)(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
				layout.Rigid(catalogIcon(icon, quiet)),
				layout.Flexed(1, kit.Text(th, th.T.Body, quiet, source)),
			)
		}
		end := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, kit.Text(th, th.T.Body, quiet, details)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if selected {
						return catalogIcon(icons.Check, title)(gtx)
					}
					return layout.Dimensions{}
				}),
			)
		}
		return catalogColumns(gtx, e, filter, name, kind, kit.Text(th, th.T.Body, quiet, version), end)
	})
}

func (r *catalogRow) surface(gtx layout.Context, e *env.Env, label string, selected bool, body layout.Widget) layout.Dimensions {
	th := e.Th
	bounds := image.Rectangle{Max: gtx.Constraints.Max}
	cut := gtx.Dp(appkit.RowCut(th))
	r.hover.Duration, r.hover.Ease = th.Motion.HoverOut, anim.EaseChisel
	if r.Hovered() {
		r.hover.Duration = th.Motion.HoverIn
		r.hover.Set(gtx, 1)
	} else {
		r.hover.Set(gtx, 0)
	}
	dims := r.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		if r.Pressed() {
			kit.Fill(gtx, th, bounds, cut, th.R.Press())
		} else if hover := r.hover.Value(gtx); hover > 0 {
			kit.Fill(gtx, th, bounds, cut, palette.WithAlpha(th.R.Hover(), hover))
		}
		return layout.Center.Layout(gtx, body)
	})
	if gtx.Focused(&r.Clickable) {
		kit.FocusRing(gtx, th, bounds, cut)
	}
	return dims
}

func catalogLogo(e *env.Env, entry catalogEntry, size unit.Dp, ink color.NRGBA) layout.Widget {
	if e.Logos == nil {
		return layout.Spacer{Width: size, Height: size}.Layout
	}
	return e.Logos.Widget(e.Snap.Catalog.Logos[entry.id.slug], size, entry.name, ink)
}

func catalogIcon(icon *widget.Icon, ink color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		side := gtx.Dp(18)
		gtx.Constraints = layout.Exact(image.Pt(side, side))
		return icon.Layout(gtx, ink)
	}
}

func optionCount(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return strconv.Itoa(n) + " " + noun
}

func editionName(edition string) string { return strings.ReplaceAll(edition, "_", " ") }

func cloudSize(size string) string {
	if mb, ok := strings.CutSuffix(size, "M"); ok {
		return "About " + mb + " MB"
	}
	return size
}

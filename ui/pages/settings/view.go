package settings

import (
	"image"
	"image/color"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/config"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

const repositoryURL = "https://github.com/ryoku-dev/ryoport"

var settingsSections = [...]string{
	i18n.T("Appearance"),
	i18n.T("New machines"),
	i18n.T("VM engine"),
	i18n.T("Agents"),
	i18n.T("GPU passthrough"),
	i18n.T("SSH keys"),
	i18n.T("Updates"),
	i18n.T("About"),
}

// View is the full Settings page.
type View struct {
	list         appkit.List
	reveals      appkit.Reveals
	sectionIndex kit.SectionIndex
	index        [len(settingsSections)]appkit.Press
	// Heights of the sections as last drawn, the list's height, and the
	// section the index showed, so the index follows scrolling. A section
	// picked from the index stays shown until the list is scrolled away from
	// where the pick left it, even when the list cannot bring it to the top.
	sectionHeights [len(settingsSections)]int
	viewport       int
	shownSection   int
	picked         int
	pickedAt       layout.Position
	pickedSettled  bool

	initialized bool
	mode        int
	density     int
	modeChoice  kit.Segmented
	densityMode kit.Segmented
	reduce      kit.Toggle

	cores           kit.Stepper
	ram             kit.Stepper
	disk            kit.Stepper
	display         int
	displayPick     kit.Picker
	tools           map[string]*kit.Toggle
	extra           kit.TextField
	extraSaved      string
	extraPending    string
	extraPendingRev uint64
	extraPendingSet bool
	savePackages    kit.Plaque

	daily kit.Toggle

	rows map[string]*kit.SettingRow

	installEngine kit.Plaque
	openStyle     kit.Plaque
	openGPU       kit.Plaque
	makeKey       kit.Plaque
	checkUpdate   kit.Plaque
	applyUpdate   kit.Plaque
	relaunch      kit.Plaque
	openRepo      kit.Plaque
	showKeys      kit.Plaque
	copyAgent     [len(agentSetups)]kit.IconPlaque
}

func New() *View {
	view := &View{tools: make(map[string]*kit.Toggle), rows: make(map[string]*kit.SettingRow), picked: -1}
	view.list.Axis = layout.Vertical
	return view
}

func (v *View) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if !v.initialized {
		v.initialize(e.Snap.Settings)
	}
	v.handleSelections(gtx, e)
	if v.extraPendingSet && e.Snap.Rev > v.extraPendingRev {
		if e.Snap.Settings.Defaults.ExtraPkgs == v.extraPending {
			v.extraSaved = v.extraPending
		}
		v.extraPendingSet = false
		v.savePackages.Busy = false
	}
	v.handleButtons(gtx, e)
	current := v.handleSectionNavigation(gtx, e.Class)
	side := e.Th.Sp.S5
	if e.Class == env.Compact {
		side = e.Th.Sp.S3
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return common.Top(gtx, e, kit.Text(e.Th, e.Th.T.Section, e.Th.R.Fg, i18n.T("Settings")), nil, nil)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if e.Under > 0 {
				// a card may go on beside the bar; the last one ends over it
				gtx.Constraints.Max.Y += e.Under
				gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
				gtx.Values = map[string]any{appkit.FootKey: e.Under}
			}
			return layout.Inset{Top: e.Th.Sp.S4, Left: side, Right: side}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if gtx.Constraints.Max.X >= gtx.Dp(settingsWide) {
					return v.layoutColumns(gtx, e)
				}
				switch e.Class {
				case env.Expanded:
					return v.layoutExpanded(gtx, e, current)
				case env.Medium:
					return v.layoutMedium(gtx, e, current)
				}
				return v.layoutList(gtx, e)
			})
		}),
	)
}

func (v *View) handleSectionNavigation(gtx layout.Context, class env.Class) int {
	index, ok := v.sectionIndex.Selected()
	for i := range v.index {
		if v.index[i].Clicked(gtx) {
			index, ok = i, true
		}
	}
	if ok && class != env.Compact {
		v.list.ScrollTo(index)
		v.picked, v.pickedSettled = index, false
	}
	current := v.picked
	if current < 0 {
		current = visibleSection(v.list.Position, v.sectionHeights[:], v.viewport)
	}
	v.shownSection = current
	return current
}

// visibleSection is the section that holds the top third of the view: the
// first one on screen, unless less than a third of the view is still showing
// it, in which case the next one has taken over. At the very top it is the
// first section however short; scrolled to the very end, it is the last
// section, which may never reach the top.
func visibleSection(pos layout.Position, heights []int, viewport int) int {
	last := len(heights) - 1
	scrolled := pos.First > 0 || pos.Offset > 0
	if !scrolled {
		return 0
	}
	if !pos.BeforeEnd {
		return last
	}
	current := min(max(pos.First, 0), last)
	if current < last && viewport > 0 && heights[current] > 0 && heights[current]-pos.Offset < viewport/3 {
		current++
	}
	return current
}

func (v *View) layoutMedium(gtx layout.Context, e *env.Env, current int) layout.Dimensions {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(760))
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.sectionIndex.Layout(gtx, e.Th, settingsSections[:], current, kit.FrameMedium)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return v.layoutList(gtx, e) }),
	)
}

func (v *View) layoutExpanded(gtx layout.Context, e *env.Env, current int) layout.Dimensions {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(1040))
	return layout.Flex{Gap: gtx.Dp(e.Th.Sp.S5)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Min: image.Pt(gtx.Dp(180), 0), Max: image.Pt(gtx.Dp(180), gtx.Constraints.Max.Y)}
			return v.layoutIndex(gtx, e, current)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return v.layoutList(gtx, e) }),
	)
}

// layoutIndex lists the sections as the rail lists places.
func (v *View) layoutIndex(gtx layout.Context, e *env.Env, current int) layout.Dimensions {
	th := e.Th
	return column(gtx, len(settingsSections), 2, func(gtx layout.Context, i int) layout.Dimensions {
		ink := th.R.Fg2
		if i == current {
			ink, _ = appkit.SelectionInks(th)
		}
		return v.index[i].Layout(gtx, th, settingsSections[i], th.Spec().Corner.Nav, i == current, false, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(36)))
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return layout.Inset{Left: th.Sp.S3}.Layout(gtx, kit.Text(th, th.T.Row, ink, settingsSections[i]))
			})
		})
	})
}

// settingsWide is the room in which all sections stand in two columns.
const settingsWide = unit.Dp(1000)

// layoutColumns is every section at once, so there is nothing to look up.
func (v *View) layoutColumns(gtx layout.Context, e *env.Env) layout.Dimensions {
	th, bodies := e.Th, v.bodies(e)
	column := func(from, to int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			var sections []layout.Widget
			for i := from; i < to; i++ {
				sections = append(sections, func(gtx layout.Context) layout.Dimensions {
					return v.reveals.Part(gtx, th, i, func(gtx layout.Context) layout.Dimensions {
						return settingsSection(gtx, th, settingsSections[i], bodies[i])
					})
				})
			}
			return common.Stack(gtx, 0, sections...)
		}
	}
	v.reveals.Begin(gtx, e.Frame)
	v.list.Clear = true
	return v.list.Layout(gtx, th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return layout.Inset{Bottom: th.Sp.S5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return common.Columns(gtx, th, 400, column(0, 2), column(2, len(settingsSections)))
		})
	})
}

func (v *View) bodies(e *env.Env) [len(settingsSections)]layout.Widget {
	return [len(settingsSections)]layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return v.layoutAppearance(gtx, e) },
		func(gtx layout.Context) layout.Dimensions { return v.layoutDefaults(gtx, e) },
		func(gtx layout.Context) layout.Dimensions { return v.layoutEngine(gtx, e) },
		func(gtx layout.Context) layout.Dimensions { return v.layoutAgents(gtx, e) },
		func(gtx layout.Context) layout.Dimensions { return v.layoutGPU(gtx, e) },
		func(gtx layout.Context) layout.Dimensions { return v.layoutKeys(gtx, e) },
		func(gtx layout.Context) layout.Dimensions { return v.layoutUpdates(gtx, e) },
		func(gtx layout.Context) layout.Dimensions {
			return common.OnCard(e.Th, func(gtx layout.Context) layout.Dimensions { return v.layoutAbout(gtx, e) })(gtx)
		},
	}
}

func (v *View) layoutList(gtx layout.Context, e *env.Env) layout.Dimensions {
	bodies := v.bodies(e)
	v.list.Clear = true
	dims := v.list.Layout(gtx, e.Th, len(settingsSections), func(gtx layout.Context, index int) layout.Dimensions {
		section := settingsSection(gtx, e.Th, settingsSections[index], bodies[index])
		v.sectionHeights[index] = section.Size.Y
		if index == len(settingsSections)-1 {
			section.Size.Y += gtx.Dp(e.Th.Sp.S5)
		}
		return section
	})
	v.viewport = dims.Size.Y
	if v.picked >= 0 {
		at := v.list.Position
		if !v.pickedSettled {
			v.pickedAt, v.pickedSettled = at, true
		} else if at.First != v.pickedAt.First || at.Offset != v.pickedAt.Offset {
			v.picked = -1
		}
	}
	// Scrolling moves the list during this frame, after the index was drawn;
	// draw once more if the section on top changed so the index follows.
	if v.picked < 0 && visibleSection(v.list.Position, v.sectionHeights[:], v.viewport) != v.shownSection {
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func (v *View) initialize(settings config.Settings) {
	v.mode = stringIndex(appearanceValues, settings.Appearance.Mode)
	v.density = stringIndex([]string{"comfortable", "compact"}, settings.Appearance.Density)
	v.reduce.Value = settings.Appearance.ReduceMotion
	v.cores = kit.Stepper{Value: settings.Defaults.Cores, Min: 1, Max: 32, Step: 1}
	v.ram = kit.Stepper{Value: settings.Defaults.RAMGB, Min: 1, Max: 128, Step: 1}
	v.disk = kit.Stepper{Value: settings.Defaults.DiskGB, Min: 16, Max: 2048, Step: 16}
	v.display = stringIndex([]string{"window", "spice", "headless"}, settings.Defaults.Display)
	v.extra.SetText(settings.Defaults.ExtraPkgs)
	v.extraSaved = settings.Defaults.ExtraPkgs
	v.daily.Value = settings.Updates.Check
	v.initialized = true
}

func (v *View) handleSelections(gtx layout.Context, e *env.Env) {
	if selected, changed := v.displayPick.Changed(gtx); changed && selected >= 0 && selected < len(displayValues) {
		v.display = selected
		value := displayValues[selected]
		e.Ops.UpdateSettings(func(settings *config.Settings) { settings.Defaults.Display = value })
	}
}

func (v *View) handleButtons(gtx layout.Context, e *env.Env) {
	if v.installEngine.Clicked(gtx) {
		e.Ops.InstallEngine()
	}
	if v.openGPU.Clicked(gtx) {
		e.Ops.OpenHubGPU()
	}
	if v.openStyle.Clicked(gtx) {
		e.Ops.OpenHubStyle()
	}
	if v.makeKey.Clicked(gtx) {
		e.Ops.Keygen("ryoport", "ed25519")
	}
	if v.savePackages.Clicked(gtx) && !v.extraPendingSet {
		value := v.extra.Text()
		v.extraPending = value
		v.extraPendingRev = e.Snap.Rev
		v.extraPendingSet = true
		v.savePackages.Busy = true
		e.Ops.UpdateSettings(func(settings *config.Settings) { settings.Defaults.ExtraPkgs = value })
	}
	if v.checkUpdate.Clicked(gtx) {
		e.Ops.CheckUpdate()
	}
	if v.applyUpdate.Clicked(gtx) && e.Snap.Update.CanInstall {
		e.Ops.ApplyUpdate()
	}
	if v.relaunch.Clicked(gtx) && e.Snap.Update.RestartPending {
		e.Ops.Relaunch()
	}
	if v.showKeys.Clicked(gtx) {
		e.Nav.Help = true
	}
	if v.openRepo.Clicked(gtx) {
		e.Ops.OpenURL(repositoryURL)
	}
}

func (v *View) layoutEngine(gtx layout.Context, e *env.Env) layout.Dimensions {
	engine := e.Snap.Host.Engine
	status := i18n.T("Ready")
	tone := model.ToneAlive
	detail := engine.Version
	if !engine.Ready {
		status = i18n.T("Not ready")
		tone = model.ToneAttention
		detail = e.Snap.Host.Setup.Hint
		if detail == "" {
			detail = i18n.T("Quickemu, QEMU and KVM are required.")
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.settingRow(gtx, e.Th, "Quickemu", detail, true, true, func(gtx layout.Context) layout.Dimensions {
				return kit.Claim(e.Th, appkit.Tone(tone), status)(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if engine.Ready {
				return layout.Dimensions{}
			}
			return sectionAction(gtx, e.Th, func(gtx layout.Context) layout.Dimensions {
				v.installEngine.Kind, v.installEngine.Icon, v.installEngine.Label = kit.PlaqueGold, icons.InstallDesktop, i18n.T("Install the engine")
				return v.installEngine.Layout(gtx, e.Th)
			})
		}),
	)
}

func (v *View) layoutGPU(gtx layout.Context, e *env.Env) layout.Dimensions {
	status := i18n.T("Unavailable")
	tone := model.ToneAttention
	detail := e.Snap.GPU.Blocker
	if e.Snap.GPU.Ready {
		status = i18n.T("Ready")
		tone = model.ToneAlive
		detail = i18n.T("GPU isolation and the passthrough guest are ready.")
	} else if detail == "" {
		detail = i18n.T("Set up GPU passthrough in Ryoku Hub before making a passthrough machine.")
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.settingRow(gtx, e.Th, status, detail, true, true, func(gtx layout.Context) layout.Dimensions {
				return kit.Flake(gtx, e.Th, appkit.Tone(tone), 1, 10)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return sectionAction(gtx, e.Th, func(gtx layout.Context) layout.Dimensions {
				v.openGPU.Small = true
				v.openGPU.Kind, v.openGPU.Icon, v.openGPU.Label = kit.PlaqueTonal, icons.Hub, i18n.T("Open GPU settings")
				return v.openGPU.Layout(gtx, e.Th)
			})
		}),
	)
}

func (v *View) layoutKeys(gtx layout.Context, e *env.Env) layout.Dimensions {
	count := len(e.Snap.Keys.Files) + len(e.Snap.Keys.Agent)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if count == 0 {
				return common.OnCard(e.Th, func(gtx layout.Context) layout.Dimensions {
					return wrapText(gtx, e.Th, e.Th.T.Body, e.Th.R.Fg2, i18n.T("No SSH keys found. Make an Ed25519 key to deploy to your servers."))
				})(gtx)
			}
			return column(gtx, count, 0, func(gtx layout.Context, index int) layout.Dimensions {
				if index < len(e.Snap.Keys.Files) {
					key := e.Snap.Keys.Files[index]
					return v.settingRow(gtx, e.Th, key.Comment, key.Path, index == 0, index == count-1, kit.Text(e.Th, e.Th.T.MonoSm, e.Th.R.Fg3, key.Fingerprint))
				}
				key := e.Snap.Keys.Agent[index-len(e.Snap.Keys.Files)]
				title := key.Comment
				if title == "" {
					title = i18n.T("Key in the SSH agent")
				}
				return v.settingRow(gtx, e.Th, title, key.Type, index == 0, index == count-1, kit.Text(e.Th, e.Th.T.MonoSm, e.Th.R.Fg3, key.Fingerprint))
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return sectionAction(gtx, e.Th, func(gtx layout.Context) layout.Dimensions {
				v.makeKey.Small = true
				v.makeKey.Kind, v.makeKey.Icon, v.makeKey.Label = kit.PlaqueTonal, icons.Key, i18n.T("Make a key")
				return v.makeKey.Layout(gtx, e.Th)
			})
		}),
	)
}

// settingsSection is one titled section: its rows on a slab in
// Lithic, the style's grouped rows elsewhere.
func settingsSection(gtx layout.Context, th *theme.Theme, title string, body layout.Widget) layout.Dimensions {
	return kit.SectionStyle{Title: title}.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		if th.Spec().Look.Layer {
			return body(gtx)
		}
		return appkit.Slab(gtx, th, body)
	})
}

// sectionAction sets a section's action apart from the rows above it.
func sectionAction(gtx layout.Context, th *theme.Theme, action layout.Widget) layout.Dimensions {
	return layout.Inset{Top: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, layout.Rigid(action))
	})
}

// settingRow lays one setting in its slab. Rows keep their own hover and
// focus state, so each title and detail keeps the same row from frame to
// frame; first and last are the ends of its group.
func (v *View) settingRow(gtx layout.Context, th *theme.Theme, title, detail string, first, last bool, control layout.Widget) layout.Dimensions {
	key := title + "\x00" + detail
	row := v.rows[key]
	if row == nil {
		row = new(kit.SettingRow)
		v.rows[key] = row
	}
	// a narrow pane has no room for words beside a row of choices
	row.Stacked = (title == i18n.T("Density") || title == i18n.T("Colour")) && gtx.Constraints.Max.X < gtx.Dp(440)
	row.Title, row.Detail, row.First, row.Last = title, detail, first, last
	return row.Layout(gtx, th, control)
}

func wrapText(gtx layout.Context, th *theme.Theme, style theme.TextStyle, color color.NRGBA, text string) layout.Dimensions {
	return kit.Label{Style: style, Color: color}.Layout(gtx, th, text)
}

func column(gtx layout.Context, count int, gap unit.Dp, cell func(layout.Context, int) layout.Dimensions) layout.Dimensions {
	y := 0
	width := gtx.Constraints.Min.X
	gapPixels := gtx.Dp(gap)
	for index := range count {
		childGTX := gtx
		childGTX.Constraints.Min.Y = 0
		macro := op.Record(gtx.Ops)
		dimensions := cell(childGTX, index)
		call := macro.Stop()
		offset := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		offset.Pop()
		y += dimensions.Size.Y
		if index+1 < count {
			y += gapPixels
		}
		width = max(width, dimensions.Size.X)
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}

func stringIndex(options []string, value string) int {
	for index, option := range options {
		if option == value {
			return index
		}
	}
	return 0
}

package create

import (
	"slices"
	"strconv"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

type catalogSetup struct {
	id                         catalogID
	release, edition           string
	matchRelease, matchEdition string
	releases, editions         catalogChoices
	instant                    *Instant
	scroll                     appkit.List
	create                     kit.Plaque
	pendingJob, jobSlug, err   string
	follow                     bool
}

func (d *catalogSetup) followJob(e *env.Env) {
	if d.pendingJob == "" {
		return
	}
	for _, job := range e.Snap.Jobs {
		if job.ID != d.pendingJob {
			continue
		}
		if job.State == model.JobFailed {
			d.err = job.Err
		} else if d.follow && job.Target != "" && job.State != model.JobCancelled {
			e.Nav.Select(job.Target)
		} else if job.State == model.JobRunning {
			return
		}
		d.pendingJob = ""
		return
	}
}

// A search for a particular release takes precedence over an earlier manual pick.
func (d *catalogSetup) current(entry catalogEntry) catalogEntry {
	if entry.id.source == installMedia && d.id == entry.id &&
		d.matchRelease == entry.release && d.matchEdition == entry.edition &&
		slices.Contains(entry.system.Releases, d.release) {
		entry.release, entry.edition = d.release, d.edition
	}
	return entry
}

func (d *catalogSetup) prepare(gtx layout.Context, e *env.Env, entry catalogEntry) {
	changed := d.id != entry.id
	if changed {
		d.scroll.ScrollTo(0)
		d.releases.reset(gtx)
		d.editions.reset(gtx)
		d.id = entry.id
	}
	if entry.id.source == cloudImages {
		d.instant.initialize(e)
		if d.instant.imageOS != entry.image.OS {
			d.instant.chooseImage(entry.image)
		}
		return
	}
	if changed || d.matchRelease != entry.release || d.matchEdition != entry.edition ||
		!slices.Contains(entry.system.Releases, d.release) {
		d.matchRelease, d.matchEdition = entry.release, entry.edition
		d.release, d.edition = entry.release, entry.edition
		if !changed {
			d.releases.reset(gtx)
			d.editions.reset(gtx)
		}
	}
	editions := entry.system.Editions[d.release]
	if !slices.Contains(editions, d.edition) {
		d.edition = build.DefaultEdition(entry.system, d.release)
	}
}

func (d *catalogSetup) Layout(gtx layout.Context, e *env.Env, entry catalogEntry, focus bool) layout.Dimensions {
	d.prepare(gtx, e, entry)
	cloud := entry.id.source == cloudImages
	submit := false
	if cloud {
		submit = consumeDraftSubmit(gtx, &d.instant.name, &d.instant.packages)
	}
	gtx.Constraints.Min.Y = 0
	dims := appkit.Card(gtx, e.Th, e.Th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(e.Th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return d.heading(gtx, e, entry) }),
				layout.Rigid(catalogRule(e)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = 0
					if !cloud {
						return d.installOptions(gtx, e, entry.system)
					}
					d.scroll.Clear = true
					return d.scroll.Layout(gtx, e.Th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
						return layout.UniformInset(e.Th.Sp.S1).Layout(gtx, func(gtx layout.Context) layout.Dimensions { return d.cloudFields(gtx, e) })
					})
				}),
				layout.Rigid(catalogRule(e)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return machineDefaults(gtx, e) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if cloud {
						return d.instant.createButton(gtx, e, submit, "Create and start")
					}
					return d.installAction(gtx, e, entry)
				}),
			)
		})
	})
	if focus {
		d.scroll.ScrollTo(0)
		switch {
		case cloud:
			d.instant.name.Focus(gtx)
		case len(entry.system.Releases) > 1:
			d.releases.focus(gtx, d.release)
		case len(entry.system.Editions[d.release]) > 1:
			d.editions.focus(gtx, d.edition)
		default:
			gtx.Execute(key.FocusCmd{Tag: &d.create.Clickable})
		}
	}
	return dims
}

func (d *catalogSetup) heading(gtx layout.Context, e *env.Env, entry catalogEntry) layout.Dimensions {
	subtitle := "Install media · " + d.release
	if d.edition != "" {
		subtitle += " · " + editionName(d.edition)
	}
	if entry.id.source == cloudImages {
		subtitle = "Cloud image · " + cloudSize(entry.image.Size)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
		layout.Rigid(catalogLogo(e, entry, 44, e.Th.R.Fg)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
				layout.Rigid(kit.Text(e.Th, e.Th.T.Section, e.Th.R.Fg, entry.name)),
				layout.Rigid(kit.Text(e.Th, e.Th.T.Detail, e.Th.R.Fg2, subtitle)),
			)
		}),
	)
}

func machineDefaults(gtx layout.Context, e *env.Env) layout.Dimensions {
	defaults := e.Snap.Settings.Defaults
	value := func(icon *widget.Icon, label, amount string) layout.FlexChild {
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
						layout.Rigid(appkit.Icon(e.Th, icon, 18, e.Th.R.Fg2)),
						layout.Flexed(1, kit.Text(e.Th, e.Th.T.Detail, e.Th.R.Fg2, label)),
					)
				}),
				layout.Rigid(kit.Text(e.Th, e.Th.T.Row, e.Th.R.Fg, amount)),
			)
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		value(icons.DeveloperBoard, "CPU", optionCount(defaults.Cores, "core")),
		value(icons.Dns, "Memory", strconv.Itoa(defaults.RAMGB)+" GB"),
		value(icons.HardDrive, "Disk", strconv.Itoa(defaults.DiskGB)+" GB"),
	)
}

func (d *catalogSetup) installOptions(gtx layout.Context, e *env.Env, system build.OS) layout.Dimensions {
	hasEditions := len(system.Editions[d.release]) > 0
	short := gtx.Constraints.Max.Y < gtx.Dp(245)
	gap := gtx.Dp(e.Th.Sp.S3)
	sideBySide := hasEditions && (short || gtx.Constraints.Max.X >= gtx.Dp(460))
	height := gtx.Constraints.Max.Y - gtx.Dp(64)
	if hasEditions && !sideBySide {
		height = (height - gap) / 2
	}
	compact := short || height < gtx.Dp(130)
	release := func(gtx layout.Context) layout.Dimensions {
		releases := catalogReleases(system)
		return d.releases.Layout(gtx, e, "Release", releases, d.release, build.DefaultRelease(system), height, compact, func(value string) {
			d.release = value
			d.edition = build.DefaultEdition(system, value)
			d.editions.reset(gtx)
		})
	}
	edition := func(gtx layout.Context) layout.Dimensions {
		label := "Edition"
		if system.OS == "windows" || system.OS == "windows-server" {
			label = "Language"
		}
		return d.editions.Layout(gtx, e, label, system.Editions[d.release], d.edition, "", height, compact, func(value string) { d.edition = value })
	}
	choices := func(gtx layout.Context) layout.Dimensions {
		if !hasEditions {
			return release(gtx)
		}
		if sideBySide {
			return layout.Flex{Axis: layout.Horizontal, Gap: gap}.Layout(gtx, layout.Flexed(1, release), layout.Flexed(1, edition))
		}
		return layout.Flex{Axis: layout.Vertical, Gap: gap}.Layout(gtx, layout.Rigid(release), layout.Rigid(edition))
	}
	note := wrappedCatalogText(e, "Start the machine after the download to run the installer.")
	if d.err != "" && d.jobSlug == system.OS {
		note = func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: e.Th.T.Detail, Color: e.Th.R.Jasper, MaxLines: 3}.Layout(gtx, e.Th, d.err)
		}
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gap}.Layout(gtx, layout.Rigid(choices), layout.Rigid(note))
}

func (d *catalogSetup) installAction(gtx layout.Context, e *env.Env, entry catalogEntry) layout.Dimensions {
	engine := e.Snap.Host.Engine.Quickget
	d.create.Small, d.create.Kind = true, kit.PlaqueGold
	d.create.Label, d.create.Icon = "Download and create", icons.Download
	if !engine {
		d.create.Label, d.create.Icon = "Install VM engine", nil
	}
	d.create.Busy = d.pendingJob != "" || (engine && d.release == "")
	if d.create.Clicked(gtx) {
		if engine {
			d.err, d.jobSlug = "", entry.id.slug
			d.pendingJob = e.Ops.Create(entry.id.slug, d.release, d.edition)
			d.follow = true
			d.create.Busy = d.pendingJob != ""
		} else {
			e.Ops.InstallEngine()
		}
	}
	return d.create.Layout(gtx, e.Th)
}

func (d *catalogSetup) cloudFields(gtx layout.Context, e *env.Env) layout.Dimensions {
	hint := "Starts headless. Connect over SSH as ryoku using your key."
	engine := e.Snap.Host.Engine
	if engine.Quickemu && engine.QEMU && !engine.KVM {
		hint = "Enable KVM and allow access to /dev/kvm to start this machine."
	}
	children := []layout.FlexChild{layout.Rigid(wrappedCatalogText(e, hint))}
	if d.instant.disposable.Value {
		children = append(children, layout.Rigid(wrappedCatalogText(e, "Disposable deletes this machine when it stops.")))
	}
	if d.instant.sealed.Value {
		children = append(children, layout.Rigid(wrappedCatalogText(e, "Sealed saves a snapshot you can roll back to.")))
	}
	return d.instant.fields(gtx, e, children)
}

func wrappedCatalogText(e *env.Env, value string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return kit.Label{Style: e.Th.T.Body, Color: e.Th.R.Fg2, MaxLines: 3}.Layout(gtx, e.Th, value)
	}
}

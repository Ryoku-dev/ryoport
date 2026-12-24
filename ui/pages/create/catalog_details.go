package create

import (
	"image"
	"slices"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type catalogSetup struct {
	id                         catalogID
	release, edition           string
	matchRelease, matchEdition string
	releases, editions         catalogChoices
	name                       kit.TextField
	nameValidation             fieldValidation
	size                       sizeFields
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
		d.name.SetText("")
		d.nameValidation.reset()
		d.size.reset() // four gigabytes for Alpine are not a wish for Windows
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
	} else {
		submit = consumeDraftSubmit(gtx, &d.name)
	}
	gtx.Constraints.Min.Y = 0
	dims := appkit.Card(gtx, e.Th, e.Th.Cut.Mid, func(gtx layout.Context) layout.Dimensions {
		side := gtx.Dp(260)
		mark := op.Offset(image.Pt(gtx.Constraints.Max.X-side, 0)).Push(gtx.Ops)
		room := gtx
		room.Constraints = layout.Exact(image.Pt(side, side))
		common.Faint(room, e.Th, 0, func(size unit.Dp) layout.Widget { return catalogLogo(e, entry, size, e.Th.R.Fg) })
		mark.Pop()
		return layout.UniformInset(e.Th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return d.heading(gtx, e, entry) }),
				layout.Rigid(catalogRule(e)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = 0
					d.scroll.Clear = true
					return d.scroll.Layout(gtx, e.Th, 1, func(gtx layout.Context, _ int) layout.Dimensions {
						return layout.UniformInset(e.Th.Sp.S1).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							if cloud {
								return d.cloudFields(gtx, e)
							}
							return d.installOptions(gtx, e, entry.system)
						})
					})
				}),
				layout.Rigid(catalogRule(e)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if cloud {
						return d.instant.createButton(gtx, e, submit, i18n.T("Create and start"))
					}
					return d.installAction(gtx, e, entry, submit)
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
			d.releases.focus(gtx)
		case len(entry.system.Editions[d.release]) > 1:
			d.editions.focus(gtx)
		default:
			gtx.Execute(key.FocusCmd{Tag: &d.create.Clickable})
		}
	}
	return dims
}

func (d *catalogSetup) heading(gtx layout.Context, e *env.Env, entry catalogEntry) layout.Dimensions {
	subtitle := i18n.Tf("Installer, %s", d.release)
	if d.edition != "" {
		subtitle += ", " + editionName(d.edition)
	}
	if entry.id.source == cloudImages {
		subtitle = i18n.Tf("Cloud image, %s", cloudSize(entry.image.Size))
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

// installOptions are a machine's release, edition, name and size.
func (d *catalogSetup) installOptions(gtx layout.Context, e *env.Env, system build.OS) layout.Dimensions {
	gap := gtx.Dp(e.Th.Sp.S3)
	release := func(gtx layout.Context) layout.Dimensions {
		return d.releases.Layout(gtx, e, i18n.T("Release"), catalogReleases(system), d.release, build.DefaultRelease(system), func(value string) {
			d.release = value
			d.edition = build.DefaultEdition(system, value)
			d.editions.reset(gtx)
		})
	}
	edition := func(gtx layout.Context) layout.Dimensions {
		label := i18n.T("Edition")
		if system.OS == "windows" || system.OS == "windows-server" {
			label = i18n.T("Language")
		}
		return d.editions.Layout(gtx, e, label, system.Editions[d.release], d.edition, "", func(value string) { d.edition = value })
	}
	choices := func(gtx layout.Context) layout.Dimensions {
		if len(system.Editions[d.release]) == 0 {
			return release(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Gap: gap}.Layout(gtx, layout.Flexed(1, release), layout.Flexed(1, edition))
	}
	d.nameValidation.update(gtx, &d.name)
	name := func(gtx layout.Context) layout.Dimensions {
		d.name.Label, d.name.Placeholder, d.name.Help, d.name.Error = i18n.T("Name"), build.CatalogueName(system.OS, d.release, d.edition), i18n.T("Leave it empty to use this name."), ""
		if text := strings.TrimSpace(d.name.Text()); text != "" && d.nameValidation.show(false) {
			d.name.Error = nameError(text)
		}
		return d.name.Layout(gtx, e.Th)
	}
	children := []layout.FlexChild{
		layout.Rigid(choices),
		layout.Rigid(name),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return d.size.Layout(gtx, e) }),
		layout.Rigid(wrappedCatalogText(e, i18n.T("Start the machine after the download to run the installer."))),
	}
	if d.err != "" && d.jobSlug == system.OS {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: e.Th.T.Detail, Color: e.Th.R.Jasper, MaxLines: 4}.Layout(gtx, e.Th, d.err)
		}))
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gap}.Layout(gtx, children...)
}

func (d *catalogSetup) installAction(gtx layout.Context, e *env.Env, entry catalogEntry, submit bool) layout.Dimensions {
	engine := e.Snap.Host.Engine.Quickget
	d.create.Small, d.create.Kind = true, kit.PlaqueGold
	d.create.Label, d.create.Icon = i18n.T("Download and create"), icons.Download
	if !engine {
		d.create.Label, d.create.Icon = i18n.T("Install VM engine"), nil
	}
	d.create.Busy = d.pendingJob != "" || (engine && d.release == "")
	name := strings.TrimSpace(d.name.Text())
	invalid := name != "" && nameError(name) != ""
	if d.create.Clicked(gtx) || submit && !d.create.Busy && !invalid {
		if engine {
			d.err, d.jobSlug = "", entry.id.slug
			d.pendingJob = e.Ops.Create(build.CreateOptions{OS: entry.id.slug, Release: d.release, Edition: d.edition, Name: name, Size: d.size.size()})
			d.follow = true
			d.create.Busy = d.pendingJob != ""
		} else {
			e.Ops.InstallEngine()
		}
	}
	if invalid {
		gtx = gtx.Disabled()
	}
	return d.create.Layout(gtx, e.Th)
}

func (d *catalogSetup) cloudFields(gtx layout.Context, e *env.Env) layout.Dimensions {
	hint := i18n.T("Ready in about a minute, without a desktop. Open a terminal in it over SSH; Ryoport sets up the key.")
	engine := e.Snap.Host.Engine
	if engine.Quickemu && engine.QEMU && !engine.KVM {
		hint = i18n.T("Enable KVM and allow access to /dev/kvm to start this machine.")
	}
	children := []layout.FlexChild{layout.Rigid(wrappedCatalogText(e, hint))}
	if d.instant.disposable.Value {
		children = append(children, layout.Rigid(wrappedCatalogText(e, i18n.T("Everything written in the first run is thrown away when it stops."))))
	}
	if d.instant.sealed.Value {
		children = append(children, layout.Rigid(wrappedCatalogText(e, i18n.T("Sealed keeps a clean copy you can go back to in one click."))))
	}
	return d.instant.fields(gtx, e, children)
}

func wrappedCatalogText(e *env.Env, value string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return kit.Label{Style: e.Th.T.Body, Color: e.Th.R.Fg2, MaxLines: 3}.Layout(gtx, e.Th, value)
	}
}

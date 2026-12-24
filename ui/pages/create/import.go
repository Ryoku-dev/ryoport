package create

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

var guestLabels = []string{"Linux", "Windows", i18n.T("Other")}
var guestValues = []string{"linux", "windows", "other"}

// Import is the draft for a machine installed from local ISO media.
type Import struct {
	pane           common.Pane
	header         common.Header
	iso            kit.TextField
	name           kit.TextField
	size           sizeFields
	guest          kit.Picker
	browse         kit.Plaque
	importISO      kit.Plaque
	cancel         kit.Plaque
	guestOS        string
	guestPicked    bool
	suggested      string
	fileErr        string
	file           filePreview
	focusFirst     bool
	submitted      bool
	isoValidation  fieldValidation
	nameValidation fieldValidation
}

func NewImport() *Import {
	p := &Import{guestOS: "linux", focusFirst: true}
	p.iso.Mono = true
	return p
}

// reset empties the form for the next machine.
func (p *Import) reset() {
	*p = Import{guestOS: "linux", focusFirst: true, header: p.header}
	p.iso.Mono = true
}

// suggest names the machine after its ISO and guesses the guest from it, until
// the reader names it or picks one.
func (p *Import) suggest() {
	base := filepath.Base(strings.TrimSpace(p.iso.Text()))
	if isoError(base) != "" {
		return
	}
	name := strings.Trim(notNameRune.ReplaceAllString(strings.TrimSuffix(base, filepath.Ext(base)), "-"), "-.")
	if text := p.name.Text(); name != p.suggested && (text == "" || text == p.suggested) {
		p.name.SetText(name)
		p.suggested = name
	}
	if !p.guestPicked {
		p.guestOS = "linux"
		if lower := strings.ToLower(base); strings.HasPrefix(lower, "win") || strings.Contains(lower, "windows") {
			p.guestOS = "windows"
		}
	}
}

var notNameRune = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// system is the catalogue's name for what the ISO holds, which gives the
// machine its logo: the longest one the file name starts with.
func (p *Import) system(e *env.Env) string {
	file := strings.ToLower(filepath.Base(strings.TrimSpace(p.iso.Text())))
	best := p.guestOS
	found := 0
	for slug := range e.Snap.Catalog.Logos {
		if len(slug) > found && strings.HasPrefix(file, slug) {
			best, found = slug, len(slug)
		}
	}
	return best
}

func isoError(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return i18n.T("Choose an ISO file.")
	}
	if !strings.EqualFold(filepath.Ext(path), ".iso") {
		return i18n.T("Choose a file ending in .iso.")
	}
	return ""
}

func (p *Import) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if p.browse.Clicked(gtx) {
		if e.Files == nil {
			p.fileErr = i18n.T("The file picker is not available. Enter the ISO path instead.")
		} else {
			e.Files.ChooseFile([]string{".iso"}, func(path string, err error) {
				if err != nil {
					p.fileErr = i18n.Tf("The ISO could not be chosen: %v", err)
					return
				}
				p.fileErr = ""
				p.iso.SetText(path)
				p.file.refresh(e, path)
			})
		}
	}
	submitted := consumeDraftSubmit(gtx, &p.iso, &p.name)
	p.size.prepare(e)
	p.file.refresh(e, p.iso.Text())
	p.suggest()
	header := func(gtx layout.Context) layout.Dimensions {
		return p.header.Layout(gtx, e, common.HeaderContent{
			Tone:    model.ToneIdle,
			Mark:    draftMark(e, p.system(e), i18n.T("From an ISO"), icons.Album),
			Name:    i18n.T("From an ISO"),
			Outline: -1,
			Proof:   []common.Span{{Text: i18n.T("Make a local machine from installation media you choose.")}},
			Acts: func(gtx layout.Context) layout.Dimensions {
				return p.actions(gtx, e, submitted)
			},
		})
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return kit.DraftColumns(gtx, e.Th, p.body(e), p.aside(e))
	}
	return p.pane.Layout(gtx, e, header, nil, 0, body)
}

func (p *Import) body(e *env.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p.isoValidation.update(gtx, &p.iso)
		p.nameValidation.update(gtx, &p.name)
		isoErr, machineErr := p.fileErr, ""
		if p.isoValidation.show(p.submitted) && isoErr == "" {
			isoErr = isoError(p.iso.Text())
		}
		if p.nameValidation.show(p.submitted) {
			machineErr = nameError(p.name.Text())
		}
		isoRow := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					p.iso.Label, p.iso.Placeholder, p.iso.Help, p.iso.Error = "ISO", "/path/to/system.iso", i18n.T("Choose local installation media."), isoErr
					dims := p.iso.Layout(gtx, e.Th)
					if p.focusFirst {
						gtx.Execute(key.FocusCmd{Tag: &p.iso.Editor})
						p.focusFirst = false
					}
					return dims
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					// Level with the 44 dp box under the field's caption,
					// not with the help line below it.
					top := gtx.Sp(e.Th.T.Caption.Line) + gtx.Dp(6)
					return layout.Inset{Top: unit.Dp(gtx.Metric.PxToDp(top))}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						p.browse.Kind, p.browse.Icon, p.browse.Label = kit.PlaqueTonal, icons.Album, i18n.T("Choose")
						return p.browse.Layout(gtx, e.Th)
					})
				}),
			)
		}
		nameField := func(gtx layout.Context) layout.Dimensions {
			p.name.Label, p.name.Placeholder, p.name.Help, p.name.Error = i18n.T("Name"), "my-machine", i18n.T("Used for the machine and its files."), machineErr
			return p.name.Layout(gtx, e.Th)
		}
		guestIndex := stringIndex(guestValues, p.guestOS)
		guestPicker := func(gtx layout.Context) layout.Dimensions {
			dims := p.guest.Layout(gtx, e.Th, i18n.T("System on it"), guestLabels, guestIndex)
			if index, changed := p.guest.Changed(gtx); changed && index >= 0 && index < len(guestValues) {
				p.guestOS, p.guestPicked = guestValues[index], true
			}
			return dims
		}
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
			layout.Rigid(isoRow),
			layout.Rigid(nameField),
			layout.Rigid(fullWidth(guestPicker)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.size.Layout(gtx, e) }),
		)
	}
}

func (p *Import) actions(gtx layout.Context, e *env.Env, submitted bool) layout.Dimensions {
	if p.importISO.Clicked(gtx) || submitted {
		p.submitted = true
		if nameError(p.name.Text()) == "" && isoError(p.iso.Text()) == "" && p.fileErr == "" {
			name := p.name.Text()
			e.Ops.Import(name, strings.TrimSpace(p.iso.Text()), p.guestOS, p.system(e), p.size.size())
			p.reset()
			e.Nav.Select(model.NewID(model.KindMachine, name))
		}
	}
	if p.cancel.Clicked(gtx) {
		p.reset()
		e.Nav.CloseDraft()
	}
	return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			p.importISO.Small = true
			p.importISO.Kind, p.importISO.Icon, p.importISO.Label = kit.PlaqueGold, icons.Add, i18n.T("Create machine")
			if nameError(p.name.Text()) != "" || isoError(p.iso.Text()) != "" {
				gtx = gtx.Disabled()
			}
			return p.importISO.Layout(gtx, e.Th)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			p.cancel.Small = true
			p.cancel.Kind, p.cancel.Icon, p.cancel.Label = kit.PlaqueQuiet, icons.Close, i18n.T("Cancel")
			return p.cancel.Layout(gtx, e.Th)
		}),
	)
}

func (p *Import) aside(e *env.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		isoName := p.file.name
		isoSize := p.file.size
		if isoName == "" {
			isoName = i18n.T("Not chosen")
			isoSize = i18n.T("Not available")
		}
		if isoSize == "" {
			isoSize = i18n.T("Not available")
		}
		guest := p.guestOS
		if index := stringIndex(guestValues, p.guestOS); index >= 0 && index < len(guestLabels) {
			guest = guestLabels[index]
		}
		size := p.size.size()
		return kit.Aside(gtx, e.Th, i18n.T("What happens"),
			kit.AsideFact(e.Th, "ISO", isoName),
			kit.AsideFact(e.Th, i18n.T("File size"), isoSize),
			kit.AsideFact(e.Th, i18n.T("System"), guest),
			kit.AsideFact(e.Th, i18n.T("Size"), machineSize(size.Cores, size.RAMGB, size.DiskGB)),
			kit.AsideFact(e.Th, i18n.T("Folder"), machineFolder(p.name.Text())),
			kit.AsideNote(e.Th, i18n.T("After creation, Start boots the machine from this ISO.")),
		)
	}
}

package passthrough

import (
	"path/filepath"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	backend "github.com/ryoku-dev/ryoport/internal/passthrough"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// Draft creates a GPU-passthrough guest from an install ISO.
type Draft struct {
	pane   common.Pane
	header common.Header
	oses   kit.Filters

	name kit.TextField
	iso  kit.TextField
	os   string
	disk kit.Stepper
	ram  kit.Stepper

	browse kit.Plaque
	create kit.Plaque
	cancel kit.Plaque
	gpu    kit.Plaque

	initialized bool
	focusFirst  bool
	fileError   string
	validation  struct {
		name passthroughFieldValidation
		iso  passthroughFieldValidation
	}
}

func NewDraft() *Draft {
	d := &Draft{os: "windows"}
	d.name.SingleLine = true
	d.iso.SingleLine = true
	d.iso.Mono = true
	d.disk = kit.Stepper{Value: 64, Min: 16, Max: 1024, Step: 8}
	d.ram = kit.Stepper{Value: 16, Min: 2, Max: 128, Step: 1}
	return d
}

func (d *Draft) initialize() {
	if d.initialized {
		return
	}
	d.initialized = true
	d.name.SetText("")
	d.iso.SetText("")
	d.os = "windows"
	d.disk.Value = 64
	d.ram.Value = 16
	d.fileError = ""
	d.validation.name.reset(d.name.Text())
	d.validation.iso.reset(d.iso.Text())
	d.focusFirst = true
}

func (d *Draft) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Snap == nil || e.Nav == nil || e.Ops == nil || e.Nav.Draft.Kind != env.DraftPassthrough {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	d.initialize()
	submitted := consumePassthroughSubmit(gtx, &d.name, &d.iso)
	options := backend.CreateOptions{
		Name:   strings.TrimSpace(d.name.Text()),
		ISO:    strings.TrimSpace(d.iso.Text()),
		OS:     d.os,
		DiskGB: d.disk.Value,
		RAMMB:  d.ram.Value * 1024,
	}
	errs := validatePassthroughDraft(options)
	if d.fileError != "" {
		errs.ISO = d.fileError
	}
	d.observeValidation(gtx)
	visibleErrs := passthroughDraftErrors{
		Name: d.validation.name.visible(errs.Name),
		ISO:  d.validation.iso.visible(errs.ISO),
		OS:   errs.OS,
		Disk: errs.Disk,
		RAM:  errs.RAM,
	}
	if d.fileError != "" {
		visibleErrs.ISO = d.fileError
	}
	header := func(gtx layout.Context) layout.Dimensions {
		return d.header.Layout(gtx, e, common.HeaderContent{
			Tone:    model.ToneIdle,
			Mark:    common.Mark(e, model.Resource{Kind: model.KindPassthrough, Name: i18n.T("Passthrough machine")}, 44, e.Th.R.Fg),
			Name:    i18n.T("New passthrough machine"),
			Outline: -1,
			Proof:   []common.Span{{Text: i18n.T("Install a guest that owns the GPU and opens through Looking Glass.")}},
			Acts: func(gtx layout.Context) layout.Dimensions {
				return d.actions(gtx, e, options, errs, submitted)
			},
		})
	}
	form := func(gtx layout.Context) layout.Dimensions {
		if !e.Snap.GPU.Ready {
			return d.blocker(gtx, e)
		}
		return d.form(gtx, e, visibleErrs)
	}
	aside := func(gtx layout.Context) layout.Dimensions {
		return kit.Aside(gtx, e.Th, i18n.T("Before it starts"),
			kit.AsideFact(e.Th, i18n.T("GPU passthrough"), passthroughGPUFact(e.Snap.GPU)),
			kit.AsideNote(e.Th, i18n.T("Ryoku Hub creates and owns this passthrough machine.")),
		)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return kit.DraftColumns(gtx, e.Th, form, aside)
	}
	return d.pane.Layout(gtx, e, header, nil, 0, body)
}

func (d *Draft) actions(gtx layout.Context, e *env.Env, options backend.CreateOptions, errs passthroughDraftErrors, submitted bool) layout.Dimensions {
	createClicked := d.create.Clicked(gtx)
	// Create uses full validation and stays disabled; field errors wait until an edited field loses focus.
	if e.Snap.GPU.Ready && !errs.Any() && (createClicked || submitted) {
		e.Ops.CreatePassthrough(options)
		e.Nav.CloseDraft()
		d.initialized = false
	}
	if d.cancel.Clicked(gtx) {
		e.Nav.CloseDraft()
		d.initialized = false
	}
	return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			buttonGTX := gtx
			if !e.Snap.GPU.Ready || errs.Any() {
				buttonGTX = gtx.Disabled()
			}
			d.create.Small = true
			d.create.Kind, d.create.Icon, d.create.Label = kit.PlaqueGold, icons.Add, i18n.T("Create")
			return d.create.Layout(buttonGTX, e.Th)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d.cancel.Small = true
			d.cancel.Kind, d.cancel.Icon, d.cancel.Label = kit.PlaqueTonal, icons.Close, i18n.T("Cancel")
			return d.cancel.Layout(gtx, e.Th)
		}),
	)
}

func (d *Draft) blocker(gtx layout.Context, e *env.Env) layout.Dimensions {
	if d.gpu.Clicked(gtx) {
		e.Ops.OpenHubGPU()
	}
	message := strings.TrimSpace(e.Snap.GPU.Blocker)
	if message == "" {
		message = i18n.T("Finish GPU passthrough setup in Ryoku Hub before creating this machine.")
	}
	d.gpu.Kind, d.gpu.Icon, d.gpu.Label = kit.PlaqueGold, icons.Tune, i18n.T("Open GPU settings")
	return kit.Empty{Icon: icons.Tune, Title: i18n.T("GPU passthrough needs setup"), Body: message, Actions: []*kit.Plaque{&d.gpu}}.Layout(gtx, e.Th)
}

func (d *Draft) form(gtx layout.Context, e *env.Env, errs passthroughDraftErrors) layout.Dimensions {
	if selected, ok := d.oses.Changed(); ok {
		if selected == 0 {
			d.os = "windows"
		} else {
			d.os = "linux"
		}
	}
	if d.browse.Clicked(gtx) && e.Files != nil {
		d.fileError = ""
		e.Files.ChooseFile([]string{".iso"}, func(path string, err error) {
			if err != nil {
				d.fileError = i18n.T("The ISO could not be opened. Choose it again.")
				return
			}
			if path != "" {
				d.iso.SetText(path)
				d.fileError = ""
			}
		})
	}
	selectedOS := 0
	if d.os == "linux" {
		selectedOS = 1
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(common.SectionTitle(e.Th, i18n.T("Install media"), nil)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dims := layoutPassthroughField(gtx, &d.validation.name, &d.name, errs.Name, func(errText string) layout.Dimensions {
					d.name.Label, d.name.Placeholder, d.name.Help, d.name.Error = i18n.T("Name"), "win11-gpu", i18n.T("Letters, digits, hyphens, and underscores."), errText
					return d.name.Layout(gtx, e.Th)
				})
				if d.focusFirst {
					gtx.Execute(key.FocusCmd{Tag: &d.name.Editor})
					d.focusFirst = false
				}
				return dims
			}),
			layout.Rigid(layout.Spacer{Height: e.Th.Sp.S3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layoutPassthroughField(gtx, &d.validation.iso, &d.iso, errs.ISO, func(errText string) layout.Dimensions {
					d.iso.Label, d.iso.Placeholder, d.iso.Help, d.iso.Error = "ISO", "/path/to/windows.iso", i18n.T("Choose an install ISO on this computer."), errText
					return d.iso.Layout(gtx, e.Th)
				})
			}),
			layout.Rigid(layout.Spacer{Height: e.Th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d.browse.Kind, d.browse.Icon, d.browse.Label = kit.PlaqueTonal, icons.FolderOpen, i18n.T("Choose ISO")
				return d.browse.Layout(gtx, e.Th)
			}),
			layout.Rigid(layout.Spacer{Height: e.Th.Sp.S4}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d.oses.Labels, d.oses.Counts, d.oses.Selected = []string{"Windows", "Linux"}, nil, selectedOS
				return d.oses.Layout(gtx, e.Th)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if errs.OS == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: e.Th.T.Caption, Color: e.Th.R.Jasper}.Layout(gtx, e.Th, errs.OS)
				})
			}),
			layout.Rigid(layout.Spacer{Height: e.Th.Sp.S5}.Layout),
			layout.Rigid(common.SectionTitle(e.Th, i18n.T("Hardware"), nil)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return passthroughFieldPair(gtx, e,
					func(gtx layout.Context) layout.Dimensions {
						return stepperRow(gtx, e, i18n.T("Disk"), &d.disk, "GB", errs.Disk)
					},
					func(gtx layout.Context) layout.Dimensions {
						return stepperRow(gtx, e, i18n.T("Memory"), &d.ram, "GB", errs.RAM)
					},
				)
			}),
		)
	}(gtx)
}

func passthroughFieldPair(gtx layout.Context, e *env.Env, first, second layout.Widget) layout.Dimensions {
	if gtx.Constraints.Max.X < gtx.Dp(unit.Dp(520)) {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
			layout.Rigid(first),
			layout.Rigid(second),
		)
	}
	return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
		layout.Flexed(1, first),
		layout.Flexed(1, second),
	)
}

func passthroughGPUFact(readiness backend.Readiness) string {
	if readiness.Ready {
		return i18n.T("Ready")
	}
	if blocker := strings.TrimSpace(readiness.Blocker); blocker != "" {
		return blocker
	}
	return i18n.T("Finish GPU passthrough setup in Ryoku Hub.")
}

func layoutPassthroughField(gtx layout.Context, state *passthroughFieldValidation, field *kit.TextField, errText string, widget func(string) layout.Dimensions) layout.Dimensions {
	state.observeField(gtx, field)
	dims := widget(state.visible(errText))
	state.observeField(gtx, field)
	return dims
}

type passthroughFieldValidation struct {
	last                  string
	edited, focused, show bool
}

func (v *passthroughFieldValidation) reset(value string) {
	*v = passthroughFieldValidation{last: value}
}

func (v *passthroughFieldValidation) observe(value string, focused bool) bool {
	wasVisible := v.show
	if value != v.last {
		v.last = value
		v.edited = true
	}
	if v.focused && !focused && v.edited {
		v.show = true
	}
	v.focused = focused
	return !wasVisible && v.show
}

func (v *passthroughFieldValidation) observeField(gtx layout.Context, field *kit.TextField) {
	if v.observe(field.Text(), gtx.Focused(&field.Editor)) {
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (v passthroughFieldValidation) visible(errText string) string {
	if v.show {
		return errText
	}
	return ""
}

func (d *Draft) observeValidation(gtx layout.Context) {
	d.validation.name.observeField(gtx, &d.name)
	d.validation.iso.observeField(gtx, &d.iso)
}

func consumePassthroughSubmit(gtx layout.Context, fields ...*kit.TextField) bool {
	submitted := false
	for _, field := range fields {
		field.Submit = true
		for {
			event, ok := field.Update(gtx)
			if !ok {
				break
			}
			if _, ok := event.(widget.SubmitEvent); ok {
				submitted = true
			}
		}
	}
	return submitted || appkit.Saved(gtx)
}

func stepperRow(gtx layout.Context, e *env.Env, label string, stepper *kit.Stepper, suffix, errText string) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: e.Th.T.Body, Color: e.Th.R.Fg}.Layout(gtx, e.Th, label)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						stepper.Unit = suffix
						return stepper.Layout(gtx, e.Th)
					})
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if errText == "" {
				return layout.Dimensions{}
			}
			return kit.Label{Style: e.Th.T.Caption, Color: e.Th.R.Jasper}.Layout(gtx, e.Th, errText)
		}),
	)
}

type passthroughDraftErrors struct {
	Name string
	ISO  string
	OS   string
	Disk string
	RAM  string
}

func (e passthroughDraftErrors) Any() bool {
	return e.Name != "" || e.ISO != "" || e.OS != "" || e.Disk != "" || e.RAM != ""
}

func validatePassthroughDraft(options backend.CreateOptions) passthroughDraftErrors {
	var errs passthroughDraftErrors
	if options.Name == "" {
		errs.Name = i18n.T("Enter a machine name.")
	} else {
		for _, r := range options.Name {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
				continue
			}
			errs.Name = i18n.T("Use only letters, digits, hyphens, or underscores.")
			break
		}
	}
	if !filepath.IsAbs(options.ISO) {
		errs.ISO = i18n.T("Choose an ISO using its absolute path.")
	}
	if options.OS != "windows" && options.OS != "linux" {
		errs.OS = i18n.T("Choose Windows or Linux.")
	}
	if options.DiskGB < 16 || options.DiskGB > 1024 {
		errs.Disk = i18n.T("Disk size must be from 16 to 1024 GB.")
	}
	if options.RAMMB < 2*1024 || options.RAMMB > 128*1024 || options.RAMMB%1024 != 0 {
		errs.RAM = i18n.T("Memory must be a whole number of GB from 2 to 128 GB.")
	}
	return errs
}

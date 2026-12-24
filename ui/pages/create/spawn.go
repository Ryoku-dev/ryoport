package create

import (
	"gioui.org/layout"
	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// Spawn is the draft for copying a prepared template.
type Spawn struct {
	pane           common.Pane
	header         common.Header
	template       kit.Picker
	name           kit.TextField
	start          kit.Toggle
	disposable     kit.Toggle
	make           kit.Plaque
	cancel         kit.Plaque
	templateName   string
	templateFile   filePreview
	initialized    bool
	focusFirst     bool
	submitted      bool
	nameValidation fieldValidation
}

func NewSpawn() *Spawn { return &Spawn{} }

func (p *Spawn) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	p.initialize(e)
	submitted := consumeDraftSubmit(gtx, &p.name)
	template, _ := findTemplate(e.Snap.Catalog.Templates, p.templateName)
	p.templateFile.refresh(e, template.Base)
	header := func(gtx layout.Context) layout.Dimensions {
		return p.header.Layout(gtx, e, common.HeaderContent{
			Tone:    model.ToneIdle,
			Mark:    draftMark(e, template.OS, template.Name, icons.ContentCopy),
			Name:    i18n.T("From a template"),
			Outline: -1,
			Proof:   []common.Span{{Text: i18n.T("A new machine that starts out as a copy of a template.")}},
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

func (p *Spawn) initialize(e *env.Env) {
	if p.initialized || len(e.Snap.Catalog.Templates) == 0 {
		return
	}
	p.initialized = true
	p.templateName = e.Nav.Draft.Seed
	if _, ok := findTemplate(e.Snap.Catalog.Templates, p.templateName); !ok {
		p.templateName = e.Snap.Catalog.Templates[0].Name
	}
	p.name.SetText(p.templateName + "-copy")
	p.focusFirst = true
}

func (p *Spawn) body(e *env.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p.nameValidation.update(gtx, &p.name)
		templates := e.Snap.Catalog.Templates
		if len(templates) == 0 {
			return kit.Empty{Icon: icons.ContentCopy, Title: i18n.T("No templates yet"), Body: i18n.T("Make a template from a stopped machine first.")}.Layout(gtx, e.Th)
		}
		options := make([]string, len(templates))
		selected := 0
		for i, template := range templates {
			options[i] = template.Name
			if template.Name == p.templateName {
				selected = i
			}
		}
		templatePicker := func(gtx layout.Context) layout.Dimensions {
			dims := p.template.Layout(gtx, e.Th, i18n.T("Template"), options, selected)
			if p.focusFirst {
				p.template.Focus(gtx)
				p.focusFirst = false
			}
			if index, changed := p.template.Changed(gtx); changed && index >= 0 && index < len(templates) {
				oldDefault := p.templateName + "-copy"
				p.templateName = templates[index].Name
				if p.name.Text() == "" || p.name.Text() == oldDefault {
					p.name.SetText(p.templateName + "-copy")
				}
			}
			return dims
		}
		nameErr := ""
		if p.nameValidation.show(p.submitted) {
			nameErr = nameError(p.name.Text())
		}
		nameField := func(gtx layout.Context) layout.Dimensions {
			p.name.Label, p.name.Placeholder, p.name.Help, p.name.Error = i18n.T("Name"), "template-copy", i18n.T("The template itself does not change."), nameErr
			return p.name.Layout(gtx, e.Th)
		}
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx,
			layout.Rigid(fullWidth(templatePicker)),
			layout.Rigid(nameField),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				p.start.Label = i18n.T("Start it now")
				return p.start.Layout(gtx, e.Th)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !p.start.Value {
					gtx, p.disposable.Value = gtx.Disabled(), false
				}
				p.disposable.Label = i18n.T("Throw away what this first run writes")
				return p.disposable.Layout(gtx, e.Th)
			}),
		)
	}
}

func (p *Spawn) actions(gtx layout.Context, e *env.Env, submitted bool) layout.Dimensions {
	if p.make.Clicked(gtx) || submitted {
		p.submitted = true
		if nameError(p.name.Text()) == "" && p.templateName != "" {
			name := p.name.Text()
			e.Ops.Spawn(build.SpawnOptions{Template: p.templateName, Name: name, Start: p.start.Value, Disposable: p.disposable.Value})
			p.submitted = false
			p.nameValidation.reset()
			p.initialized = false
			p.templateFile = filePreview{}
			e.Nav.Select(model.NewID(model.KindMachine, name))
		}
	}
	if p.cancel.Clicked(gtx) {
		p.submitted = false
		p.nameValidation.reset()
		p.initialized = false
		p.templateFile = filePreview{}
		e.Nav.CloseDraft()
	}
	return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			p.make.Small = true
			p.make.Kind, p.make.Icon, p.make.Label = kit.PlaqueGold, icons.ContentCopy, i18n.T("Create machine")
			return p.make.Layout(gtx, e.Th)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			p.cancel.Small = true
			p.cancel.Kind, p.cancel.Icon, p.cancel.Label = kit.PlaqueQuiet, icons.Close, i18n.T("Cancel")
			return p.cancel.Layout(gtx, e.Th)
		}),
	)
}

func (p *Spawn) aside(e *env.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		template, _ := findTemplate(e.Snap.Catalog.Templates, p.templateName)
		p.templateFile.refresh(e, template.Base)
		templateName := template.Name
		if templateName == "" {
			templateName = i18n.T("None")
		}
		templateOS := template.OS
		for _, image := range e.Snap.Catalog.Cloud {
			if image.OS == template.OS {
				templateOS = image.Name
				break
			}
		}
		if templateOS == template.OS {
			for _, system := range e.Snap.Catalog.OS {
				if system.OS == template.OS {
					templateOS = system.Name
					break
				}
			}
		}
		if templateOS == "" {
			templateOS = i18n.T("Unknown")
		}
		templateSize := p.templateFile.size
		if templateSize == "" {
			templateSize = i18n.T("Unavailable")
		}
		starts := i18n.T("When you start it")
		if p.start.Value {
			starts = i18n.T("As soon as it is ready")
		}
		return kit.Aside(gtx, e.Th, i18n.T("What you will get"),
			kit.AsideFact(e.Th, i18n.T("Template"), templateName),
			kit.AsideFact(e.Th, i18n.T("OS"), templateOS),
			kit.AsideFact(e.Th, i18n.T("Size"), templateSize),
			kit.AsideFact(e.Th, i18n.T("Starts"), starts),
			kit.AsideFact(e.Th, i18n.T("Folder"), machineFolder(p.name.Text())),
		)
	}
}

func findTemplate(templates []build.Template, name string) (build.Template, bool) {
	for _, template := range templates {
		if template.Name == name {
			return template, true
		}
	}
	return build.Template{}, false
}

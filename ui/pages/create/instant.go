package create

import (
	"slices"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/build"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/internal/vm"
	"github.com/ryoku-dev/ryoport/internal/xdg"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// Instant is the draft for a provisioned cloud-image machine.
type Instant struct {
	pane           common.Pane
	header         common.Header
	search         kit.Search
	results        map[string]*kit.Plaque
	image          kit.Picker
	name           kit.TextField
	size           sizeFields
	packages       kit.TextField
	tools          map[string]*kit.Toggle
	disposable     kit.Toggle
	sealed         kit.Toggle
	make           kit.Plaque
	cancel         kit.Plaque
	install        kit.Plaque
	imageOS        string
	initialized    bool
	lastFrame      uint64
	submitted      bool
	nameValidation fieldValidation
}

func NewInstant() *Instant {
	p := &Instant{tools: make(map[string]*kit.Toggle), results: make(map[string]*kit.Plaque)}
	p.search.Submit = true
	p.search.Placeholder = i18n.T("Search cloud images")
	return p
}

func nameError(name string) string {
	if name == "" {
		return i18n.T("Enter a machine name.")
	}
	if !vm.ValidName(name) {
		return i18n.T("Use letters, numbers, dots, underscores or hyphens.")
	}
	return ""
}

func (p *Instant) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	entering := p.lastFrame+1 != e.Frame || !p.initialized
	if entering && e.Nav.Draft.Seed != "" {
		p.reset()
	}
	focusSearch := e.Nav.TakeFocusSearch()
	p.lastFrame = e.Frame
	p.initialize(e)
	if (entering || focusSearch) && p.initialized {
		p.search.Focus(gtx)
	}
	p.handleImageSearch(gtx, e.Snap.Catalog.Cloud)
	submitted := consumeDraftSubmit(gtx, &p.name, &p.packages)
	p.size.prepare(e)
	image, _ := p.selectedImage(e.Snap.Catalog.Cloud)
	header := func(gtx layout.Context) layout.Dimensions {
		proof := i18n.T("A ready made Linux without a desktop. You use it over SSH, and it is up in about a minute.")
		engine := e.Snap.Host.Engine
		if engine.Quickemu && engine.QEMU && !engine.KVM {
			proof = i18n.T("Enable KVM and give your account access to /dev/kvm to start a cloud machine.")
		}
		return p.header.Layout(gtx, e, common.HeaderContent{
			Tone:    model.ToneIdle,
			Mark:    draftMark(e, image.OS, image.Name, icons.Cloud),
			Name:    i18n.T("Instant cloud machine"),
			Outline: -1,
			Proof:   []common.Span{{Text: proof}},
			Acts:    func(gtx layout.Context) layout.Dimensions { return p.actions(gtx, e, submitted) },
		})
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return kit.DraftColumns(gtx, e.Th, p.body(e), p.aside(e))
	}
	return p.pane.Layout(gtx, e, header, nil, 0, body)
}

func (p *Instant) initialize(e *env.Env) {
	if p.initialized || len(e.Snap.Catalog.Cloud) == 0 {
		return
	}
	p.initialized = true
	p.imageOS = e.Snap.Catalog.Cloud[0].OS
	p.name.SetText(p.imageOS + "-instant")
	for _, image := range e.Snap.Catalog.Cloud {
		if image.OS == e.Nav.Draft.Seed {
			p.chooseImage(image)
			break
		}
	}
	p.packages.SetText(e.Snap.Settings.Defaults.ExtraPkgs)
	for _, tool := range e.Snap.Catalog.ToolSets {
		toggle := new(kit.Toggle)
		toggle.Value = slices.Contains(e.Snap.Settings.Defaults.Tools, tool.ID)
		p.tools[tool.ID] = toggle
	}
}

func filterCloud(images []build.CloudImage, query string) []build.CloudImage {
	query = strings.ToLower(strings.TrimSpace(query))
	return slices.DeleteFunc(slices.Clone(images), func(image build.CloudImage) bool {
		return catalogMatchRank(build.OS{OS: image.OS, Name: image.Name}, query) < 0
	})
}

func (p *Instant) chooseImage(image build.CloudImage) {
	oldDefault := p.imageOS + "-instant"
	p.imageOS = image.OS
	if p.name.Text() == "" || p.name.Text() == oldDefault {
		p.name.SetText(p.imageOS + "-instant")
	}
	p.search.SetText("")
}

func (p *Instant) handleImageSearch(gtx layout.Context, images []build.CloudImage) {
	for {
		event, ok := p.search.Update(gtx)
		if !ok {
			return
		}
		if _, submit := event.(widget.SubmitEvent); !submit || strings.TrimSpace(p.search.Text()) == "" {
			continue
		}
		if matches := filterCloud(images, p.search.Text()); len(matches) > 0 {
			p.chooseImage(matches[0])
			p.name.Focus(gtx)
		}
	}
}

func (p *Instant) body(e *env.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if len(e.Snap.Catalog.Cloud) == 0 {
			return kit.Empty{Icon: icons.Cloud, Title: i18n.T("No cloud images are available"), Body: i18n.T("Refresh the catalogue, then try again.")}.Layout(gtx, e.Th)
		}
		images := make([]string, len(e.Snap.Catalog.Cloud))
		selected := 0
		for i, image := range e.Snap.Catalog.Cloud {
			images[i] = image.Name
			if image.OS == p.imageOS {
				selected = i
			}
		}
		imagePicker := func(gtx layout.Context) layout.Dimensions {
			if query := p.search.Text(); strings.TrimSpace(query) != "" {
				return p.layoutImageMatches(gtx, e, filterCloud(e.Snap.Catalog.Cloud, query))
			}
			dims := p.image.Layout(gtx, e.Th, i18n.T("Cloud image"), images, selected)
			if index, changed := p.image.Changed(gtx); changed && index >= 0 && index < len(e.Snap.Catalog.Cloud) {
				p.chooseImage(e.Snap.Catalog.Cloud[index])
			}
			return dims
		}
		return p.fields(gtx, e, []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
				gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
				return appkit.Search(gtx, e.Th, &p.search)
			}),
			layout.Rigid(fullWidth(imagePicker)),
		})
	}
}

func (p *Instant) fields(gtx layout.Context, e *env.Env, children []layout.FlexChild) layout.Dimensions {
	p.nameValidation.update(gtx, &p.name)
	nameErr := ""
	if p.nameValidation.show(p.submitted) {
		nameErr = nameError(p.name.Text())
	}
	nameField := func(gtx layout.Context) layout.Dimensions {
		p.name.Label, p.name.Placeholder, p.name.Help, p.name.Error = i18n.T("Name"), "ubuntu-instant", i18n.T("Used for the machine and its files."), nameErr
		return p.name.Layout(gtx, e.Th)
	}
	toolGrid := func(gtx layout.Context) layout.Dimensions {
		return appkit.Columns(gtx, 180, e.Th.Sp.S2, len(e.Snap.Catalog.ToolSets), func(gtx layout.Context, index int) layout.Dimensions {
			tool := e.Snap.Catalog.ToolSets[index]
			toggle := p.tools[tool.ID]
			if toggle == nil {
				toggle = new(kit.Toggle)
				p.tools[tool.ID] = toggle
			}
			label := tool.Label
			if tool.Heavy {
				label += i18n.T(" (large)")
			}
			toggle.Label = label
			return toggle.Layout(gtx, e.Th)
		})
	}
	packageField := func(gtx layout.Context) layout.Dimensions {
		p.packages.Label, p.packages.Placeholder, p.packages.Help, p.packages.Error = i18n.T("Extra packages"), i18n.T("ripgrep fd"), i18n.T("Separate package names with spaces."), ""
		return p.packages.Layout(gtx, e.Th)
	}
	choices := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S1)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				p.disposable.Label = i18n.T("Throw away what this first run writes")
				return p.disposable.Layout(gtx, e.Th)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				p.sealed.Label = i18n.T("Keep a clean copy to go back to")
				return p.sealed.Layout(gtx, e.Th)
			}),
		)
	}
	children = append(children,
		layout.Rigid(nameField),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.size.Layout(gtx, e) }),
		space(e.Th.Sp.S2),
		layout.Rigid(kit.Text(e.Th, e.Th.T.Title, e.Th.R.Fg, i18n.T("Tool sets"))),
		layout.Rigid(toolGrid),
		layout.Rigid(packageField),
		layout.Rigid(choices),
	)
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(e.Th.Sp.S3)}.Layout(gtx, children...)
}

func (p *Instant) layoutImageMatches(gtx layout.Context, e *env.Env, matches []build.CloudImage) layout.Dimensions {
	if len(matches) == 0 {
		return kit.Text(e.Th, e.Th.T.Detail, e.Th.R.Fg2, i18n.T("No cloud images match. Try a different name."))(gtx)
	}
	return appkit.Columns(gtx, 180, e.Th.Sp.S2, len(matches), func(gtx layout.Context, index int) layout.Dimensions {
		image := matches[index]
		result := p.results[image.OS]
		if result == nil {
			result = &kit.Plaque{Kind: kit.PlaqueTonal, Label: image.Name, Small: true}
			p.results[image.OS] = result
		}
		if result.Clicked(gtx) {
			p.chooseImage(image)
			p.name.Focus(gtx)
		}
		return result.Layout(gtx, e.Th)
	})
}

func (p *Instant) actions(gtx layout.Context, e *env.Env, submitted bool) layout.Dimensions {
	if p.cancel.Clicked(gtx) {
		p.reset()
		e.Nav.CloseDraft()
	}
	return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return p.createButton(gtx, e, submitted, i18n.T("Create machine"))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			p.cancel.Small = true
			p.cancel.Kind, p.cancel.Icon, p.cancel.Label = kit.PlaqueQuiet, icons.Close, i18n.T("Cancel")
			return p.cancel.Layout(gtx, e.Th)
		}),
	)
}

func (p *Instant) createButton(gtx layout.Context, e *env.Env, submitted bool, label string) layout.Dimensions {
	engine := e.Snap.Host.Engine
	canMake := engine.Ready && p.imageOS != "" && strings.TrimSpace(p.search.Text()) == ""
	if (p.make.Clicked(gtx) || submitted) && canMake {
		p.submitted = true
		if nameError(p.name.Text()) == "" && p.imageOS != "" {
			name, size := p.name.Text(), p.size.size()
			e.Ops.Instant(build.InstantOptions{
				OS: p.imageOS, Name: name, Cores: size.Cores, RAMGB: size.RAMGB, DiskGB: size.DiskGB, Disposable: p.disposable.Value, Sealed: p.sealed.Value,
				Tools: p.selectedTools(e.Snap.Catalog.ToolSets), Pkgs: strings.Fields(p.packages.Text()),
			})
			p.reset()
			e.Nav.Select(model.NewID(model.KindMachine, name))
		}
	}
	if p.install.Clicked(gtx) {
		e.Ops.InstallEngine()
	}
	if e.Snap.Loaded[store.SourceMachines] && (!engine.QEMU || !engine.Quickemu) {
		p.install.Kind, p.install.Label, p.install.Small = kit.PlaqueGold, i18n.T("Install VM engine"), true
		return p.install.Layout(gtx, e.Th)
	}
	if !canMake {
		gtx = gtx.Disabled()
	}
	p.make.Small = true
	p.make.Kind, p.make.Icon, p.make.Label = kit.PlaqueGold, icons.PlayArrow, label
	return p.make.Layout(gtx, e.Th)
}

func (p *Instant) reset() {
	p.submitted = false
	p.nameValidation.reset()
	p.initialized = false
	p.search.SetText("")
	p.size.reset()
	p.sealed.Value = false
	p.disposable.Value = false
}

func (p *Instant) aside(e *env.Env) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		image, _ := p.selectedImage(e.Snap.Catalog.Cloud)
		imageName := image.Name
		if imageName == "" {
			imageName = i18n.T("None")
		}
		tools := strings.Join(p.selectedToolLabels(e.Snap.Catalog.ToolSets), ", ")
		if tools == "" {
			tools = i18n.T("None")
		}
		packages := strings.Join(strings.Fields(p.packages.Text()), ", ")
		if packages == "" {
			packages = i18n.T("None")
		}
		size := p.size.size()
		rows := []layout.Widget{
			kit.AsideFact(e.Th, i18n.T("Image"), imageName),
			kit.AsideFact(e.Th, i18n.T("Size"), machineSize(size.Cores, size.RAMGB, size.DiskGB)),
			kit.AsideFact(e.Th, i18n.T("SSH user"), "ryoku"),
			kit.AsideFact(e.Th, i18n.T("SSH key"), xdg.BurnKey()),
			kit.AsideFact(e.Th, i18n.T("Tools"), tools),
			kit.AsideFact(e.Th, i18n.T("Extra packages"), packages),
			kit.AsideFact(e.Th, i18n.T("Folder"), machineFolder(p.name.Text())),
		}
		if p.disposable.Value {
			rows = append(rows, kit.AsideNote(e.Th, i18n.T("When it stops, what this first run wrote is gone. The machine itself stays.")))
		}
		if p.sealed.Value {
			rows = append(rows, kit.AsideNote(e.Th, i18n.T("One click puts the machine back to how it was first made.")))
		}
		return kit.Aside(gtx, e.Th, i18n.T("What you will get"), rows...)
	}
}

func (p *Instant) selectedImage(catalog []build.CloudImage) (build.CloudImage, bool) {
	for _, image := range catalog {
		if image.OS == p.imageOS {
			return image, true
		}
	}
	return build.CloudImage{}, false
}

func (p *Instant) selectedToolLabels(catalog []build.ToolSet) []string {
	selected := make([]string, 0, len(catalog))
	for _, tool := range catalog {
		if toggle := p.tools[tool.ID]; toggle != nil && toggle.Value {
			selected = append(selected, tool.Label)
		}
	}
	return selected
}

func (p *Instant) selectedTools(catalog []build.ToolSet) []string {
	selected := make([]string, 0, len(catalog))
	for _, tool := range catalog {
		if toggle := p.tools[tool.ID]; toggle != nil && toggle.Value {
			selected = append(selected, tool.ID)
		}
	}
	return selected
}

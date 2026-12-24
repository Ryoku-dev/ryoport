package server

import (
	"cmp"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type Draft struct {
	pane   common.Pane
	header common.Header
	groups map[string]*kit.Plaque

	target      model.ID
	initialized bool
	original    remote.HostInput
	focusFirst  bool

	alias        kit.TextField
	host         kit.TextField
	user         kit.TextField
	port         kit.TextField
	auth         kit.Filters
	authSelected int

	advanced           bool
	advancedOpen       kit.Plaque
	advancedDisclosure kit.Disclosure
	identity           kit.TextField
	proxy              kit.TextField
	group              kit.TextField
	tags               kit.TextField
	notes              kit.TextField
	pveURL             kit.TextField
	pveToken           kit.TextField
	pveInsecure        bool

	validation struct {
		alias fieldValidation
		host  fieldValidation
		port  fieldValidation
	}

	save   kit.Plaque
	cancel kit.Plaque
}

type validationInput struct{ Alias, Host, Port string }

type validationErrors struct{ Alias, Host, Port string }

func (v validationErrors) Any() bool {
	return v.Alias != "" || v.Host != "" || v.Port != ""
}

type fieldValidation struct {
	last                  string
	edited, focused, show bool
}

func (v *fieldValidation) reset(value string) {
	*v = fieldValidation{last: value}
}

func (v *fieldValidation) observe(value string, focused bool) bool {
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

func (v *fieldValidation) observeField(gtx layout.Context, field *kit.TextField) {
	if v.observe(field.Text(), gtx.Focused(&field.Editor)) {
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (v fieldValidation) visible(errText string) string {
	if v.show {
		return errText
	}
	return ""
}

func (d *Draft) observeValidation(gtx layout.Context) {
	d.validation.alias.observeField(gtx, &d.alias)
	d.validation.host.observeField(gtx, &d.host)
	d.validation.port.observeField(gtx, &d.port)
}

func consumeDraftSubmit(gtx layout.Context, fields ...*kit.TextField) bool {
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

func NewDraft() *Draft {
	return &Draft{}
}

func (d *Draft) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Snap == nil || e.Nav == nil || e.Ops == nil || e.Nav.Draft.Kind != env.DraftServer {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	d.initialize(e)
	submitted := consumeDraftSubmit(gtx,
		&d.alias, &d.host, &d.user, &d.port, &d.identity, &d.proxy,
		&d.group, &d.tags, &d.notes, &d.pveURL, &d.pveToken,
	)
	values := validationInput{Alias: d.name(), Host: d.host.Text(), Port: d.port.Text()}
	errors := validateDraft(values)
	d.observeValidation(gtx)
	visibleErrors := validationErrors{
		Alias: d.validation.alias.visible(errors.Alias),
		Host:  d.validation.host.visible(errors.Host),
		Port:  d.validation.port.visible(errors.Port),
	}
	editing := d.target != ""
	name := d.name()
	if name == "" {
		name = i18n.T("New server")
		if editing {
			name = i18n.T("Edit server")
		}
	}
	proof := i18n.T("Add a server you can reach over SSH.")
	if editing {
		proof = i18n.T("Change how Ryoport reaches this server.")
	}
	switch {
	case strings.TrimSpace(d.host.Text()) == "":
		proof = i18n.T("Give its address to save it.")
	case errors.Any():
		proof = cmp.Or(errors.Host, errors.Alias, errors.Port)
	}
	resource := model.Resource{Kind: model.KindServer, Name: name, Icon: "server", State: model.StateStopped}
	header := func(gtx layout.Context) layout.Dimensions {
		return d.header.Layout(gtx, e, common.HeaderContent{
			Tone:    model.ToneIdle,
			Mark:    common.Mark(e, resource, unit.Dp(32), e.Th.R.Fg),
			Name:    name,
			Outline: -1,
			Proof:   []common.Span{{Text: proof}},
			Acts: func(gtx layout.Context) layout.Dimensions {
				return d.layoutActions(gtx, e, errors, submitted)
			},
		})
	}
	form := func(gtx layout.Context) layout.Dimensions {
		return d.layoutForm(gtx, e, visibleErrors)
	}
	aside := func(gtx layout.Context) layout.Dimensions {
		rows := []layout.Widget{
			kit.AsidePreview(e.Th, serverDraftPreview(d.hostInput())),
			kit.AsideNote(e.Th, i18n.T("Ryoport writes this stanza to ~/.ssh/config.d/ryoport. ~/.ssh/config includes it through Include config.d/*.")),
		}
		if d.authSelected == 1 {
			rows = append(rows, kit.AsideNote(e.Th, i18n.T("The password stays in the system keyring and is never written to this file.")))
		}
		if editing {
			rows = append(rows, kit.AsideNote(e.Th, i18n.T("Saving replaces the current stanza.")))
		}
		return kit.Aside(gtx, e.Th, i18n.T("Saved to your SSH config"), rows...)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return kit.DraftColumns(gtx, e.Th, form, aside)
	}
	return d.pane.Layout(gtx, e, header, nil, 0, body)
}

func (d *Draft) initialize(e *env.Env) {
	target := e.Nav.Draft.Target
	if d.initialized && d.target == target {
		return
	}
	d.target = target
	d.initialized = true
	d.original = remote.HostInput{Port: 22}
	d.advanced = false
	d.advancedDisclosure = kit.Disclosure{}
	d.authSelected = 0
	if target != "" {
		if server := e.Snap.Servers[target.Key()]; server != nil {
			d.original = inputOf(server)
			if server.Auth == "password" {
				d.authSelected = 1
			}
			if server.Pve != nil {
				d.pveInsecure = server.Pve.Insecure
			}
		}
	}
	if d.original.Port == 0 {
		d.original.Port = 22
	}
	d.alias.SetText(d.original.Alias)
	d.host.SetText(d.original.HostName)
	d.user.SetText(d.original.User)
	d.port.SetText(strconv.Itoa(d.original.Port))
	d.identity.SetText(d.original.IdentityFile)
	d.proxy.SetText(d.original.ProxyJump)
	d.group.SetText(d.original.Group)
	d.tags.SetText(strings.Join(d.original.Tags, ", "))
	d.notes.SetText(d.original.Notes)
	if d.original.Pve != nil {
		d.pveURL.SetText(d.original.Pve.URL)
		d.pveToken.SetText(d.original.Pve.Token)
	} else {
		d.pveURL.SetText("")
		d.pveToken.SetText("")
		d.pveInsecure = false
	}
	d.validation.alias.reset(d.alias.Text())
	d.validation.host.reset(d.host.Text())
	d.validation.port.reset(d.port.Text())
	d.focusFirst = true
}

func (d *Draft) layoutActions(gtx layout.Context, e *env.Env, errors validationErrors, submitted bool) layout.Dimensions {
	saveClicked := d.save.Clicked(gtx)
	// Save uses full validation and stays disabled; field errors wait until an edited field loses focus.
	if !errors.Any() && (saveClicked || submitted) {
		input := d.hostInput()
		previous := ""
		if d.target != "" {
			previous = d.target.Key()
		}
		e.Ops.SaveServer(input, previous)
		e.Nav.CloseDraft()
		e.Nav.Select(model.NewID(model.KindServer, input.Alias))
		if input.Auth == "password" && previous == "" {
			e.Nav.AskPassword(model.NewID(model.KindServer, input.Alias))
		}
		d.initialized = false
	}
	if d.cancel.Clicked(gtx) {
		e.Nav.CloseDraft()
		d.initialized = false
	}
	return layout.Flex{Axis: layout.Horizontal, Gap: gtx.Dp(e.Th.Sp.S2)}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			saveGTX := gtx
			if errors.Any() {
				saveGTX = gtx.Disabled()
			}
			d.save.Small = true
			d.save.Kind, d.save.Icon, d.save.Label = kit.PlaqueGold, icons.Save, i18n.T("Save")
			return d.save.Layout(saveGTX, e.Th)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d.cancel.Small = true
			d.cancel.Kind, d.cancel.Icon, d.cancel.Label = kit.PlaqueTonal, icons.Close, i18n.T("Cancel")
			return d.cancel.Layout(gtx, e.Th)
		}),
	)
}

func (d *Draft) layoutForm(gtx layout.Context, e *env.Env, errors validationErrors) layout.Dimensions {
	advancedAction := func(gtx layout.Context) layout.Dimensions {
		if d.advancedOpen.Clicked(gtx) {
			d.advanced = !d.advanced
		}
		label := i18n.T("Show")
		icon := icons.ExpandMore
		if d.advanced {
			label = i18n.T("Hide")
			icon = icons.ExpandLess
		}
		d.advancedOpen.Small = true
		d.advancedOpen.Kind, d.advancedOpen.Icon, d.advancedOpen.Label = kit.PlaqueQuiet, icon, label
		return d.advancedOpen.Layout(gtx, e.Th)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(common.SectionTitle(e.Th, i18n.T("Connection"), nil)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := layoutValidatedField(gtx, &d.validation.host, &d.host, errors.Host, func(errText string) layout.Dimensions {
				d.host.Label, d.host.Placeholder, d.host.Help, d.host.Error = i18n.T("Address"), i18n.T("192.168.1.10 or server.example.com"), i18n.T("The only thing Ryoport has to know."), errText
				return d.host.Layout(gtx, e.Th)
			})
			if d.focusFirst {
				gtx.Execute(key.FocusCmd{Tag: &d.host.Editor})
				d.focusFirst = false
			}
			return dims
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S3}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layoutValidatedField(gtx, &d.validation.alias, &d.alias, errors.Alias, func(errText string) layout.Dimensions {
				placeholder := "ally"
				if d.alias.Text() == "" && d.name() != "" {
					placeholder = d.name()
				}
				d.alias.Label, d.alias.Placeholder, d.alias.Help, d.alias.Error = i18n.T("Name"), placeholder, i18n.T("What the list shows, and what you type after ssh."), errText
				return d.alias.Layout(gtx, e.Th)
			})
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S3}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return draftFieldPair(gtx, e,
				func(gtx layout.Context) layout.Dimensions {
					d.user.Label, d.user.Placeholder, d.user.Help, d.user.Error = i18n.T("User"), "root", i18n.T("Leave empty to use your local user."), ""
					return d.user.Layout(gtx, e.Th)
				},
				func(gtx layout.Context) layout.Dimensions {
					d.port.Mono = true
					return layoutValidatedField(gtx, &d.validation.port, &d.port, errors.Port, func(errText string) layout.Dimensions {
						d.port.Label, d.port.Placeholder, d.port.Help, d.port.Error = i18n.T("Port"), "22", i18n.T("SSH usually listens on port 22."), errText
						return d.port.Layout(gtx, e.Th)
					})
				},
			)
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S5}.Layout),
		layout.Rigid(common.SectionTitle(e.Th, i18n.T("Signing in"), nil)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d.auth.Labels, d.auth.Counts, d.auth.Selected = []string{i18n.T("Key"), i18n.T("Password")}, nil, d.authSelected
			dims := d.auth.Layout(gtx, e.Th)
			if selected, changed := d.auth.Changed(); changed {
				d.authSelected = selected
			}
			return dims
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S5}.Layout),
		layout.Rigid(common.SectionTitle(e.Th, i18n.T("In the list"), nil)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return draftFieldPair(gtx, e,
				func(gtx layout.Context) layout.Dimensions {
					d.group.Label, d.group.Placeholder, d.group.Help, d.group.Error = i18n.T("Group"), i18n.T("Home lab"), i18n.T("Groups keep related servers together."), ""
					return d.group.Layout(gtx, e.Th)
				},
				func(gtx layout.Context) layout.Dimensions {
					d.tags.Label, d.tags.Placeholder, d.tags.Help, d.tags.Error = i18n.T("Tags"), i18n.T("gpu, build"), i18n.T("Separate tags with commas."), ""
					return d.tags.Layout(gtx, e.Th)
				},
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return d.layoutGroups(gtx, e) }),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S5}.Layout),
		layout.Rigid(common.SectionTitle(e.Th, i18n.T("Advanced"), advancedAction)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d.advancedDisclosure.Open = d.advanced
			return d.advancedDisclosure.Layout(gtx, e.Th, func(gtx layout.Context) layout.Dimensions {
				return d.layoutAdvanced(gtx, e)
			})
		}),
	)
}

// layoutGroups offers the groups there are, so one more server joins them
// without its name being typed again.
func (d *Draft) layoutGroups(gtx layout.Context, e *env.Env) layout.Dimensions {
	var names []string
	for _, r := range e.Snap.Resources {
		if r.Kind == model.KindServer && r.Group != "" && !slices.Contains(names, r.Group) {
			names = append(names, r.Group)
		}
	}
	if len(names) == 0 {
		return layout.Dimensions{}
	}
	slices.Sort(names)
	if d.groups == nil {
		d.groups = make(map[string]*kit.Plaque)
	}
	buttons := make([]layout.Widget, len(names))
	for i, name := range names {
		pick := d.groups[name]
		if pick == nil {
			pick = new(kit.Plaque)
			d.groups[name] = pick
		}
		if pick.Clicked(gtx) {
			d.group.SetText(name)
		}
		buttons[i] = func(gtx layout.Context) layout.Dimensions {
			pick.Small, pick.Kind, pick.Label = true, kit.PlaqueTonal, name
			return pick.Layout(gtx, e.Th)
		}
	}
	return layout.Inset{Top: e.Th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return common.Acts(gtx, e.Th.Sp.S2, buttons...)
	})
}

func (d *Draft) layoutAdvanced(gtx layout.Context, e *env.Env) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return draftFieldPair(gtx, e,
				func(gtx layout.Context) layout.Dimensions {
					d.identity.Mono = true
					d.identity.Label, d.identity.Placeholder, d.identity.Help, d.identity.Error = i18n.T("Identity file"), "~/.ssh/id_ed25519", i18n.T("The private key SSH should use."), ""
					return d.identity.Layout(gtx, e.Th)
				},
				func(gtx layout.Context) layout.Dimensions {
					d.proxy.Mono = true
					d.proxy.Label, d.proxy.Placeholder, d.proxy.Help, d.proxy.Error = i18n.T("Proxy jump"), "bastion", i18n.T("An SSH alias used to reach this server."), ""
					return d.proxy.Layout(gtx, e.Th)
				},
			)
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S3}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d.notes.Label, d.notes.Placeholder, d.notes.Help, d.notes.Error = i18n.T("Notes"), i18n.T("What this server is for"), i18n.T("Shown under the server name."), ""
			return d.notes.Layout(gtx, e.Th)
		}),
		layout.Rigid(layout.Spacer{Height: e.Th.Sp.S3}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return draftFieldPair(gtx, e,
				func(gtx layout.Context) layout.Dimensions {
					d.pveURL.Mono = true
					d.pveURL.Label, d.pveURL.Placeholder, d.pveURL.Help, d.pveURL.Error = i18n.T("Proxmox URL"), "https://host:8006", i18n.T("Leave empty when this is not a Proxmox host."), ""
					return d.pveURL.Layout(gtx, e.Th)
				},
				func(gtx layout.Context) layout.Dimensions {
					d.pveToken.Secret = true
					d.pveToken.Label, d.pveToken.Placeholder, d.pveToken.Help, d.pveToken.Error = i18n.T("Proxmox token"), "user@realm!token=secret", i18n.T("An API token used to list and control guests."), ""
					return d.pveToken.Layout(gtx, e.Th)
				},
			)
		}),
	)
}

func draftFieldPair(gtx layout.Context, e *env.Env, first, second layout.Widget) layout.Dimensions {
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

func layoutValidatedField(gtx layout.Context, state *fieldValidation, field *kit.TextField, errText string, widget func(string) layout.Dimensions) layout.Dimensions {
	state.observeField(gtx, field)
	dims := widget(state.visible(errText))
	state.observeField(gtx, field)
	return dims
}

// name is what the server is called: what was typed, or else its address, whose
// first part names a host well enough.
func (d *Draft) name() string {
	if typed := strings.TrimSpace(d.alias.Text()); typed != "" {
		return typed
	}
	host := strings.TrimSpace(d.host.Text())
	if _, err := netip.ParseAddr(host); err == nil {
		return strings.ReplaceAll(host, ":", "-")
	}
	short, _, _ := strings.Cut(host, ".")
	return short
}

func (d *Draft) hostInput() remote.HostInput {
	port, _ := strconv.Atoi(strings.TrimSpace(d.port.Text()))
	input := d.original
	input.Alias = d.name()
	input.HostName = strings.TrimSpace(d.host.Text())
	input.User = strings.TrimSpace(d.user.Text())
	input.Port = port
	input.IdentityFile = strings.TrimSpace(d.identity.Text())
	input.ProxyJump = strings.TrimSpace(d.proxy.Text())
	input.Group = strings.TrimSpace(d.group.Text())
	input.Tags = splitTags(d.tags.Text())
	input.Notes = strings.TrimSpace(d.notes.Text())
	input.Auth = "key"
	if d.authSelected == 1 {
		input.Auth = "password"
	}
	url := strings.TrimSpace(d.pveURL.Text())
	token := strings.TrimSpace(d.pveToken.Text())
	if url == "" && token == "" {
		input.Pve = nil
	} else {
		input.Pve = &remote.PVE{URL: url, Token: token, Insecure: d.pveInsecure}
	}
	return input
}

// inputOf is a server as it would be saved again.
func inputOf(server *store.Server) remote.HostInput {
	return remote.HostInput{
		Alias: server.Alias, HostName: server.HostName, User: server.User, Port: server.Port,
		IdentityFile: server.IdentityFile, ProxyJump: server.ProxyJump, Group: server.Group,
		Tags: slices.Clone(server.Tags), Notes: server.Notes, Pinned: server.Pinned,
		Watch: slices.Clone(server.Watch), Apps: slices.Clone(server.Host.Apps),
		Pve: server.Host.Pve, Auth: server.Auth,
	}
}

func serverDraftPreview(input remote.HostInput) string {
	return strings.Join(remote.HostStanzaLines(input), "\n")
}

func validateDraft(input validationInput) validationErrors {
	var errors validationErrors
	alias := strings.TrimSpace(input.Alias)
	switch {
	case alias == "":
		errors.Alias = i18n.T("Enter an address or a name.")
	case !remote.ValidAlias(alias):
		errors.Alias = i18n.T("Use letters, numbers, dots, underscores, or hyphens.")
	}
	host := strings.TrimSpace(input.Host)
	switch {
	case host == "":
		errors.Host = i18n.T("Enter a host name or address.")
	case strings.ContainsAny(host, " \t\r\n") || strings.HasPrefix(host, "-"):
		errors.Host = i18n.T("Host names cannot contain spaces or start with a hyphen.")
	}
	port, err := strconv.Atoi(strings.TrimSpace(input.Port))
	if err != nil || port < 1 || port > 65535 {
		errors.Port = i18n.T("Port must be from 1 to 65535.")
	}
	return errors
}

func splitTags(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == '\n' })
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			result = append(result, part)
		}
	}
	return result
}

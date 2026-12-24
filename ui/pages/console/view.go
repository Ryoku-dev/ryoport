package console

import (
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/console"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// View shows one saved serial, Telnet, RDP, or VNC console.
type View struct {
	pane   common.Pane
	header common.Header
	bar    acts.Bar
	stage  common.Stage
	door   common.Door

	// asking is the console whose password is being typed.
	asking   model.ID
	password kit.TextField
	save     kit.Plaque
	cancel   kit.Plaque
}

func New() *View {
	v := &View{}
	v.password.SingleLine, v.password.Submit, v.password.Secret = true, true, true
	return v
}

func (v *View) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	if e == nil || e.Snap == nil || e.Nav == nil || e.Ops == nil {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
	id := e.Nav.Selected
	resource, ok := e.Snap.Resource(id)
	stored := e.Snap.Consoles[id.Key()]
	if !ok || resource.Kind != model.KindConsole || stored == nil {
		return kit.Empty{Icon: icons.SettingsEthernet, Title: i18n.T("This console is gone"), Body: i18n.T("Choose another one from the list.")}.Layout(gtx, e.Th)
	}
	if v.asking != id {
		v.asking = ""
		v.password.SetText("")
	}
	if e.Nav.TakeFocusPassword() {
		v.asking = id
		gtx.Execute(key.FocusCmd{Tag: &v.password.Editor})
	}
	header := func(gtx layout.Context) layout.Dimensions {
		return v.header.Layout(gtx, e, common.HeaderContent{
			Tone:    resource.State.Tone(),
			Mark:    common.Mark(e, resource, 32, e.Th.R.Fg),
			Name:    resource.Name,
			Outline: -1,
			Proof:   consoleProof(stored.Profile, stored.Reach),
			Acts:    func(gtx layout.Context) layout.Dimensions { return v.bar.Layout(gtx, e, acts.For(e, id)) },
		})
	}
	if v.stage.Fits(gtx) {
		return v.stage.Layout(gtx, e, v.pane.Headed(e, header, nil, 0), v.scene(e, resource, stored))
	}
	return v.pane.Layout(gtx, e, header, nil, 0, func(gtx layout.Context) layout.Dimensions {
		return v.body(gtx, e, id, stored)
	})
}

// scene is the console with its way in in front.
func (v *View) scene(e *env.Env, resource model.Resource, stored *store.Console) common.Scene {
	th, id := e.Th, resource.ID
	why := acts.ConsoleBlocker(e.Snap.Host.Consoles, stored.Profile, stored.Reach)
	scene := common.Scene{Hero: func(gtx layout.Context) layout.Dimensions {
		common.Backdrop(gtx, e, resource, 0)
		return v.door.Layout(gtx, e, resource.Name, acts.MainOf(e, id), true, func(gtx layout.Context) layout.Dimensions {
			state, _ := common.StateWords(e, resource)
			words := []layout.Widget{kit.Text(th, th.T.Name, th.R.Fg, state)}
			if why != "" {
				words = append(words, common.Quiet(th, th.T.Body, i18n.Tf("It can't be opened now: %s", why)))
			}
			return layout.UniformInset(th.Sp.S5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return common.Stack(gtx, th.Sp.S1, words...)
			})
		})
	}}
	if v.asking == id {
		scene.Side = append(scene.Side, common.Aside(th, i18n.T("Password"), func(gtx layout.Context) layout.Dimensions {
			return v.passwordForm(gtx, e, stored.Profile.ID)
		}))
	}
	scene.Side = append(scene.Side, func(gtx layout.Context) layout.Dimensions {
		return common.Stack(gtx, th.Sp.S5, common.Aside(th, i18n.T("About"), kit.Facts(th, consoleFacts(stored.Profile))), common.Recent(e, id))
	})
	return scene
}

func (v *View) body(gtx layout.Context, e *env.Env, id model.ID, stored *store.Console) layout.Dimensions {
	th := e.Th
	var blocked, password layout.Widget
	if why := acts.ConsoleBlocker(e.Snap.Host.Consoles, stored.Profile, stored.Reach); why != "" {
		blocked = common.OnCard(th, common.Note(th, th.T.Body, i18n.Tf("It can't be opened now: %s", why)))
	}
	if v.asking == id {
		password = common.Section(th, i18n.T("Password"), common.OnCard(th, func(gtx layout.Context) layout.Dimensions {
			return v.passwordForm(gtx, e, stored.Profile.ID)
		}))
	}
	about := common.Section(th, i18n.T("About"), common.Facts(th, consoleFacts(stored.Profile)))
	recent := common.Recent(e, id)
	return common.Stack(gtx, th.Sp.S5, blocked, password, func(gtx layout.Context) layout.Dimensions {
		if recent == nil {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(620))
			return about(gtx)
		}
		return common.Columns(gtx, th, 300, about, recent)
	})
}

func (v *View) passwordForm(gtx layout.Context, e *env.Env, id string) layout.Dimensions {
	th := e.Th
	entered := false
	for {
		event, ok := v.password.Update(gtx)
		if !ok {
			break
		}
		if _, ok := event.(widget.SubmitEvent); ok {
			entered = true
		}
	}
	done := v.cancel.Clicked(gtx)
	if (v.save.Clicked(gtx) || entered) && v.password.Text() != "" {
		e.Ops.SetConsolePassword(id, v.password.Text())
		done = true
	}
	if done {
		v.asking = ""
		v.password.SetText("")
		gtx.Execute(op.InvalidateCmd{})
	}
	return common.Stack(gtx, th.Sp.S3,
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(420))
			v.password.Label, v.password.Placeholder, v.password.Help = i18n.T("Password"), i18n.T("What the other side asks for"), i18n.T("Saved in your keyring")
			return v.password.Layout(gtx, th)
		},
		func(gtx layout.Context) layout.Dimensions {
			return common.Acts(gtx, th.Sp.S2,
				func(gtx layout.Context) layout.Dimensions {
					if v.password.Text() == "" {
						gtx = gtx.Disabled()
					}
					v.save.Kind, v.save.Icon, v.save.Label = kit.PlaqueTonal, icons.Save, i18n.T("Save password")
					return v.save.Layout(gtx, th)
				},
				func(gtx layout.Context) layout.Dimensions {
					v.cancel.Kind, v.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
					return v.cancel.Layout(gtx, th)
				},
			)
		},
	)
}

func consoleProof(profile console.Profile, reach *console.Reach) []common.Span {
	if profile.Kind == "serial" {
		spans := []common.Span{
			{Text: i18n.T("Serial on ")},
			{Text: profile.Device, Mono: true},
			{Text: i18n.T(" at ")},
			{Text: strconv.Itoa(profile.Baud), Mono: true},
		}
		if serialNotPluggedIn(profile, reach) {
			spans = append(spans, common.Span{Text: i18n.T(". Not plugged in.")})
		}
		return spans
	}
	spans := []common.Span{
		{Text: i18n.Tf("%s to ", consoleKindName(profile.Kind))},
		{Text: profile.Address, Mono: true},
	}
	if reach != nil && reach.Up {
		spans = append(spans, common.Span{Text: ", "}, common.Span{Text: format.Latency(reach.RTTMs), Mono: true})
	}
	return spans
}

func consoleFacts(profile console.Profile) []kit.Fact {
	facts := []kit.Fact{{Label: i18n.T("Kind"), Value: consoleKindName(profile.Kind)}}
	if profile.Kind == "serial" {
		return append(facts,
			kit.Fact{Label: i18n.T("Device"), Value: profile.Device, Mono: true},
			kit.Fact{Label: i18n.T("Baud"), Value: strconv.Itoa(profile.Baud), Mono: true},
		)
	}
	facts = append(facts,
		kit.Fact{Label: i18n.T("Address"), Value: profile.Address, Mono: true},
		kit.Fact{Label: i18n.T("Port"), Value: strconv.Itoa(profile.Port), Mono: true},
	)
	if profile.Kind == "rdp" {
		facts = append(facts,
			kit.Fact{Label: i18n.T("User"), Value: profile.User},
			kit.Fact{Label: i18n.T("Domain"), Value: profile.Domain},
		)
	}
	if profile.Kind == "rdp" || profile.Kind == "vnc" {
		facts = append(facts, kit.Fact{Label: i18n.T("Window"), Value: fullscreenWord(profile.Fullscreen)})
	}
	return facts
}

func serialNotPluggedIn(profile console.Profile, reach *console.Reach) bool {
	return profile.Kind == "serial" && reach != nil && !reach.Up && strings.HasPrefix(reach.Error, "device not present:")
}

func consoleKindName(kind string) string {
	switch kind {
	case "rdp":
		return "RDP"
	case "vnc":
		return "VNC"
	case "telnet":
		return "Telnet"
	case "serial":
		return i18n.T("Serial")
	default:
		return i18n.Tf("%s console", kind)
	}
}

func fullscreenWord(fullscreen bool) string {
	if fullscreen {
		return i18n.T("Fullscreen")
	}
	return i18n.T("Windowed")
}

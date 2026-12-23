package container

import (
	"errors"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// Draft is the form that runs a container out of an image. Beside it stands
// the command it comes to, for who would rather keep that.
type Draft struct {
	pane                             common.Pane
	header                           common.Header
	image, name, ports, folders, env kit.TextField
	keep                             kit.Toggle
	run, cancel, copy                kit.Plaque
	opened                           bool
	tried                            bool
	suggested                        string
}

func (d *Draft) spec() docker.RunSpec {
	return docker.RunSpec{
		Image: strings.TrimSpace(d.image.Text()), Name: strings.TrimSpace(d.name.Text()), Keep: d.keep.Value,
		Ports: docker.SplitList(d.ports.Text()), Folders: docker.SplitList(d.folders.Text()), Env: docker.SplitEnv(d.env.Text()),
	}
}

func (d *Draft) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	if !d.opened {
		d.opened, d.keep.Value = true, true
		d.image.Focus(gtx)
	}
	submitted := false
	for _, field := range []*kit.TextField{&d.image, &d.name, &d.ports, &d.folders, &d.env} {
		field.Submit = true
		for {
			event, ok := field.Update(gtx)
			if !ok {
				break
			}
			_, enter := event.(widget.SubmitEvent)
			submitted = submitted || enter
		}
	}
	submitted = appkit.Saved(gtx) || submitted
	// the name follows the image until the reader gives one
	if name := docker.NameFor(strings.TrimSpace(d.image.Text())); name != d.suggested && (d.name.Text() == "" || d.name.Text() == d.suggested) {
		d.name.SetText(name)
		d.suggested = name
	}
	spec := d.spec()
	problem := spec.Check()
	caps := e.Snap.Host.Containers
	engine := string(caps.Engine)
	if caps.CLI == "" && problem == nil {
		problem = errors.New("Install the " + engine + " command, which makes the container.")
	}
	shown := spec
	if shown.Image == "" {
		shown.Image = "IMAGE"
	}
	command := shellLine(append([]string{engine}, shown.Args()...))
	leave := d.cancel.Clicked(gtx)
	if d.run.Clicked(gtx) || submitted {
		if d.tried = problem != nil; problem == nil {
			e.Ops.RunNew(spec)
			leave = true
		}
	}
	if d.copy.Clicked(gtx) {
		e.Nav.Copy("the command", command)
	}
	if leave {
		// the form is clear the next time it opens
		*d = Draft{}
		e.Nav.CloseDraft()
	}
	proof := "Ryoport gets the image and starts it."
	if problem != nil && (d.tried || spec.Image != "") {
		proof = problem.Error()
	}
	header := func(gtx layout.Context) layout.Dimensions {
		name := spec.Name
		if name == "" {
			name = "Run a container"
		}
		return d.header.Layout(gtx, e, common.HeaderContent{
			Tone: model.ToneIdle, Mark: appkit.Icon(th, icons.DeployedCode, 28, th.R.Fg), Name: name, Outline: -1,
			Proof: []common.Span{{Text: proof}},
			Acts: func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if problem != nil {
							gtx = gtx.Disabled()
						}
						d.run.Small, d.run.Kind, d.run.Icon, d.run.Label = true, kit.PlaqueGold, icons.PlayArrow, "Run"
						return d.run.Layout(gtx, th)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						d.cancel.Small, d.cancel.Kind, d.cancel.Icon, d.cancel.Label = true, kit.PlaqueTonal, icons.Close, "Cancel"
						return d.cancel.Layout(gtx, th)
					}),
				)
			},
		})
	}
	field := func(f *kit.TextField, label, example, help string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			f.Label, f.Placeholder, f.Help = label, example, help
			return f.Layout(gtx, th)
		}
	}
	form := func(gtx layout.Context) layout.Dimensions {
		return common.Stack(gtx, th.Sp.S3,
			field(&d.image, "Image", "nginx", "From Docker Hub, or with its registry, such as ghcr.io/owner/app:1.2."),
			field(&d.name, "Name", "", "What the list shows."),
			field(&d.ports, "Ports", "8080:80", "The port here, then the one inside. Several with commas."),
			field(&d.folders, "Folders", "~/media:/media", "The folder here, then where it is inside. A bare name makes a volume."),
			field(&d.env, "Environment", "TZ=Asia/Tokyo", "NAME=value. Several with commas."),
			func(gtx layout.Context) layout.Dimensions {
				d.keep.Label = "Start it again with this computer"
				return d.keep.Layout(gtx, th)
			},
		)
	}
	aside := func(gtx layout.Context) layout.Dimensions {
		return kit.Aside(gtx, th, "The command it runs",
			func(gtx layout.Context) layout.Dimensions {
				record := op.Record(gtx.Ops)
				dims := layout.UniformInset(th.Sp.S3).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.Label{Style: th.T.MonoSm, Color: th.R.Fg}.Layout(gtx, th, command)
				})
				call := record.Stop()
				dims.Size.X = gtx.Constraints.Max.X
				appkit.Well(gtx, th, image.Rectangle{Max: dims.Size})
				call.Add(gtx.Ops)
				return dims
			},
			kit.AsideNote(th, "It runs in a terminal, where you see the image arrive. That closes by itself when all is well."),
			func(gtx layout.Context) layout.Dimensions {
				d.copy.Small, d.copy.Kind, d.copy.Icon, d.copy.Label = true, kit.PlaqueTonal, icons.ContentCopy, "Copy"
				return d.copy.Layout(gtx, th)
			},
		)
	}
	return d.pane.Layout(gtx, e, header, nil, 0, func(gtx layout.Context) layout.Dimensions {
		return kit.DraftColumns(gtx, th, form, aside)
	})
}

// shellLine writes args as one would type them.
func shellLine(args []string) string {
	out := make([]string, len(args))
	for i, arg := range args {
		if out[i] = arg; arg == "" || strings.ContainsAny(arg, " \t'\"$&|;<>()*?#~`\\!") {
			out[i] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
		}
	}
	return strings.Join(out, " ")
}

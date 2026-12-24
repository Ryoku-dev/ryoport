package server

import (
	"image"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
	"github.com/ryoku-dev/ryoport/ui/pages/container"
)

// Run sends one command to the servers chosen and shows what each answered.
type Run struct {
	pane    common.Pane
	header  common.Header
	command kit.TextField
	send    kit.Plaque
	inside  kit.Plaque
	close   kit.Plaque
	follow  kit.Plaque
	reread  kit.Plaque
	log     container.LogText
	choose  kit.Plaque
	chips   map[string]*kit.Plaque
	copies  map[string]*kit.IconPlaque
	again   map[uint64]*kit.Plaque

	opened  env.Draft
	targets []string
	// open has every server to choose from, not only those chosen
	open bool
}

func NewRun() *Run {
	return &Run{chips: map[string]*kit.Plaque{}, copies: map[string]*kit.IconPlaque{}, again: map[uint64]*kit.Plaque{}}
}

func (r *Run) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	if r.opened != e.Nav.Draft {
		r.opened = e.Nav.Draft
		r.targets = strings.Fields(e.Nav.Draft.Targets)
		r.pane.List.Position = layout.Position{}
		r.open = len(r.targets) == 0
		// what was typed for other servers is not for these
		r.command.SetText("")
		if r.opened.Title == "" {
			r.command.Focus(gtx)
		}
	}
	if r.opened.Title != "" {
		return r.layoutLog(gtx, e)
	}
	if r.close.Clicked(gtx) {
		r.opened = env.Draft{}
		e.Nav.CloseDraft()
	}
	command := strings.TrimSpace(r.command.Text())
	if submit := consumeDraftSubmit(gtx, &r.command); (r.send.Clicked(gtx) || submit) && command != "" && len(r.targets) > 0 {
		e.Ops.RunOn(slices.Clone(r.targets), command)
		r.command.SetCaret(r.command.Len(), 0)
	}
	if r.inside.Clicked(gtx) && command != "" {
		for _, alias := range r.targets {
			e.Ops.RunCommand(alias, command)
		}
	}
	header := func(gtx layout.Context) layout.Dimensions {
		return r.header.Layout(gtx, e, common.HeaderContent{
			Tone: model.ToneIdle, Mark: appkit.Icon(th, icons.Terminal, 28, th.R.Fg), Name: i18n.T("Run a command"), Outline: -1,
			Proof: []common.Span{{Text: targetWords(r.targets)}},
			Acts:  func(gtx layout.Context) layout.Dimensions { return r.layoutClose(gtx, e) },
		})
	}
	return r.pane.Layout(gtx, e, header, nil, 0, func(gtx layout.Context) layout.Dimensions {
		parts := []layout.Widget{common.OnCard(th, func(gtx layout.Context) layout.Dimensions { return r.layoutForm(gtx, e, command) })}
		for _, run := range e.Snap.Runs {
			parts = append(parts, r.results(gtx, e, run))
		}
		return common.Stack(gtx, th.Sp.S5, parts...)
	})
}

func (r *Run) layoutClose(gtx layout.Context, e *env.Env) layout.Dimensions {
	r.close.Small, r.close.Kind, r.close.Icon, r.close.Label = true, kit.PlaqueTonal, icons.Close, i18n.T("Close")
	return r.close.Layout(gtx, e.Th)
}

// layoutLog is what one log says, with nothing about running commands.
func (r *Run) layoutLog(gtx layout.Context, e *env.Env) layout.Dimensions {
	th, alias := e.Th, r.opened.Targets
	if r.close.Clicked(gtx) {
		r.opened = env.Draft{}
		e.Nav.CloseDraft()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	if r.reread.Clicked(gtx) {
		e.Ops.ReadOn(alias, r.opened.Seed)
	}
	if r.follow.Clicked(gtx) {
		e.Ops.RunCommand(alias, r.opened.Follow)
	}
	run, ok := latestRun(e.Snap.Runs, alias, r.opened.Seed)
	proof := i18n.Tf("Reading it on %s.", alias)
	if ok && run.Results[0].Done {
		proof = i18n.Tf("On %s, read %s.", alias, format.Ago(run.Started, e.Now))
	}
	header := func(gtx layout.Context) layout.Dimensions {
		return r.header.Layout(gtx, e, common.HeaderContent{
			Tone: model.ToneIdle, Mark: appkit.Icon(th, icons.Description, 28, th.R.Fg), Name: r.opened.Title, Outline: -1,
			Proof: []common.Span{{Text: proof}},
			Acts: func(gtx layout.Context) layout.Dimensions {
				r.reread.Small, r.reread.Kind, r.reread.Icon, r.reread.Label = true, kit.PlaqueTonal, icons.Refresh, i18n.T("Read again")
				r.follow.Small, r.follow.Kind, r.follow.Icon, r.follow.Label = true, kit.PlaqueTonal, icons.Terminal, i18n.T("Follow")
				return common.Acts(gtx, th.Sp.S2,
					func(gtx layout.Context) layout.Dimensions { return r.reread.Layout(gtx, th) },
					func(gtx layout.Context) layout.Dimensions { return r.follow.Layout(gtx, th) },
					func(gtx layout.Context) layout.Dimensions { return r.layoutClose(gtx, e) },
				)
			},
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(header),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if ok && run.Results[0].Done {
				// a status that is not 0 may only say that the service is down
				if result := run.Results[0]; result.Error == "" && (result.Exit == 0 || strings.TrimSpace(result.Output) != "") {
					return r.log.Layout(gtx, e, alias+" "+run.Command, result.Output, run.Started)
				}
			}
			return layout.UniformInset(th.Sp.S4).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if !ok {
					return kit.Skeleton{Active: true, Rows: 6}.Layout(gtx, th)
				}
				return r.results(gtx, e, run)(gtx)
			})
		}),
	)
}

// latestRun is the newest answer of alias to command, or the one under way when there
// is none yet, so a log stays on the page while it is read again.
func latestRun(runs []store.Run, alias, command string) (store.Run, bool) {
	var found store.Run
	for _, run := range runs {
		if run.Command != command || len(run.Results) != 1 || run.Results[0].Alias != alias {
			continue
		}
		if run.Results[0].Done {
			return run, true
		}
		if found.ID == 0 {
			found = run
		}
	}
	return found, found.ID != 0
}

func (r *Run) chip(key string) *kit.Plaque {
	if r.chips[key] == nil {
		r.chips[key] = new(kit.Plaque)
	}
	return r.chips[key]
}

func targetWords(targets []string) string {
	switch len(targets) {
	case 0:
		return i18n.T("Choose the servers it runs on.")
	case 1:
		return i18n.Tf("On %s.", targets[0])
	case 2, 3, 4:
		return i18n.Tf("On %s and %s.", strings.Join(targets[:len(targets)-1], ", "), targets[len(targets)-1])
	}
	return i18n.Tf("On %s servers at once.", strconv.Itoa(len(targets)))
}

// Set is servers one goes to together.
type Set struct {
	Name    string
	Aliases []string
}

// Sets are all servers and then the reader's own groups of them. One server
// is no set.
func Sets(s *store.Snapshot) []Set {
	all := Set{Name: i18n.T("All servers")}
	groups := make(map[string][]string)
	for _, r := range s.Resources {
		if r.Kind != model.KindServer {
			continue
		}
		all.Aliases = append(all.Aliases, r.ID.Key())
		if r.Group != "" {
			groups[r.Group] = append(groups[r.Group], r.ID.Key())
		}
	}
	sets := []Set{all}
	for _, name := range slices.Sorted(maps.Keys(groups)) {
		sets = append(sets, Set{Name: name, Aliases: groups[name]})
	}
	return slices.DeleteFunc(sets, func(set Set) bool { return len(set.Aliases) < 2 })
}

func (r *Run) layoutForm(gtx layout.Context, e *env.Env, command string) layout.Dimensions {
	th := e.Th
	var chips, sets []layout.Widget
	for _, set := range Sets(e.Snap) {
		chip := r.chip(i18n.Tf("set %s", set.Name))
		// pressed again, a set whose servers are all chosen lets them go
		on := !slices.ContainsFunc(set.Aliases, func(alias string) bool { return !slices.Contains(r.targets, alias) })
		if chip.Clicked(gtx) {
			r.targets = slices.DeleteFunc(r.targets, func(alias string) bool { return slices.Contains(set.Aliases, alias) })
			if !on {
				r.targets = append(r.targets, set.Aliases...)
			}
			on = !on
		}
		sets = append(sets, func(gtx layout.Context) layout.Dimensions {
			chip.Small, chip.Label, chip.Kind, chip.Icon = true, set.Name+" "+strconv.Itoa(len(set.Aliases)), kit.PlaqueQuiet, icons.Dns
			if on {
				chip.Kind, chip.Icon = kit.PlaqueOn, icons.Check
			}
			return chip.Layout(gtx, th)
		})
	}
	for _, resource := range e.Snap.Resources {
		if resource.Kind != model.KindServer {
			continue
		}
		alias := resource.ID.Key()
		chip := r.chip(alias)
		at := slices.Index(r.targets, alias)
		if chip.Clicked(gtx) {
			if at >= 0 {
				r.targets = slices.Delete(r.targets, at, at+1)
			} else {
				r.targets = append(r.targets, alias)
			}
			at = slices.Index(r.targets, alias)
		}
		if at < 0 && !r.open {
			continue
		}
		chips = append(chips, func(gtx layout.Context) layout.Dimensions {
			chip.Small, chip.Label, chip.Kind, chip.Icon = true, alias, kit.PlaqueTonal, icons.Add
			if at >= 0 {
				chip.Kind, chip.Icon = kit.PlaqueOn, icons.Check
			}
			return chip.Layout(gtx, th)
		})
	}
	if r.choose.Clicked(gtx) {
		r.open = true
	}
	var groups layout.Widget = func(gtx layout.Context) layout.Dimensions { return common.Acts(gtx, th.Sp.S2, sets...) }
	if !r.open {
		groups = nil
		chips = append(chips, func(gtx layout.Context) layout.Dimensions {
			r.choose.Small, r.choose.Kind, r.choose.Icon, r.choose.Label = true, kit.PlaqueQuiet, icons.Dns, i18n.T("Choose other servers")
			return r.choose.Layout(gtx, th)
		})
	}
	return common.Stack(gtx, th.Sp.S4,
		groups,
		func(gtx layout.Context) layout.Dimensions { return common.Acts(gtx, th.Sp.S2, chips...) },
		func(gtx layout.Context) layout.Dimensions {
			r.command.Mono, r.command.Label, r.command.Placeholder = true, i18n.T("Command"), "uptime"
			r.command.Help = i18n.T("Enter runs it. It may not ask anything back, so run those in a terminal.")
			return r.command.Layout(gtx, th)
		},
		func(gtx layout.Context) layout.Dimensions {
			if command == "" || len(r.targets) == 0 {
				gtx = gtx.Disabled()
			}
			r.send.Kind, r.send.Icon, r.send.Label = kit.PlaqueGold, icons.PlayArrow, i18n.T("Run")
			r.inside.Kind, r.inside.Icon, r.inside.Label = kit.PlaqueTonal, icons.Terminal, i18n.T("Run in a terminal")
			return common.Acts(gtx, th.Sp.S2,
				func(gtx layout.Context) layout.Dimensions { return r.send.Layout(gtx, th) },
				func(gtx layout.Context) layout.Dimensions { return r.inside.Layout(gtx, th) },
			)
		},
	)
}

func (r *Run) results(gtx layout.Context, e *env.Env, run store.Run) layout.Widget {
	th := e.Th
	again := r.again[run.ID]
	if again == nil {
		again = new(kit.Plaque)
		r.again[run.ID] = again
	}
	if again.Clicked(gtx) {
		aliases := make([]string, len(run.Results))
		for i, result := range run.Results {
			aliases[i] = result.Alias
		}
		e.Ops.RunOn(aliases, run.Command)
	}
	parts := []layout.Widget{common.SectionTitle(th, run.Command, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
			layout.Rigid(kit.Text(th, th.T.Caption, th.R.Fg3, format.Ago(run.Started, e.Now))),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				again.Small, again.Kind, again.Icon, again.Label = true, kit.PlaqueQuiet, icons.Refresh, i18n.T("Run again")
				return again.Layout(gtx, th)
			}),
		)
	})}
	for i, result := range run.Results {
		parts = append(parts, r.answer(gtx, e, strconv.FormatUint(run.ID, 10)+"/"+strconv.Itoa(i), result))
	}
	return func(gtx layout.Context) layout.Dimensions { return common.Stack(gtx, th.Sp.S3, parts...) }
}

// answer is one server's reply: how it ended, and what it wrote.
func (r *Run) answer(gtx layout.Context, e *env.Env, key string, result store.RunResult) layout.Widget {
	th := e.Th
	button := r.copies[key]
	if button == nil {
		button = new(kit.IconPlaque)
		r.copies[key] = button
	}
	output := strings.TrimRight(result.Output, "\n")
	if button.Clicked(gtx) {
		e.Nav.Copy(i18n.Tf("what %s answered", result.Alias), output)
	}
	tone, says := answerWords(result)
	text := output
	if result.Error != "" {
		text = strings.TrimLeft(output+"\n"+result.Error, "\n")
	}
	// one short line stands beside the name, so many servers fit a page
	short := result.Done && text != "" && len(text) <= 90 && !strings.Contains(text, "\n")
	return func(gtx layout.Context) layout.Dimensions {
		beside := short && gtx.Constraints.Max.X >= gtx.Dp(800)
		record := op.Record(gtx.Ops)
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		dims := layout.UniformInset(th.Sp.S3).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return common.Stack(gtx, th.Sp.S2,
				func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
						layout.Rigid(column(beside, 180, kit.Text(th, th.T.Row, th.R.Fg, result.Alias))),
						layout.Rigid(column(beside, 130, kit.Claim(th, appkit.Tone(tone), says))),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							if !beside {
								return layout.Dimensions{Size: gtx.Constraints.Min}
							}
							return kit.Label{Style: th.T.MonoSm, Color: th.R.Fg2, MaxLines: 1}.Layout(gtx, th, text)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if output == "" {
								return layout.Dimensions{}
							}
							button.Small, button.Kind, button.Icon, button.Description = true, kit.PlaqueQuiet, icons.ContentCopy, i18n.T("Copy what it answered")
							return button.Layout(gtx, th)
						}),
					)
				},
				func(gtx layout.Context) layout.Dimensions {
					if text == "" || beside {
						return layout.Dimensions{}
					}
					return kit.Label{Style: th.T.MonoSm, Color: th.R.Fg2}.Layout(gtx, th, text)
				},
			)
		})
		call := record.Stop()
		dims.Size.X = gtx.Constraints.Max.X
		appkit.Well(gtx, th, image.Rectangle{Max: dims.Size})
		call.Add(gtx.Ops)
		return dims
	}
}

// column gives w a set width where the answers stand in columns.
func column(set bool, width unit.Dp, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if set {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(width), gtx.Dp(width)
		}
		return w(gtx)
	}
}

func answerWords(result store.RunResult) (model.Tone, string) {
	switch {
	case !result.Done:
		return model.ToneBusy, i18n.T("Running")
	case result.Error != "":
		return model.ToneBad, i18n.T("Did not finish")
	case result.Exit != 0:
		return model.ToneBad, i18n.Tf("Failed, exit %s", strconv.Itoa(result.Exit))
	case strings.TrimSpace(result.Output) == "":
		return model.ToneAlive, i18n.T("Done, no output")
	}
	return model.ToneAlive, i18n.T("Done")
}

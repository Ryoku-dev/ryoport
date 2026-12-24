package settings

import (
	"strings"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/version"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

var aboutNotes = releaseNoteLines(version.Notes())

func (v *View) layoutAbout(gtx layout.Context, e *env.Env) layout.Dimensions {
	notes := aboutNotes
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Gap: gtx.Dp(21)}.Layout(gtx,
				layout.Rigid(kit.BrandMarkWith(e.Th, 72, appkit.Torii(e.Th))),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(kit.Text(e.Th, e.Th.T.Section, e.Th.R.Fg, "Ryoport "+version.Version)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return wrapText(gtx, e.Th, e.Th.T.Body, e.Th.R.Fg2, i18n.T("Reach your machines from one quiet place."))
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 4}.Layout(gtx, kit.Text(e.Th, e.Th.T.Caption, e.Th.R.Fg3, i18n.T("GPL-3.0-or-later")))
						}),
					)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(notes) == 0 {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 21}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(kit.Text(e.Th, e.Th.T.Title, e.Th.R.Fg, i18n.T("Release notes"))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return column(gtx, len(notes), 6, func(gtx layout.Context, index int) layout.Dimensions {
								return wrapText(gtx, e.Th, e.Th.T.Body, e.Th.R.Fg2, "• "+notes[index])
							})
						})
					}),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 21}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return sectionAction(gtx, e.Th, func(gtx layout.Context) layout.Dimensions {
					v.showKeys.Small, v.showKeys.Kind, v.showKeys.Label = true, kit.PlaqueTonal, i18n.T("Keyboard shortcuts")
					v.openRepo.Small = true
					v.openRepo.Kind, v.openRepo.Icon, v.openRepo.Label = kit.PlaqueTonal, icons.OpenInNew, i18n.T("Open the repository")
					return common.Acts(gtx, e.Th.Sp.S2,
						func(gtx layout.Context) layout.Dimensions { return v.showKeys.Layout(gtx, e.Th) },
						func(gtx layout.Context) layout.Dimensions { return v.openRepo.Layout(gtx, e.Th) })
				})
			})
		}),
	)
}

func releaseNoteLines(notes string) []string {
	var lines []string
	for line := range strings.Lines(notes) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, strings.ReplaceAll(strings.TrimPrefix(line, "- "), "**", ""))
	}
	return lines
}

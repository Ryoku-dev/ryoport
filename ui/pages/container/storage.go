package container

import (
	"gioui.org/layout"
	"github.com/ryoku-dev/ryoport/internal/i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type storageTab struct {
	rows common.Group
	copy []kit.IconPlaque
}

func (s *storageTab) Layout(gtx layout.Context, e *env.Env, c *store.Container) layout.Dimensions {
	th := e.Th
	if len(c.Mounts) == 0 {
		return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, i18n.T("No mounts. What it writes lives inside the container and goes when it is removed."))
	}
	if len(s.copy) < len(c.Mounts) {
		s.copy = make([]kit.IconPlaque, len(c.Mounts))
	}
	rows := make([]common.Row, len(c.Mounts))
	for i, mount := range c.Mounts {
		rows[i] = mountRow(th, mount)
		access, button := rows[i].Control, &s.copy[i]
		if button.Clicked(gtx) {
			e.Nav.Copy(i18n.T("the path"), mount.Source)
		}
		rows[i].Control = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S2)}.Layout(gtx,
				layout.Rigid(access),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if mount.Source == "" {
						return layout.Dimensions{}
					}
					button.Small, button.Kind, button.Icon, button.Description = true, kit.PlaqueQuiet, icons.ContentCopy, i18n.T("Copy where it is on this computer")
					return button.Layout(gtx, th)
				}),
			)
		}
	}
	return s.rows.Layout(gtx, th, rows...)
}

// mountRow is where the container sees a mount, over what it is and where the
// data lives on this computer.
func mountRow(th *theme.Theme, mount docker.Mount) common.Row {
	source := mount.Source
	if mount.Type == "volume" && mount.Name != "" {
		source = mount.Name
	}
	where := mountKind(mount.Type) + " " + source
	if source != mount.Source && mount.Source != "" {
		where += i18n.Tf(", stored at %s", mount.Source)
	}
	title, access := mount.Destination, kit.Text(th, th.T.Caption, th.R.Fg2, i18n.T("Read and write"))
	if mount.ReadOnly {
		access = kit.Text(th, th.T.Caption, th.R.Fg2, i18n.T("Read only"))
	}
	return common.Row{Title: title, Detail: where, Control: access}
}

func mountKind(kind string) string {
	switch kind {
	case "volume":
		return i18n.T("Volume")
	case "bind":
		return i18n.T("Folder from this computer")
	case "tmpfs":
		return i18n.T("In memory, gone when it stops")
	case "":
		return i18n.T("Mount")
	}
	return i18n.Tf("Mount of type %s", kind)
}

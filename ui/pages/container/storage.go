package container

import (
	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/docker"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type storageTab struct{ rows common.Group }

func (s *storageTab) Layout(gtx layout.Context, e *env.Env, c *store.Container) layout.Dimensions {
	th := e.Th
	mounts := func(gtx layout.Context) layout.Dimensions {
		if len(c.Mounts) == 0 {
			return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, "No mounts. What it writes lives inside the container and goes when it is removed.")
		}
		rows := make([]common.Row, len(c.Mounts))
		for i, mount := range c.Mounts {
			rows[i] = mountRow(th, mount)
		}
		return s.rows.Layout(gtx, th, rows...)
	}
	return stack(gtx, th.Sp.S5,
		section(th, "Mounts", mounts),
		section(th, "Environment", func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Body, Color: th.R.Fg2}.Layout(gtx, th, envSentence(c.EnvCount))
		}),
	)
}

func envSentence(count int) string {
	if count == 0 {
		return "It sets no environment variables."
	}
	return "It sets " + countWord(count, "environment variable", "environment variables") + ". Ryoport shows only the count, because the values often hold secrets."
}

// mountRow reads "data → /data" over its kind and where the data lives.
func mountRow(th *theme.Theme, mount docker.Mount) common.Row {
	source := mount.Source
	if mount.Type == "volume" && mount.Name != "" {
		source = mount.Name
	}
	where := mountKind(mount.Type)
	if source != mount.Source && mount.Source != "" {
		where += ", stored at " + mount.Source
	}
	title, access := source+" → "+mount.Destination, kit.Text(th, th.T.Caption, th.R.Fg2, "Read and write")
	if mount.ReadOnly {
		access = kit.Text(th, th.T.Caption, th.R.Fg2, "Read only")
	}
	return common.Row{Title: title, Detail: where, Control: access, Ruled: lineRow(th, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Mono, Color: th.R.Fg}.Layout(gtx, th, title)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 2}.Layout(gtx, th, where)
			}),
		)
	}, access)}
}

func mountKind(kind string) string {
	switch kind {
	case "volume":
		return "Volume"
	case "bind":
		return "Folder from this computer"
	case "tmpfs":
		return "In memory, gone when it stops"
	case "":
		return "Mount"
	}
	return "Mount of type " + kind
}

package machine

import (
	"slices"
	"time"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/internal/vm"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/acts"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

type snapshotState struct {
	take kit.Plaque
	rows common.Group
	acts map[string]*snapshotButtons
}

type snapshotButtons struct {
	restore kit.Plaque
	remove  kit.IconPlaque
}

func (v *View) layoutSnapshots(gtx layout.Context, e *env.Env, resource model.Resource, machine *store.Machine) layout.Dimensions {
	th, s, name := e.Th, &v.snapshots, resource.Name
	if machine == nil {
		return kit.Text(th, th.T.Body, th.R.Fg2, "Snapshot details are not available.")(gtx)
	}
	if s.take.Clicked(gtx) {
		acts.Run(e, resource.ID, "snapshot")
	}
	act, _ := acts.Find(acts.For(e, resource.ID), "snapshot")
	s.take.Kind, s.take.Icon, s.take.Label = kit.PlaqueTonal, icons.Backup, "Take a snapshot"
	take := func(gtx layout.Context) layout.Dimensions {
		if act.Off() {
			gtx = gtx.Disabled()
		}
		s.take.Small = true
		return s.take.Layout(gtx, th)
	}
	kept := userSnapshots(machine.Snapshots)
	if len(kept) == 0 {
		body := "A snapshot keeps the disk as it is, so you can go back when a change goes wrong."
		if act.Off() {
			body = "Not now: " + act.Why + "."
		}
		return kit.Empty{Icon: icons.Backup, Title: "No snapshots yet", Body: body, Actions: []*kit.Plaque{&s.take}}.Layout(gtx, th)
	}

	running := resource.State == model.StateRunning || resource.State == model.StatePaused
	settled := running || resource.State == model.StateStopped
	restart := ""
	if running {
		restart = " It is switched off for that and started again."
	}
	if s.acts == nil {
		s.acts = make(map[string]*snapshotButtons)
	}
	rows := make([]common.Row, len(kept))
	for i, snapshot := range kept {
		tag := snapshot.Name
		b := s.acts[tag]
		if b == nil {
			b = new(snapshotButtons)
			s.acts[tag] = b
		}
		if b.restore.Clicked(gtx) {
			e.Nav.Ask(env.Confirm{
				Title: "Go back to " + tag + "?", Body: "Everything " + name + " wrote since is lost." + restart, Action: "Go back",
				Run: func() { e.Ops.RestoreSnapshot(name, tag) },
			})
		}
		if b.remove.Clicked(gtx) {
			e.Nav.Ask(env.Confirm{
				Title: "Delete the snapshot " + tag + "?", Body: name + " itself stays as it is. The snapshot cannot be brought back.", Action: "Delete snapshot",
				Run: func() { e.Ops.DeleteSnapshot(name, tag) },
			})
		}
		rows[i] = common.Row{Title: tag, Detail: "Taken " + snapshotAge(snapshot, e.Now), Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !settled {
						gtx = gtx.Disabled()
					}
					b.restore.Small, b.restore.Kind, b.restore.Icon, b.restore.Label = true, kit.PlaqueTonal, icons.Restore, "Go back"
					return b.restore.Layout(gtx, th)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if running || !settled {
						gtx = gtx.Disabled()
					}
					b.remove.Small, b.remove.Kind, b.remove.Icon, b.remove.Description = true, kit.PlaqueQuiet, icons.Delete, "Delete this snapshot"
					return b.remove.Layout(gtx, th)
				}),
			)
		}}
	}
	return common.Stack(gtx, th.Sp.S3,
		common.SectionTitle(th, "Newest first", take),
		func(gtx layout.Context) layout.Dimensions { return s.rows.Layout(gtx, th, rows...) },
		func(gtx layout.Context) layout.Dimensions {
			if !running {
				return layout.Dimensions{}
			}
			return common.Quiet(th, th.T.Caption, "Taking one or going back switches "+name+" off for about a minute. Shut it down to delete one.")(gtx)
		},
	)
}

// snapshotAge is how long ago a snapshot was taken, or its date as written.
func snapshotAge(s vm.Snapshot, now time.Time) string {
	at, err := time.Parse(time.RFC3339, s.Date)
	if err != nil {
		return s.Date
	}
	return format.Ago(at, now)
}

// userSnapshots leaves out the one the clean copy is kept in.
func userSnapshots(snapshots []vm.Snapshot) []vm.Snapshot {
	return slices.DeleteFunc(slices.Clone(snapshots), func(s vm.Snapshot) bool { return s.Name == "sealed" })
}

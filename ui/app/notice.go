package app

import (
	"image"
	"slices"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/icons"
	appkit "github.com/ryoku-dev/ryoport/ui/kit"
)

const (
	noticeLife = 4500 * time.Millisecond
	// undoLife stays under the ten seconds the store keeps what was removed
	undoLife = 9 * time.Second
)

// notice is what the bar says for a while about what just happened. It says it
// where the reader's own words go, so it covers nothing.
type notice struct {
	texts   []string
	level   model.EventLevel
	undo    string
	until   time.Time
	turn    anim.Tween
	sweep   anim.Tween
	back    kit.Plaque
	showing bool
	fresh   bool
}

func (n *notice) say(now time.Time, level model.EventLevel, text, undo string) {
	if n.showing && undo == "" && n.undo == "" && level == n.level && alike(n.texts[0], text) {
		if !slices.Contains(n.texts, text) {
			n.texts = append(n.texts, text)
		}
	} else {
		n.texts, n.level, n.undo = []string{text}, level, undo
		n.turn = anim.Tween{}
	}
	n.sweep = anim.Tween{}
	n.showing, n.fresh, n.until = true, true, now.Add(noticeLife)
	if undo != "" {
		n.until = now.Add(undoLife)
	}
}

// named parts "Restarted web on nas" into what was done, to what, and where.
func named(text string) (did, name, where string) {
	if i := strings.LastIndex(text, " on "); i > 0 {
		text, where = text[:i], text[i:]
	}
	i := strings.LastIndexByte(text, ' ')
	return text[:max(0, i)], text[i+1:], where
}

// alike says whether two texts are the same but for the name in them.
func alike(a, b string) bool {
	did, _, where := named(a)
	also, _, there := named(b)
	// the merging below reads English sentences; other languages show the newest
	return len(i18n.Table()) == 0 && did != "" && did == also && where == there
}

// words is one line for all that was said: the same thing done to several is
// said once, with their names.
func (n *notice) words() string {
	out := n.texts[0]
	if len(n.texts) == 1 {
		return out
	}
	did, name, where := named(out)
	out = did + " " + name
	for i, text := range n.texts[1:] {
		join := ", "
		if i == len(n.texts)-2 {
			join = i18n.T(" and ")
		}
		_, name, _ := named(text)
		out += join + name
	}
	return out + where
}

// update ends what was said long enough ago. It stays while held.
func (n *notice) update(gtx layout.Context, e *env.Env, held bool) {
	if !n.showing {
		return
	}
	if n.back.Clicked(gtx) && n.undo != "" {
		e.Ops.Undo(n.undo)
		n.showing = false
		return
	}
	if held || n.back.Hovered() {
		n.until = later(n.until, gtx.Now.Add(time.Second))
	}
	if !gtx.Now.Before(n.until) {
		n.showing = false
		return
	}
	gtx.Execute(op.InvalidateCmd{At: n.until})
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// light runs over the bar once with each thing said.
func (n *notice) light(gtx layout.Context, e *env.Env, size image.Point, corner float32) {
	th := e.Th
	n.sweep.Duration, n.sweep.Curve = 2*th.Spec().Motion.SpatialSlow, th.Spec().Motion.CurveTint
	if n.fresh {
		n.sweep.Set(gtx, 0)
	}
	n.sweep.Set(gtx, 1)
	at := n.sweep.Value(gtx)
	if at >= 1 {
		return
	}
	ink := th.R.Gold
	if n.level == model.EventError {
		ink = th.R.Stone(appkit.Tone(model.ToneBad))
	}
	defer clip.Rect(image.Rect(0, 0, int(float32(size.X)*min(1, 2*at)), size.Y)).Push(gtx.Ops).Pop()
	kit.FillPart(gtx, th, image.Rectangle{Max: size}, corner, palette.WithAlpha(ink, .5*(1-at)))
}

// Layout is the words with a mark for how it went, and the way back. They come
// up from the foot of the bar.
func (n *notice) Layout(gtx layout.Context, e *env.Env) layout.Dimensions {
	th := e.Th
	n.turn.Duration, n.turn.Curve = th.Spec().Motion.Spatial, th.Spec().Motion.CurveMove
	if n.fresh && len(n.texts) == 1 {
		n.turn.Set(gtx, 0)
	}
	n.fresh = false
	n.turn.Set(gtx, 1)
	turned := n.turn.Value(gtx)
	var icon *widget.Icon = icons.Check
	ink := th.R.Gold
	switch n.level {
	case model.EventError:
		icon, ink = icons.Error, th.R.Stone(appkit.Tone(model.ToneBad))
	case model.EventWarn:
		icon, ink = icons.Warning, th.R.Amber
	}
	defer op.Offset(image.Pt(0, int(float32(gtx.Dp(th.Sp.S5))*(1-turned)))).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, min(1, max(0, turned))).Pop()
	return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S3)}.Layout(gtx,
		layout.Rigid(appkit.Icon(th, icon, 20, ink)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return kit.Label{Style: th.T.Body, Color: th.R.Fg, MaxLines: 2}.Layout(gtx, th, n.words())
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if n.undo == "" {
				return layout.Dimensions{}
			}
			n.back.Small, n.back.Kind, n.back.Label = true, kit.PlaqueTonal, i18n.T("Undo")
			return n.back.Layout(gtx, th)
		}),
	)
}

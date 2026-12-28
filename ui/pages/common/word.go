package common

import (
	"image"
	"image/color"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
	"github.com/ryoku-dev/ryoport/internal/i18n"
)

// Word draws a word the program also compares by, such as a tab's name or a
// state a server reports: capitalised and translated. Any other value is only
// capitalised.
func Word(value string) string {
	switch strings.ToLower(value) {
	case "access":
		return i18n.T("Access")
	case "active":
		return i18n.T("Active")
	case "activating":
		return i18n.T("Activating")
	case "apps":
		return i18n.T("Apps")
	case "containers":
		return i18n.T("Containers")
	case "cores":
		return i18n.T("Cores")
	case "disk":
		return i18n.T("Disk")
	case "down":
		return i18n.T("Down")
	case "dynamic":
		return i18n.T("Dynamic")
	case "environment":
		return i18n.T("Environment")
	case "failed":
		return i18n.T("Failed")
	case "hardware":
		return i18n.T("Hardware")
	case "healthy":
		return i18n.T("Healthy")
	case "images":
		return i18n.T("Images")
	case "inactive":
		return i18n.T("Inactive")
	case "local":
		return i18n.T("Local")
	case "logs":
		return i18n.T("Logs")
	case "machines":
		return i18n.T("Machines")
	case "memory":
		return i18n.T("Memory")
	case "network":
		return i18n.T("Network")
	case "networks":
		return i18n.T("Networks")
	case "off":
		return i18n.T("Off")
	case "overview":
		return i18n.T("Overview")
	case "paused":
		return i18n.T("Paused")
	case "remote":
		return i18n.T("Remote")
	case "running":
		return i18n.T("Running")
	case "services":
		return i18n.T("Services")
	case "sharing":
		return i18n.T("Sharing")
	case "slow":
		return i18n.T("Slow")
	case "snapshots":
		return i18n.T("Snapshots")
	case "stopped":
		return i18n.T("Stopped")
	case "storage":
		return i18n.T("Storage")
	case "tunnels":
		return i18n.T("Tunnels")
	case "unhealthy":
		return i18n.T("Unhealthy")
	case "up":
		return i18n.T("Up")
	case "volumes":
		return i18n.T("Volumes")
	case "warn":
		return i18n.T("Warn")
	case "unknown":
		return i18n.T("Unknown")
	}
	first, size := utf8.DecodeRuneInString(value)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + value[size:]
}

// Words is Word for each of a row of tabs.
func Words(values []string) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = Word(value)
	}
	return out
}

// TextWidth is how wide words are on one line, measured like the kit's rail does
func TextWidth(gtx layout.Context, th *theme.Theme, style theme.TextStyle, words string) int {
	measure := gtx
	measure.Ops = new(op.Ops)
	measure.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	return kit.Label{Style: style, Color: th.R.Fg2, MaxLines: 1}.Layout(measure, th, words).Size.X
}

// Fit is kit.Text but a bit smaller when that keeps the words whole
func Fit(th *theme.Theme, style theme.TextStyle, ink color.NRGBA, words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return kit.Text(th, FitStyle(gtx, th, style, words), ink, words)(gtx)
	}
}

// FitStyle shrinks style so all parts fit one line, under 10/12 it gets hard to
// read so it keeps the size and the text ends in dots like before
func FitStyle(gtx layout.Context, th *theme.Theme, style theme.TextStyle, parts ...string) theme.TextStyle {
	room, wide := gtx.Constraints.Max.X, 0
	for _, words := range parts {
		wide += TextWidth(gtx, th, style, words)
	}
	if wide <= room {
		return style
	}
	small := Shrink(gtx, style, float32(room-1)/float32(wide))
	if float32(small.Size) < float32(style.Size)*10/12-.01 {
		return style
	}
	return small
}

// Shrink rounds down to a whole pixel, gio rounds to the nearest one and then
// the text is as wide as before
func Shrink(gtx layout.Context, style theme.TextStyle, share float32) theme.TextStyle {
	full := float32(gtx.Sp(style.Size))
	share = float32(int(full*share+.01)) / full
	style.Size, style.Line = style.Size*unit.Sp(share), style.Line*unit.Sp(share)
	return style
}

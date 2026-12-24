package server

import (
	"strconv"
	"strings"
	"time"

	"github.com/ryoku-dev/ryoport/internal/i18n"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoport/internal/model"
	"github.com/ryoku-dev/ryoport/internal/remote"
	"github.com/ryoku-dev/ryoport/internal/store"
	"github.com/ryoku-dev/ryoport/ui/env"
	"github.com/ryoku-dev/ryoport/ui/format"
	"github.com/ryoku-dev/ryoport/ui/icons"
	"github.com/ryoku-dev/ryoport/ui/pages/common"
)

// The ways a tunnel leads.
const (
	tunnelHere = iota
	tunnelThere
	tunnelProxy
)

type tunnelsTab struct {
	close map[string]*tunnelButtons
	rows  common.Group

	way              kit.Filters
	kind             int
	port, host, dest kit.TextField
	open             kit.Plaque
	err              string
	// asked is the tunnel being opened, and since when. The fields keep their
	// text until it is open, so a mistake can be put right.
	asked   string
	askedAt time.Time
}

type tunnelButtons struct {
	close kit.Plaque
	copy  kit.IconPlaque
}

func (t *tunnelsTab) reset() {
	t.err, t.asked, t.close = "", "", nil
	for _, field := range []*kit.TextField{&t.port, &t.host, &t.dest} {
		field.SetText("")
	}
}

func (t *tunnelsTab) Layout(gtx layout.Context, e *env.Env, server *store.Server) layout.Dimensions {
	th := e.Th
	t.settle(e, server)
	if e.Nav.TakeFocusTunnel() {
		t.port.Focus(gtx)
	}
	if t.close == nil {
		t.close = make(map[string]*tunnelButtons)
	}
	rows := make([]common.Row, len(server.Tunnels))
	for i, tunnel := range server.Tunnels {
		b := t.close[tunnel.ID]
		if b == nil {
			b = new(tunnelButtons)
			t.close[tunnel.ID] = b
		}
		if b.close.Clicked(gtx) {
			e.Ops.CloseTunnel(tunnel.ID)
		}
		title, detail, address := tunnelWords(tunnel, server.Alias)
		if b.copy.Clicked(gtx) {
			e.Nav.Copy(address, address)
		}
		if tunnel.Opened > 0 {
			detail += i18n.Tf(". Opened %s", format.Ago(time.Unix(tunnel.Opened, 0), e.Now))
		}
		rows[i] = common.Row{Title: title, Detail: detail, Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(th.Sp.S1)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					b.copy.Small, b.copy.Kind, b.copy.Icon, b.copy.Description = true, kit.PlaqueQuiet, icons.ContentCopy, i18n.Tf("Copy %s", address)
					return b.copy.Layout(gtx, th)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					b.close.Small, b.close.Kind, b.close.Icon, b.close.Label = true, kit.PlaqueTonal, icons.Close, i18n.T("Close")
					return b.close.Layout(gtx, th)
				}),
			)
		}}
	}
	list := common.OnCard(th, common.Quiet(th, th.T.Body, i18n.T("None. They stay open until you close them or this computer sleeps.")))
	if len(rows) > 0 {
		list = func(gtx layout.Context) layout.Dimensions { return t.rows.Layout(gtx, th, rows...) }
	}
	return common.Stack(gtx, th.Sp.S5,
		common.Section(th, i18n.T("Open now"), list),
		common.Section(th, i18n.T("Open a tunnel"), common.OnCard(th, func(gtx layout.Context) layout.Dimensions { return t.layoutForm(gtx, e, server) })),
	)
}

func (t *tunnelsTab) layoutForm(gtx layout.Context, e *env.Env, server *store.Server) layout.Dimensions {
	th := e.Th
	submit := consumeDraftSubmit(gtx, &t.port, &t.host, &t.dest)
	if (t.open.Clicked(gtx) || submit) && t.asked == "" {
		spec, problem := tunnelSpec(t.kind, t.port.Text(), t.host.Text(), t.dest.Text())
		if t.err = problem; problem == "" {
			t.asked, t.askedAt = spec, e.Now
			e.Ops.OpenTunnel(server.Alias, spec)
		}
	}
	says := [...]string{
		i18n.Tf("A port of this computer leads to something %s can reach, such as a database or a web page only it sees.", server.Alias),
		i18n.Tf("A port on %s leads back to something this computer can reach.", server.Alias),
		i18n.Tf("Programs that use this port as their SOCKS proxy go out through %s.", server.Alias),
	}
	first, second := i18n.T("Port here"), i18n.T("Port there")
	if t.kind == tunnelThere {
		first, second = i18n.Tf("Port on %s", server.Alias), i18n.T("Port here")
	}
	field := func(f *kit.TextField, label, example string, width unit.Dp) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(width))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			f.Mono, f.Label, f.Placeholder = true, label, example
			return f.Layout(gtx, th)
		}
	}
	fields := []layout.Widget{field(&t.port, first, "8080", 128)}
	if t.kind != tunnelProxy {
		fields = append(fields, field(&t.host, i18n.T("Host"), "localhost", 200), field(&t.dest, second, "80", 128))
	}
	return common.Stack(gtx, th.Sp.S3,
		func(gtx layout.Context) layout.Dimensions {
			t.way.Labels, t.way.Selected = []string{i18n.T("Reach in"), i18n.T("Share out"), i18n.T("SOCKS proxy")}, t.kind
			dims := t.way.Layout(gtx, th)
			if kind, ok := t.way.Changed(); ok {
				t.kind, t.err = kind, ""
			}
			return dims
		},
		common.Quiet(th, th.T.Caption, says[t.kind]),
		func(gtx layout.Context) layout.Dimensions { return common.Acts(gtx, th.Sp.S3, fields...) },
		func(gtx layout.Context) layout.Dimensions {
			if t.err == "" {
				return layout.Dimensions{}
			}
			return kit.Label{Style: th.T.Body, Color: th.R.Jasper}.Layout(gtx, th, t.err)
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			t.open.Kind, t.open.Icon, t.open.Label, t.open.Busy = kit.PlaqueTonal, icons.SwapHoriz, i18n.T("Open tunnel"), t.asked != ""
			return t.open.Layout(gtx, th)
		},
	)
}

// settle clears the fields when the tunnel asked for is open, and shows why
// when it could not be opened.
func (t *tunnelsTab) settle(e *env.Env, server *store.Server) {
	if t.asked == "" {
		return
	}
	for _, tunnel := range server.Tunnels {
		if strings.HasSuffix(t.asked, ":"+tunnel.Spec) || t.asked == tunnel.Spec {
			t.asked, t.err = "", ""
			t.port.SetText("")
			t.dest.SetText("")
			return
		}
	}
	for _, event := range e.Snap.Events {
		if event.At.Before(t.askedAt) {
			break
		}
		if event.Target == model.NewID(model.KindServer, server.Alias) && event.Level == model.EventError && strings.HasPrefix(event.Text, i18n.Tf("Couldn't open tunnel to %s", server.Alias)) {
			t.asked, t.err = "", event.Detail
			return
		}
	}
	if e.Now.Sub(t.askedAt) > 30*time.Second {
		t.asked, t.err = "", i18n.T("It did not open. Activity may say why.")
	}
}

// tunnelSpec writes the fields as the tunnel's short form.
func tunnelSpec(kind int, port, host, dest string) (spec, problem string) {
	port, host, dest = strings.TrimSpace(port), strings.TrimSpace(host), strings.TrimSpace(dest)
	valid := func(text string) bool { n, err := strconv.Atoi(text); return err == nil && n > 0 && n < 65536 }
	if host == "" {
		host = "localhost"
	}
	if dest == "" {
		dest = port
	}
	if !valid(port) || kind != tunnelProxy && !valid(dest) {
		return "", i18n.T("Use port numbers from 1 to 65535, such as 8080 and 80.")
	}
	switch kind {
	case tunnelThere:
		spec = "R:" + port + ":" + host + ":" + dest
	case tunnelProxy:
		spec = "D:" + port
	default:
		spec = "L:" + port + ":" + host + ":" + dest
	}
	if _, _, err := remote.ParseTunnelSpec(spec); err != nil {
		return "", i18n.T("The host may hold letters, numbers, dots and dashes.")
	}
	return spec, ""
}

// tunnelWords says where an open tunnel leads, and the address to use it by.
func tunnelWords(tunnel remote.Tunnel, alias string) (title, detail, address string) {
	parts := strings.Split(tunnel.Spec, ":")
	if len(parts) == 4 {
		parts = parts[1:]
	}
	switch {
	case tunnel.Kind == "dynamic":
		address = "localhost:" + parts[len(parts)-1]
		return address, i18n.Tf("SOCKS proxy through %s", alias), address
	case len(parts) != 3:
		return tunnel.Spec, common.Word(tunnel.Kind), tunnel.Spec
	case tunnel.Kind == "remote":
		address = alias + ":" + parts[0]
		return address, i18n.Tf("Leads back to %s:%s here", parts[1], parts[2]), address
	}
	address = "localhost:" + parts[0]
	return address, i18n.Tf("Leads to %s:%s on %s", parts[1], parts[2], alias), address
}

package ui

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// remoteRefresh is how often the Remote Server dialog reads the connection's health.
const remoteRefresh = 500 * time.Millisecond

// connectRemote shows room on cfg's server in place of the session open: a local simulation is
// saved and stopped, a connection closed.
func (s *viewerState) connectRemote(cfg remoteLaunch, room string) {
	s.syncViewerState()
	s.remoteConfig = cfg
	s.session.openRemote(cfg, room)
	s.page = worldPage
	s.cam.SelectedX, s.cam.SelectedY, s.cam.FollowID = -1, -1, ""
	s.followCam = false
	s.world.selectedStackIdx = 0
	s.motion.reset()
	s.painter.ClearUnitTracking()
}

// switchToLocal closes the server connection and opens the local simulation, from its save.
func (s *viewerState) switchToLocal() {
	s.SetState(func() {
		s.session.stopRemote()
		s.startLocalSim(false)
	})
	s.signal.Notify()
}

func (s *viewerState) openRemoteDialog() {
	overlay.ShowDialog(s.Context(), func(close func()) core.Widget { return remoteDialog{viewer: s, close: close} })
}

// remoteDialog connects to a Screeps server, reconnects, or goes back to the local simulation.
type remoteDialog struct {
	core.StatefulBase
	viewer *viewerState
	close  func()
}

func (d remoteDialog) CreateState() core.State { return &remoteDialogState{dialog: d} }

type remoteDialogState struct {
	core.StateBase
	dialog                     remoteDialog
	url, email, password, room string
	reveal                     bool
	stop                       context.CancelFunc
}

func (d *remoteDialogState) InitState() {
	v := d.dialog.viewer
	cfg := v.remoteConfig
	d.url, d.email, d.password = cfg.serverURL, cfg.username, cfg.password
	d.room = v.snap.Room
	if d.room == "" {
		d.room = v.initRoom
	}
	// Health changes off the UI goroutine; read it again while the dialog is open.
	ctx, stop := context.WithCancel(context.Background())
	d.stop = stop
	post := d.Poster()
	go func() {
		t := time.NewTicker(remoteRefresh)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				post(func() {
					if ctx.Err() == nil && d.dialog.viewer.session.remote != nil {
						d.SetState(func() {})
					}
				})
			}
		}
	}()
}

func (d *remoteDialogState) Dispose() { d.stop() }

func (d *remoteDialogState) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	client := d.dialog.viewer.session.remote
	body := []core.Widget{
		d.header(th, client),
		d.serverField(),
		basic.Row{Spacing: 12, Children: []core.Widget{
			basic.Expanded{Child: field.Input{Label: "Email", Value: d.email, OnChange: func(v string) { d.SetState(func() { d.email = v }) }, OnSubmit: d.submit}},
			basic.Expanded{Child: d.passwordField(th)},
		}},
		basic.Row{Spacing: 12, Children: []core.Widget{
			basic.Expanded{Child: field.Input{Label: "Initial Room", Value: d.room, Placeholder: "W9N7", OnChange: func(v string) { d.SetState(func() { d.room = v }) }, OnSubmit: d.submit}},
			basic.Expanded{Child: basic.SizedBox{}},
		}},
	}
	if client != nil {
		body = append(body, connectionBanner(th, d.dialog.viewer.remoteConfig.serverURL, client.Health()))
	}
	body = append(body, basic.Row{Spacing: 12, Children: d.actions()})
	return overlay.Dialog{Width: 560, Content: basic.Column{Cross: layout.CrossStretch, Spacing: 14, Children: body}}
}

func (d *remoteDialogState) header(th *theme.Theme, client *screeps.Client) core.Widget {
	sty := styleOf(th)
	dot, label := th.Color.Ink3, "Local simulation"
	if client != nil {
		dot, label = healthLook(sty.Status.Success, sty.Status.Warning, sty.Status.Danger, client.Health())
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
		basic.SizedBox{Width: 20, Height: 20, Child: control.CustomPaint{Painter: iconPainter{path: icons.Glyph("server"), color: sty.Status.Info}}},
		basic.Expanded{Child: basic.Text{Content: "Remote Server", Style: th.Text.Title}},
		basic.Container{Width: 8, Height: 8, Radius: 4, Color: dot},
		basic.Text{Content: label, Style: th.Text.Body.WithColor(dot)},
		basic.SizedBox{Width: 4},
		widgets.IconButton("Close Remote Server", "Close (Esc)", icons.Glyph("close"), false, d.dialog.close),
	}}
}

// healthLook is the colour and the word for h.
func healthLook(ok, pending, failed geom.Color, h screeps.Health) (geom.Color, string) {
	switch {
	case h.Connected:
		return ok, "Connected"
	case h.Problem != "":
		return failed, "Retrying"
	default:
		return pending, "Connecting…"
	}
}

// serverField is the server URL, offering the servers connected to before.
func (d *remoteDialogState) serverField() core.Widget {
	recent := d.dialog.viewer.servers.list()
	return field.Autocomplete[recentServer]{
		Label: "Server URL", Value: d.url, Placeholder: "http://localhost:21025",
		Suggestions: func(q string) []recentServer {
			var out []recentServer
			for _, s := range recent {
				if q == "" || q == s.URL || strings.Contains(s.URL, strings.TrimSpace(q)) {
					out = append(out, s)
				}
			}
			return out
		},
		Format:   func(s recentServer) string { return s.URL },
		OnChange: func(v string) { d.SetState(func() { d.url = v }) },
		OnSelect: func(s recentServer) {
			d.SetState(func() {
				d.url = s.URL
				if s.Email != "" {
					d.email = s.Email
				}
			})
		},
		OnSubmit: d.submit,
	}
}

// passwordField is a password field with a button inside it that shows the password.
func (d *remoteDialogState) passwordField(th *theme.Theme) core.Widget {
	const eye = 30
	across := max((theme.ControlHeight-th.Text.Body.Size*th.Text.Body.LineHeight)/2, 0)
	tip := "Show password"
	if d.reveal {
		tip = "Hide password"
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: theme.Space4, Children: []core.Widget{
		basic.Text{Content: "Password", Style: th.Text.Caption.WithColor(th.Color.Ink2)},
		basic.Stack{Children: []core.Widget{
			field.Input{
				Label: "Password", HideLabel: true, Value: d.password, Obscure: !d.reveal,
				Padding:  geom.Insets{Left: theme.Space10, Right: eye, Top: across, Bottom: across},
				OnChange: func(v string) { d.SetState(func() { d.password = v }) }, OnSubmit: d.submit,
			},
			basic.Positioned{Right: 3, Top: 3, AnchorRight: true, Child: widgets.IconButton("Show password", tip, icons.Glyph("eye"), d.reveal, func() { d.SetState(func() { d.reveal = !d.reveal }) })},
		}},
	}}
}

// connectionBanner says how the connection to server stands.
func connectionBanner(th *theme.Theme, server string, h screeps.Health) core.Widget {
	sty := styleOf(th)
	host := server
	if u, err := url.Parse(server); err == nil && u.Host != "" {
		host = u.Hostname()
	}
	ink, _ := healthLook(sty.Status.Success, sty.Status.Warning, sty.Status.Danger, h)
	var title, detail string
	switch {
	case h.Connected:
		title = "Connected to " + host
		var parts []string
		switch {
		case h.Latency >= time.Millisecond:
			parts = append(parts, fmt.Sprintf("Latency %d ms", h.Latency.Milliseconds()))
		case h.Latency > 0:
			parts = append(parts, "Latency <1 ms")
		}
		if h.Protocol > 0 {
			parts = append(parts, fmt.Sprintf("Protocol %d", h.Protocol))
		}
		if h.Player != "" {
			parts = append(parts, "Player "+h.Player)
		}
		detail = strings.Join(parts, "  ·  ")
	case h.Problem != "":
		title, detail = "Can't connect to "+host, h.Problem+". Retrying."
	default:
		title = "Connecting to " + host + "…"
	}
	lines := []core.Widget{basic.Text{Content: title, Style: th.Text.Body.WithColor(ink).WithMaxLines(1)}}
	if detail != "" {
		lines = append(lines, widgets.Muted(th, detail))
	}
	return basic.Container{
		Color: ink.WithAlpha(.08), Radius: th.Radius.Control, Padding: geom.Symmetric(14, 10),
		Border: paint.Stroke{Width: 1, Color: ink.WithAlpha(.6)},
		Child:  basic.Column{Size: layout.MainMin, Spacing: 2, Children: lines},
	}
}

func (d *remoteDialogState) actions() []core.Widget {
	var connect func()
	if d.target() != (remoteLaunch{}) {
		connect = d.connect
	}
	if d.dialog.viewer.session.remote == nil {
		return []core.Widget{
			basic.Expanded{Child: control.Button{Label: "Cancel", OnPress: d.dialog.close}},
			basic.Expanded{Flex: 2, Child: control.Button{Label: "Connect", Icon: icons.Glyph("server"), Style: control.ButtonPrimary, OnPress: connect}},
		}
	}
	return []core.Widget{
		basic.Expanded{Child: control.Button{Label: "Reconnect", Icon: icons.Glyph("reset"), OnPress: connect}},
		basic.Expanded{Flex: 2, Child: control.Button{Label: "Switch to Local Sim", Icon: icons.Glyph("world"), Style: control.ButtonPrimary, OnPress: func() {
			d.dialog.close()
			d.dialog.viewer.switchToLocal()
		}}},
	}
}

// target is the server the fields name, or nothing when the URL or the email is missing.
func (d *remoteDialogState) target() remoteLaunch {
	server, email := strings.TrimSpace(d.url), strings.TrimSpace(d.email)
	if server == "" || email == "" {
		return remoteLaunch{}
	}
	if !strings.Contains(server, "://") {
		server = "http://" + server
	}
	if u, err := url.Parse(server); err != nil || u.Host == "" {
		return remoteLaunch{}
	}
	return remoteLaunch{serverURL: server, username: email, password: d.password}
}

func (d *remoteDialogState) submit(string) {
	if d.target() != (remoteLaunch{}) {
		d.connect()
	}
}

// connect opens the fields' server, at the room asked for or the one in view, and keeps the
// dialog open to show how it goes.
func (d *remoteDialogState) connect() {
	cfg, v := d.target(), d.dialog.viewer
	room := strings.ToUpper(strings.TrimSpace(d.room))
	if room == "" {
		room = v.launchRoom
	}
	v.servers.use(recentServer{URL: cfg.serverURL, Email: cfg.username})
	v.SetState(func() { v.connectRemote(cfg, room) })
	v.signal.Notify()
	d.SetState(func() { d.url = cfg.serverURL })
}

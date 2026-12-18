package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/semantics"

	"go-screeps/internal/screeps/screepstest"
)

// remoteViewer is the whole viewer, launched on a fake server with a local simulation to switch to.
type remoteViewer struct {
	t      *testing.T
	tt     *gowakutest.Tester
	server string
}

func newRemoteViewer(t *testing.T, password string) *remoteViewer {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := screepstest.Server(t)
	remote := remoteLaunch{serverURL: srv.URL, username: "me@example.com", password: password}
	local := localLaunch{
		source: generatedWorld{}, bots: embeddedBots{}, statePath: filepath.Join(t.TempDir(), "world.json"),
		tickPeriod: 250 * time.Millisecond, seed: 1,
	}
	app := viewerApp{room: "W1N1", launch: remote, remote: remote, local: local}
	tt := gowakutest.New(t, app, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	return &remoteViewer{t: t, tt: tt, server: srv.URL}
}

func (v *remoteViewer) disabled(label string) bool {
	n, ok := v.tt.Find(label)
	return ok && n.State&semantics.Disabled != 0
}

func (v *remoteViewer) shows(label string) bool { _, ok := v.tt.Find(label); return ok }

func (v *remoteViewer) showsPrefix(prefix string) bool {
	_, ok := v.tt.FindFunc(func(n *gowakutest.Node) bool { return strings.HasPrefix(n.Label, prefix) })
	return ok
}

// wait waits for done, then lets a closing dialog finish closing.
func (v *remoteViewer) wait(done func() bool) {
	v.t.Helper()
	v.tt.WaitUntil(done, 5*time.Second)
	v.tt.Settle()
}

// The server button opens the dialog; it shows the connection, switches to the local simulation
// and connects again, and Open and Save are off while the viewer shows the server.
func TestRemoteServerDialog(t *testing.T) {
	v := newRemoteViewer(t, screepstest.Password)
	if !v.disabled("Open world") || !v.disabled("Save world") {
		t.Error("Open or Save is on in a remote session")
	}
	v.tt.Tap("Remote Server")
	v.wait(func() bool { return v.showsPrefix("Connected to 127.0.0.1") })
	if !v.showsPrefix("Latency") || !v.showsPrefix("Latency <1 ms  ·  Protocol 14  ·  Player Hivemind") {
		t.Errorf("no connection details:\n%s", v.tt.Dump())
	}

	v.tt.Tap("Switch to Local Sim")
	v.wait(func() bool {
		return !v.disabled("Open world") && !v.disabled("Save world") && !v.shows("Switch to Local Sim")
	})

	v.tt.Tap("Remote Server")
	v.tt.Settle()
	if !v.shows("Local simulation") || v.showsPrefix("Connected to") || v.disabled("Connect") {
		t.Fatalf("local dialog:\n%s", v.tt.Dump())
	}
	v.tt.Tap("Connect")
	v.wait(func() bool { return v.showsPrefix("Connected to 127.0.0.1") })
	v.tt.Tap("Close Remote Server")
	v.tt.Settle()
	if !v.disabled("Open world") || !v.disabled("Save world") {
		t.Errorf("Open or Save is on after connecting:\n%s", v.tt.Dump())
	}
	if got := defaultRecentServers().list(); len(got) != 1 || got[0].URL != v.server || got[0].Email != "me@example.com" {
		t.Errorf("recent servers %+v", got)
	}
}

// A refused sign-in shows why, and the password typed in the field is the one used next.
func TestRemoteServerWrongPassword(t *testing.T) {
	v := newRemoteViewer(t, "wrong")
	v.tt.Tap("Remote Server")
	v.wait(func() bool { return v.showsPrefix("Can't connect to 127.0.0.1") })
	if !v.showsPrefix("signin failed: unauthorized") {
		t.Errorf("no reason:\n%s", v.tt.Dump())
	}
	n, _ := v.tt.Find("Password")
	if n.State&semantics.Obscured == 0 {
		t.Error("password shows")
	}
	v.tt.Tap("Show password")
	v.tt.Settle()
	if n, _ := v.tt.Find("Password"); n.State&semantics.Obscured != 0 {
		t.Error("Show password left it hidden")
	}
	v.tt.Tap("Password")
	v.tt.Key(input.KeyA, input.ModControl)
	v.tt.Type(screepstest.Password)
	v.tt.Tap("Reconnect")
	v.wait(func() bool { return v.showsPrefix("Connected to 127.0.0.1") })
}

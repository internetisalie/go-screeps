// Package screepstest is a fake Screeps private server for tests.
package screepstest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

// Password is the password Server signs in with.
const Password = "secret"

// Player is the user Server signs in as.
const Player = "Hivemind"

// Server answers sign-in, version, me, terrain and the socket as a private server does, with
// protocol 14. A sign-in with a password other than Password fails as unauthorized.
func Server(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	mux.HandleFunc("/api/auth/signin", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Email, Password string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Password != Password {
			reply(w, map[string]any{"error": "unauthorized"})
			return
		}
		reply(w, map[string]any{"ok": 1, "token": "tok"})
	})
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, _ *http.Request) { reply(w, map[string]any{"ok": 1, "protocol": 14}) })
	mux.HandleFunc("/api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Token") != "tok" {
			reply(w, map[string]any{"error": "unauthorized"})
			return
		}
		reply(w, map[string]any{"ok": 1, "username": Player})
	})
	mux.HandleFunc("/api/game/room-terrain", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"ok": 1, "terrain": []map[string]string{{"room": "W1N1", "terrain": strings.Repeat("0", 2500)}}})
	})
	up := websocket.Upgrader{}
	mux.HandleFunc("/socket/websocket", func(w http.ResponseWriter, r *http.Request) {
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

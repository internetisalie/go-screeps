package screeps

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// RoomObject represents a live object in a Screeps room.
type RoomObject struct {
	ID       string         `json:"_id"`
	Type     string         `json:"type"`
	Room     string         `json:"room"`
	X        int            `json:"x"`
	Y        int            `json:"y"`
	User     string         `json:"user,omitempty"`
	Name     string         `json:"name,omitempty"`
	Hits     int            `json:"hits,omitempty"`
	HitsMax  int            `json:"hitsMax,omitempty"`
	Level    int            `json:"level,omitempty"`
	Energy   int            `json:"energy,omitempty"`
	Store    map[string]any `json:"store,omitempty"`
	Spawning map[string]any `json:"spawning,omitempty"`
	Raw      map[string]any `json:"-"`
}

// VisualOp represents a single RoomVisual drawing command from a bot.
type VisualOp struct {
	Type string
	X    float32
	Y    float32
	X2   float32
	Y2   float32
	W    float32
	H    float32
	R    float32
	Text string
	Pts  [][2]float32
	Fill string
	Col  string
	Opac float32
	SW   float32
}

// RoomSnapshot is an immutable snapshot of a room for rendering.
type RoomSnapshot struct {
	Room     string
	Terrain  string // 2500 chars: '0' plain, '1' wall, '2' swamp
	GameTime int64
	Objects  []RoomObject
	Visuals  []VisualOp
	Users    map[string]string // userId -> username
	Status   string
}

// Client manages HTTP + WebSocket communication with a Screeps private server.
type Client struct {
	baseURL  string
	email    string
	password string
	http     *http.Client

	mu       sync.RWMutex
	token    string
	room     string
	terrain  string
	gameTime int64
	objects  map[string]map[string]any
	visuals  []VisualOp
	users    map[string]string
	status   string

	health Health

	wsMu sync.Mutex
	conn *websocket.Conn

	onUpdate func()
}

// NewClient creates a new Screeps client targeting baseURL (e.g. http://localhost:21025).
func NewClient(baseURL, email, password string, onUpdate func()) *Client {
	return &Client{
		baseURL:  strings.TrimRight(baseURL, "/"),
		email:    email,
		password: password,
		http:     &http.Client{Timeout: 10 * time.Second},
		objects:  make(map[string]map[string]any),
		users:    map[string]string{"2": "Invader", "3": "Source Keeper"},
		status:   "Connecting...",
		onUpdate: onUpdate,
	}
}

// Health is how the connection to the server stands.
type Health struct {
	// Connected says the socket is open and signed in.
	Connected bool
	// Problem is why the last attempt failed while the client retries; empty while connected or
	// before the first attempt ends.
	Problem string
	// Latency is the round trip of the last /api/version request.
	Latency time.Duration
	// Protocol is the API protocol the server reports; 0 when it reports none.
	Protocol int
	// Player is the signed-in user's name, from /api/auth/me.
	Player string
}

// pingEvery is how often a connected client measures its latency.
const pingEvery = 10 * time.Second

// Health reports how the connection stands.
func (c *Client) Health() Health {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.health
}

// Snapshot returns a thread-safe copy of the current room state.
func (c *Client) Snapshot() RoomSnapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()

	objs := make([]RoomObject, 0, len(c.objects))
	for id, raw := range c.objects {
		obj := parseRoomObject(id, raw)
		objs = append(objs, obj)
	}
	users := make(map[string]string, len(c.users))
	maps.Copy(users, c.users)
	visuals := make([]VisualOp, len(c.visuals))
	copy(visuals, c.visuals)
	return RoomSnapshot{
		Room:     c.room,
		Terrain:  c.terrain,
		GameTime: c.gameTime,
		Objects:  objs,
		Visuals:  visuals,
		Users:    users,
		Status:   c.status,
	}
}

// Start connects to the server, signs in, fetches terrain for initialRoom, and streams ticks.
func (c *Client) Start(ctx context.Context, initialRoom string) {
	c.SwitchRoom(ctx, initialRoom)

	for {
		if ctx.Err() != nil {
			return
		}
		if err := c.runSession(ctx); err != nil && ctx.Err() == nil {
			c.mu.Lock()
			c.health.Connected, c.health.Problem = false, err.Error()
			c.mu.Unlock()
			c.setStatus(fmt.Sprintf("Disconnected (%v) — retrying...", err))
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}
}

// SwitchRoom changes the active room subscription and fetches its terrain.
func (c *Client) SwitchRoom(ctx context.Context, room string) {
	room = strings.ToUpper(strings.TrimSpace(room))
	if room == "" {
		return
	}

	c.mu.Lock()
	oldRoom := c.room
	if oldRoom == room && c.terrain != "" {
		c.mu.Unlock()
		return
	}
	c.room = room
	c.terrain = ""
	c.objects = make(map[string]map[string]any)
	c.visuals = nil
	c.mu.Unlock()

	go func() {
		terrain, err := c.fetchTerrain(ctx, room)
		if ctx.Err() != nil {
			return
		}
		c.mu.Lock()
		if c.room == room {
			if err != nil {
				c.status = fmt.Sprintf("Terrain error (%s): %v", room, err)
			} else {
				c.terrain = terrain
			}
		}
		c.mu.Unlock()
		c.notify()
	}()

	c.wsMu.Lock()
	conn := c.conn
	if conn != nil {
		if oldRoom != "" && oldRoom != room {
			_ = conn.WriteMessage(websocket.TextMessage, []byte("unsubscribe room:"+oldRoom))
		}
		_ = conn.WriteMessage(websocket.TextMessage, []byte("subscribe room:"+room))
	}
	c.wsMu.Unlock()
	c.notify()
}

func (c *Client) runSession(ctx context.Context) error {
	token, err := c.signIn(ctx)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.token = token
	room := c.room
	c.mu.Unlock()
	c.measure(ctx)
	if player, err := c.player(ctx, token); err == nil {
		c.mu.Lock()
		c.health.Player = player
		c.mu.Unlock()
	}

	if room != "" {
		if terrain, err := c.fetchTerrain(ctx, room); err == nil {
			c.mu.Lock()
			if c.room == room {
				c.terrain = terrain
			}
			c.mu.Unlock()
		}
	}

	u, err := url.Parse(c.baseURL)
	if err != nil {
		return err
	}
	if u.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	u.Path = "/socket/websocket"

	conn, resp, err := websocket.DefaultDialer.DialContext(ctx, u.String(), nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close() // the handshake response; a failed one carries the server's reason
	}
	if err != nil {
		return err
	}

	stop := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer stop()

	defer func() {
		c.wsMu.Lock()
		if c.conn == conn {
			c.conn = nil
		}
		c.wsMu.Unlock()
		_ = conn.Close()
	}()

	if err := conn.WriteMessage(websocket.TextMessage, []byte("auth "+token)); err != nil {
		return err
	}

	c.wsMu.Lock()
	c.conn = conn
	c.wsMu.Unlock()

	c.mu.Lock()
	c.health.Connected, c.health.Problem = true, ""
	c.mu.Unlock()
	c.setStatus("Connected")
	go c.ping(ctx, conn)

	// Wait briefly for auth ok, then subscribe to current room.
	subscribed := false
	return readRoomUpdates(ctx, conn, c, subscribed)
}

func readRoomUpdates(ctx context.Context, conn *websocket.Conn, c *Client, subscribed bool) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		msg := string(raw)
		if strings.HasPrefix(msg, "gz:") {
			dec, err := decodeGzip(msg[3:])
			if err == nil {
				msg = dec
			}
		}

		if strings.HasPrefix(msg, "auth ok") {
			c.mu.RLock()
			curRoom := c.room
			c.mu.RUnlock()
			if curRoom != "" {
				c.wsMu.Lock()
				_ = conn.WriteMessage(websocket.TextMessage, []byte("subscribe room:"+curRoom))
				c.wsMu.Unlock()
				subscribed = true
			}
			continue
		}

		if !subscribed && strings.HasPrefix(msg, "time ") {
			c.mu.RLock()
			curRoom := c.room
			c.mu.RUnlock()
			if curRoom != "" {
				c.wsMu.Lock()
				_ = conn.WriteMessage(websocket.TextMessage, []byte("subscribe room:"+curRoom))
				c.wsMu.Unlock()
				subscribed = true
			}
		}

		if strings.HasPrefix(msg, "[") {
			c.handleEvent(msg)
		}
	}
}

func (c *Client) handleEvent(msg string) {
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(msg), &arr); err != nil || len(arr) < 2 {
		return
	}
	var channel string
	if err := json.Unmarshal(arr[0], &channel); err != nil {
		return
	}
	if !strings.HasPrefix(channel, "room:") {
		return
	}
	roomName := strings.TrimPrefix(channel, "room:")

	var payload struct {
		GameTime int64                     `json:"gameTime"`
		Objects  map[string]map[string]any `json:"objects"`
		Visual   string                    `json:"visual"`
		Users    map[string]struct {
			Username string `json:"username"`
		} `json:"users"`
	}
	if err := json.Unmarshal(arr[1], &payload); err != nil {
		return
	}

	parsedVisuals := parseVisuals(payload.Visual)

	c.mu.Lock()
	if c.room != roomName {
		c.mu.Unlock()
		return
	}
	if payload.GameTime > 0 {
		c.gameTime = payload.GameTime
	}
	c.visuals = parsedVisuals
	for uid, u := range payload.Users {
		if u.Username != "" {
			c.users[uid] = u.Username
		}
	}
	for id, diff := range payload.Objects {
		if diff == nil {
			delete(c.objects, id)
			continue
		}
		existing, ok := c.objects[id]
		if !ok {
			existing = make(map[string]any, len(diff)+1)
			existing["_id"] = id
			c.objects[id] = existing
		}
		for k, v := range diff {
			if v == nil {
				delete(existing, k)
			} else {
				existing[k] = v
			}
		}
	}
	c.mu.Unlock()
	c.notify()
}

func (c *Client) signIn(ctx context.Context) (string, error) {
	body, _ := json.Marshal(map[string]string{
		"email":    c.email,
		"password": c.password,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/auth/signin", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	var res struct {
		OK    int    `json:"ok"`
		Token string `json:"token"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", err
	}
	if res.Token == "" {
		return "", fmt.Errorf("signin failed: %s", res.Error)
	}
	return res.Token, nil
}

// measure times a /api/version request, and keeps the protocol it reports.
func (c *Client) measure(ctx context.Context) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/version", nil)
	if err != nil {
		return
	}
	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		return
	}
	defer func() { _ = resp.Body.Close() }()
	var res struct {
		Protocol int `json:"protocol"`
	}
	if json.NewDecoder(resp.Body).Decode(&res) != nil {
		return
	}
	c.mu.Lock()
	c.health.Latency, c.health.Protocol = time.Since(start), res.Protocol
	c.mu.Unlock()
}

// ping measures the latency every pingEvery while conn is the client's socket.
func (c *Client) ping(ctx context.Context, conn *websocket.Conn) {
	t := time.NewTicker(pingEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		c.wsMu.Lock()
		current := c.conn == conn
		c.wsMu.Unlock()
		if !current {
			return
		}
		c.measure(ctx)
		c.notify()
	}
}

// player is the name of the user token signs in as.
func (c *Client) player(ctx context.Context, token string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/auth/me", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Token", token)
	req.Header.Set("X-Username", token)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	var res struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", err
	}
	return res.Username, nil
}

func (c *Client) fetchTerrain(ctx context.Context, room string) (string, error) {
	u := fmt.Sprintf("%s/api/game/room-terrain?room=%s&encoded=1", c.baseURL, url.QueryEscape(room))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	var res struct {
		OK      int `json:"ok"`
		Terrain []struct {
			Room    string `json:"room"`
			Terrain string `json:"terrain"`
		} `json:"terrain"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", err
	}
	if len(res.Terrain) == 0 || len(res.Terrain[0].Terrain) < 2500 {
		return "", fmt.Errorf("no terrain data for %s", room)
	}
	return res.Terrain[0].Terrain, nil
}

func (c *Client) setStatus(s string) {
	c.mu.Lock()
	c.status = s
	c.mu.Unlock()
	c.notify()
}

func (c *Client) notify() {
	if c.onUpdate != nil {
		c.onUpdate()
	}
}

func decodeGzip(b64 string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", err
	}
	r, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	defer func() { _ = r.Close() }()
	out, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func parseVisuals(raw string) []VisualOp {
	if raw == "" {
		return nil
	}
	lines := strings.Split(raw, "\n")
	out := make([]VisualOp, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			continue
		}
		op := VisualOp{Opac: 0.5, SW: 0.1}
		if t, ok := m["t"].(string); ok {
			op.Type = t
		}
		if x, ok := m["x"].(float64); ok {
			op.X = float32(x)
		}
		if y, ok := m["y"].(float64); ok {
			op.Y = float32(y)
		}
		if x2, ok := m["x2"].(float64); ok {
			op.X2 = float32(x2)
		}
		if y2, ok := m["y2"].(float64); ok {
			op.Y2 = float32(y2)
		}
		if w, ok := m["w"].(float64); ok {
			op.W = float32(w)
		}
		if h, ok := m["h"].(float64); ok {
			op.H = float32(h)
		}
		if txt, ok := m["text"].(string); ok {
			op.Text = txt
		}
		readVisualPoints(m, &op)
		readVisualStyle(m, &op)

		out = append(out, op)
	}
	return out
}

func readVisualPoints(m map[string]any, op *VisualOp) {
	if pts, ok := m["points"].([]any); ok {
		for _, pt := range pts {
			if pair, ok := pt.([]any); ok && len(pair) >= 2 {
				px, _ := pair[0].(float64)
				py, _ := pair[1].(float64)
				op.Pts = append(op.Pts, [2]float32{float32(px), float32(py)})
			}
		}
	}
}

func deepCopyMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	cp := make(map[string]any, len(m))
	for k, v := range m {
		cp[k] = deepCopyValue(v)
	}
	return cp
}

func deepCopyValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		return deepCopyMap(val)
	case []any:
		if val == nil {
			return nil
		}
		cp := make([]any, len(val))
		for i, elem := range val {
			cp[i] = deepCopyValue(elem)
		}
		return cp
	default:
		return v
	}
}

func parseRoomObject(id string, raw map[string]any) RoomObject {
	rawCopy := deepCopyMap(raw)
	obj := RoomObject{
		ID:  id,
		Raw: rawCopy,
	}
	if v, ok := rawCopy["type"].(string); ok {
		obj.Type = v
	}
	if v, ok := rawCopy["room"].(string); ok {
		obj.Room = v
	}
	if v, ok := rawCopy["x"].(float64); ok {
		obj.X = int(v)
	}
	if v, ok := rawCopy["y"].(float64); ok {
		obj.Y = int(v)
	}
	if v, ok := rawCopy["user"].(string); ok {
		obj.User = v
	}
	if v, ok := rawCopy["name"].(string); ok {
		obj.Name = v
	}
	if v, ok := rawCopy["hits"].(float64); ok {
		obj.Hits = int(v)
	}
	if v, ok := rawCopy["hitsMax"].(float64); ok {
		obj.HitsMax = int(v)
	}
	if v, ok := rawCopy["level"].(float64); ok {
		obj.Level = int(v)
	}
	if v, ok := rawCopy["energy"].(float64); ok {
		obj.Energy = int(v)
	}
	if v, ok := rawCopy["store"].(map[string]any); ok {
		obj.Store = v
	}
	if v, ok := rawCopy["spawning"].(map[string]any); ok {
		obj.Spawning = v
	}
	return obj
}

func readVisualStyle(m map[string]any, op *VisualOp) {
	if s, ok := m["s"].(map[string]any); ok {
		if r, ok := s["radius"].(float64); ok {
			op.R = float32(r)
		}
		if f, ok := s["fill"].(string); ok {
			op.Fill = f
		}
		if c, ok := s["stroke"].(string); ok {
			op.Col = c
		}
		if c, ok := s["color"].(string); ok && op.Col == "" {
			op.Col = c
		}
		if o, ok := s["opacity"].(float64); ok {
			op.Opac = float32(o)
		}
		if sw, ok := s["strokeWidth"].(float64); ok {
			op.SW = float32(sw)
		}
	}
}

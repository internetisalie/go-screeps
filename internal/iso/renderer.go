package iso

import (
	"image"
	"image/color"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"go-screeps/internal/iso/shaders"
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/text"
)

const (
	GridSize = 50
	BaseW    = float32(18.5)
	BaseH    = float32(9.25)
)

// Camera holds 2.5D isometric pan, zoom, continuous yaw rotation, and selection state.
type Camera struct {
	PanX      float32
	PanY      float32
	Zoom      float32
	Rot       int     // legacy 0..3 quarter-turn index (kept in sync with Yaw)
	Yaw       float32 // continuous rotation in radians [0, 2*pi); 0=0°, pi/2=90°, etc.
	SelectedX int
	SelectedY int
	HoverX    int
	HoverY    int
	FollowID  string
	Fitted    bool
}

// YawRadians returns the active continuous yaw angle in radians.
// If Yaw is 0 and Rot is non-zero (e.g. set by legacy callers/tests), falls back to Rot*pi/2.
func (cam Camera) YawRadians() float32 {
	if cam.Yaw == 0 && cam.Rot != 0 {
		return float32(((cam.Rot%4)+4)%4) * (math.Pi / 2)
	}
	return cam.Yaw
}

// YawCosSin returns cos(yaw) and sin(yaw) as float32.
func (cam Camera) YawCosSin() (float32, float32) {
	y := float64(cam.YawRadians())
	return float32(math.Cos(y)), float32(math.Sin(y))
}

// SetYaw sets the continuous yaw angle (normalized to [0, 2*pi)) and syncs Rot.
func (cam *Camera) SetYaw(rad float32) {
	const twoPi = 2 * math.Pi
	y := math.Mod(float64(rad), twoPi)
	if y < 0 {
		y += twoPi
	}
	cam.Yaw = float32(y)
	cam.Rot = int(math.Round(y/(math.Pi/2))) % 4
}

// OrbitYaw rotates the camera by deltaRad while keeping the world point at the viewport center fixed.
func (cam *Camera) OrbitYaw(deltaRad float32) {
	halfW := (BaseW / 2) * cam.Zoom
	halfH := (BaseH / 2) * cam.Zoom
	if halfW <= 0 || halfH <= 0 {
		cam.SetYaw(cam.YawRadians() + deltaRad)
		return
	}
	oldCos, oldSin := cam.YawCosSin()
	ddx := -cam.PanX / halfW
	ddy := -cam.PanY / halfH
	frx0 := 0.5 * (ddx + ddy)
	fry0 := 0.5 * (ddy - ddx)
	wx, wy := unrotateYawF(frx0, fry0, oldCos, oldSin)

	cam.SetYaw(cam.YawRadians() + deltaRad)
	newCos, newSin := cam.YawCosSin()
	frx1, fry1 := rotateYawF(wx, wy, newCos, newSin)
	cam.PanX = -(frx1 - fry1) * halfW
	cam.PanY = -(frx1 + fry1) * halfH
}

func rotateYawF(gx, gy, cosY, sinY float32) (float32, float32) {
	ux := gx - 24.5
	uy := gy - 24.5
	return ux*cosY - uy*sinY + 24.5, ux*sinY + uy*cosY + 24.5
}

func unrotateYawF(rx, ry, cosY, sinY float32) (float32, float32) {
	ux := rx - 24.5
	uy := ry - 24.5
	return ux*cosY + uy*sinY + 24.5, -ux*sinY + uy*cosY + 24.5
}

// NewCamera returns an isometric camera; FitToSize centers and scales it to the viewport.
func NewCamera() Camera {
	return Camera{
		PanX:      0,
		PanY:      -24.5 * (BaseH / 2),
		Zoom:      1.0,
		SelectedX: -1,
		SelectedY: -1,
		HoverX:    -1,
		HoverY:    -1,
	}
}

// fitZoomFor returns the zoom factor that fits the 50x50 diamond inside sz.
// MinZoom and MaxZoom bound the camera's zoom: at the most a tile is about 150 px wide.
const (
	MinZoom = 0.4
	MaxZoom = 8.0
)

func fitZoomFor(sz geom.Size) float32 {
	if sz.W <= 0 || sz.H <= 0 {
		return 1.0
	}
	zx := (sz.W * 0.90) / (float32(GridSize) * BaseW)
	zy := (sz.H * 0.90) / (float32(GridSize) * BaseH)
	return geom.Clamp32(min(zx, zy), MinZoom, MaxZoom)
}

// FitToSize scales and centers the 50x50 diamond inside sz with a comfortable margin.
func (cam *Camera) FitToSize(sz geom.Size) {
	if sz.W <= 0 || sz.H <= 0 {
		return
	}
	cam.Zoom = fitZoomFor(sz)
	cam.PanX = 0
	cam.PanY = -float32(GridSize-1) * (BaseH / 2) * cam.Zoom
	cam.Fitted = true
}

// rotateCoord maps room tile (x, y) into rotated grid coordinates (rx, ry).
func rotateCoord(x, y, rot int) (int, int) {
	switch ((rot % 4) + 4) % 4 {
	case 1:
		return (GridSize - 1) - y, x
	case 2:
		return (GridSize - 1) - x, (GridSize - 1) - y
	case 3:
		return y, (GridSize - 1) - x
	default:
		return x, y
	}
}

// CenterOnTile pans the camera so room tile (x, y) sits at the center of the viewport.
func (cam *Camera) CenterOnTile(x, y int) {
	cam.CenterOnPosition(float32(x), float32(y))
}

// CenterOnPosition anchors a fractional room position at the viewport center.
func (cam *Camera) CenterOnPosition(x, y float32) {
	cosY, sinY := cam.YawCosSin()
	rx, ry := rotateYawF(x, y, cosY, sinY)
	halfW := (BaseW / 2) * cam.Zoom
	halfH := (BaseH / 2) * cam.Zoom
	cam.PanX = -(rx - ry) * halfW
	cam.PanY = -(rx + ry) * halfH
}

// TileToScreen projects fractional room tile coordinates (gx, gy) into viewport pixel coordinates.
func (cam Camera) TileToScreen(gx, gy float32, sz geom.Size) geom.Offset {
	cosY, sinY := cam.YawCosSin()
	rx, ry := rotateYawF(gx, gy, cosY, sinY)
	halfW := (BaseW / 2) * cam.Zoom
	halfH := (BaseH / 2) * cam.Zoom
	return geom.Offset{
		X: sz.W/2 + cam.PanX + (rx-ry)*halfW,
		Y: sz.H/2 + cam.PanY + (rx+ry)*halfH,
	}
}

// unrotateCoord maps rotated grid coordinates (rx, ry) back to room tile (x, y).
func unrotateCoord(rx, ry, rot int) (int, int) {
	switch ((rot % 4) + 4) % 4 {
	case 1:
		return ry, (GridSize - 1) - rx
	case 2:
		return (GridSize - 1) - rx, (GridSize - 1) - ry
	case 3:
		return (GridSize - 1) - ry, rx
	default:
		return rx, ry
	}
}

// wallDepth returns 1 for edge walls, 2 for 1-tile-deep walls, and 3 for deeper mountain cores.
func wallDepth(terrain string, x, y int) int {
	if len(terrain) < GridSize*GridSize {
		return 1
	}
	isWall := func(nx, ny int) bool {
		if nx < 0 || nx >= GridSize || ny < 0 || ny >= GridSize {
			return true
		}
		c := terrain[ny*GridSize+nx]
		return c == '1' || c == '3'
	}
	for r := 1; r <= 2; r++ {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if !isWall(x+dx, y+dy) {
					return r
				}
			}
		}
	}
	return 3
}

func wallHeightFromDepth(d int, z float32) float32 {
	return float32(4+d*4) * z
}

// ViewportRoomShift returns how many rooms (dx, dy) the viewport center has panned
// away from the current active room [0..49]x[0..49]. Returns (0, 0) while inside.
func (cam Camera) ViewportRoomShift() (dx, dy int) {
	halfW := (BaseW / 2) * cam.Zoom
	halfH := (BaseH / 2) * cam.Zoom
	if halfW <= 0 || halfH <= 0 {
		return 0, 0
	}
	cosY, sinY := cam.YawCosSin()
	ddx := -cam.PanX / halfW
	ddy := -cam.PanY / halfH
	frx := 0.5 * (ddx + ddy)
	fry := 0.5 * (ddy - ddx)
	wgx, wgy := unrotateYawF(frx, fry, cosY, sinY)
	gx := int(math.Floor(float64(wgx) + 0.5))
	gy := int(math.Floor(float64(wgy) + 0.5))
	if gx < 0 {
		dx = (gx+1)/GridSize - 1
	} else if gx >= GridSize {
		dx = gx / GridSize
	}
	if gy < 0 {
		dy = (gy+1)/GridSize - 1
	} else if gy >= GridSize {
		dy = gy / GridSize
	}
	return dx, dy
}

// ShiftByRooms adjusts PanX and PanY so that changing the active room by (dx, dy)
// keeps every world tile at the exact same screen pixel (zero-pixel jump at any yaw).
func (cam *Camera) ShiftByRooms(dx, dy int) {
	if dx == 0 && dy == 0 {
		return
	}
	halfW := (BaseW / 2) * cam.Zoom
	halfH := (BaseH / 2) * cam.Zoom
	cosY, sinY := cam.YawCosSin()
	rx0, ry0 := rotateYawF(0, 0, cosY, sinY)
	rx1, ry1 := rotateYawF(float32(dx*GridSize), float32(dy*GridSize), cosY, sinY)
	drx := rx1 - rx0
	dry := ry1 - ry0
	cam.PanX += (drx - dry) * halfW
	cam.PanY += (drx + dry) * halfH
}

// ScreenToWorldTile maps a logical pixel position inside the canvas to a room tile (roomName, 0..49, 0..49)
// across the center room and any loaded neighbor rooms at any continuous yaw angle.
func (cam Camera) ScreenToWorldTile(pos geom.Offset, sz geom.Size, center *screeps.RoomSnapshot, neighbors []*screeps.RoomSnapshot) (roomName string, gx, gy int, ok bool) {
	halfW := (BaseW / 2) * cam.Zoom
	halfH := (BaseH / 2) * cam.Zoom
	if halfW <= 0 || halfH <= 0 || center == nil {
		return "", 0, 0, false
	}
	originX := sz.W/2 + cam.PanX
	originY := sz.H/2 + cam.PanY
	cosY, sinY := cam.YawCosSin()

	rooms := buildWorldRooms(center, neighbors, cam.Rot)
	if len(rooms) == 0 {
		return "", 0, 0, false
	}

	// Project screen point to ground-plane world coordinates.
	ddx := (pos.X - originX) / halfW
	ddy := (pos.Y - originY) / halfH
	frx0 := 0.5 * (ddx + ddy)
	fry0 := 0.5 * (ddy - ddx)
	wgx0, wgy0 := unrotateYawF(frx0, fry0, cosY, sinY)

	// Index loaded rooms by (offX/50, offY/50) for O(1) lookup.
	byGrid := make(roomGridIndex, len(rooms))
	for _, r := range rooms {
		byGrid[[2]int{r.offX / GridSize, r.offY / GridSize}] = r
	}

	// Test extruded objects & walls near the click ray front-to-back (highest rotated rx+ry first).
	// Ray direction as height increases: D = (0.5*(cosY+sinY), 0.5*(cosY-sinY)).
	type cand struct {
		r      *worldRoom
		lx, ly int
		cx, cy float32
		depth  float32
		h, sc  float32
	}
	var cands []cand
	seen := make(map[[2]int]bool, 32)
	dxRay := 0.5 * (cosY + sinY)
	dyRay := 0.5 * (cosY - sinY)
	for step := 0; step <= 4; step++ {
		fx := wgx0 + dxRay*float32(step)
		fy := wgy0 + dyRay*float32(step)
		bx := int(math.Floor(float64(fx) + 0.5))
		by := int(math.Floor(float64(fy) + 0.5))
		for oy := -1; oy <= 1; oy++ {
			for ox := -1; ox <= 1; ox++ {
				wx, wy := bx+ox, by+oy
				if seen[[2]int{wx, wy}] {
					continue
				}
				seen[[2]int{wx, wy}] = true
				r, lx, ly, found := byGrid.lookupTile(wx, wy)
				if !found {
					continue
				}
				maxH, sc := pickExtrusionBounds(r, ly, lx, cam)
				if maxH > 0 {
					rx, ry := rotateYawF(float32(wx), float32(wy), cosY, sinY)
					cands = append(cands, cand{
						r:     r,
						lx:    lx,
						ly:    ly,
						cx:    originX + (rx-ry)*halfW,
						cy:    originY + (rx+ry)*halfH,
						depth: rx + ry,
						h:     maxH,
						sc:    sc,
					})
				}
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].depth > cands[j].depth })
	for _, c := range cands {
		if hitIsoBox(pos.X, pos.Y, c.cx, c.cy, halfW*c.sc, halfH*c.sc, c.h) {
			return c.r.snap.Room, c.lx, c.ly, true
		}
	}

	// Fall back to the ground tile directly under the click.
	wx := int(math.Floor(float64(wgx0) + 0.5))
	wy := int(math.Floor(float64(wgy0) + 0.5))
	if r, lx, ly, found := byGrid.lookupTile(wx, wy); found {
		return r.snap.Room, lx, ly, true
	}
	return "", 0, 0, false
}

func pickExtrusionBounds(r *worldRoom, ly int, lx int, cam Camera) (float32, float32) {
	var maxH, sc float32
	if r.hasTerr {
		t := r.snap.Terrain[ly*GridSize+lx]
		if t == '1' || t == '3' {
			maxH = wallHeightFromDepth(wallDepth(r.snap.Terrain, lx, ly), cam.Zoom)
			sc = 1.0
		}
	}
	for _, obj := range r.snap.Objects {
		if obj.X == lx && obj.Y == ly && !isSpawningCreep(obj) {
			if oh, osc := objectBoxMetrics(obj.Type, cam.Zoom); oh > 0 {
				maxH += oh
				if osc > sc {
					sc = osc
				}
			}
		}
	}
	return maxH, sc
}

// ScreenToTile maps a logical pixel position inside the canvas to a room tile (0..49),
// testing extruded 2.5D boxes front-to-back so foreground objects/walls win over height=0 tiles behind them.
func (cam Camera) ScreenToTile(pos geom.Offset, sz geom.Size, snap *screeps.RoomSnapshot) (int, int, bool) {
	if snap != nil {
		_, x, y, ok := cam.ScreenToWorldTile(pos, sz, snap, nil)
		return x, y, ok
	}
	empty := &screeps.RoomSnapshot{}
	_, x, y, ok := cam.ScreenToWorldTile(pos, sz, empty, nil)
	return x, y, ok
}

func hitDiamond(px, py, cx, cy, hw, hh float32) bool {
	return float32(math.Abs(float64(px-cx)))/hw+float32(math.Abs(float64(py-cy)))/hh <= 1.0
}

func hitIsoBox(px, py, cx, cy, hw, hh, h float32) bool {
	if hitDiamond(px, py, cx, cy-h, hw, hh) {
		return true
	}
	if px >= cx-hw && px <= cx {
		yTop := (cy - h) + hh*(px-(cx-hw))/hw
		if py >= yTop && py <= yTop+h {
			return true
		}
	}
	if px >= cx && px <= cx+hw {
		yTop := (cy + hh - h) - hh*(px-cx)/hw
		if py >= yTop && py <= yTop+h {
			return true
		}
	}
	return false
}

func objectBoxMetrics(typ string, z float32) (height, scale float32) {
	switch typ {
	case "constructedWall":
		return 9.5 * z, 0.9
	case "source":
		return 9.5 * z, 0.6
	case "mineral":
		return 8.5 * z, 0.55
	case "controller":
		return 17 * z, 0.65
	case "spawn":
		return 10.5 * z, 0.8
	case "invaderCore":
		return 12.5 * z, 0.85
	case "extension":
		return 5.5 * z, 0.5
	case "tower":
		return 14.5 * z, 0.62
	case "storage", "terminal", "factory", "lab":
		return 11 * z, 0.8
	case "container":
		return 4 * z, 0.48
	case "resource":
		return 3 * z, 0.35
	case "tombstone", "ruin":
		return 3.5 * z, 0.4
	case "creep", "powerCreep":
		return 6 * z, 0.46
	case "road", "rampart", "constructionSite":
		return 0, 1.0
	default:
		return 5.5 * z, 0.45
	}
}

type worldRoom struct {
	snap     *screeps.RoomSnapshot
	offX     int
	offY     int
	isCenter bool
	rMinX    int
	rMaxX    int
	rMinY    int
	rMaxY    int
	minSum   int
	maxSum   int
	hasTerr  bool
	hasRoad  [GridSize * GridSize]bool
	byTile   map[int][]screeps.RoomObject
}

func makeWorldRoom(snap *screeps.RoomSnapshot, offX, offY int, isCenter bool, rot int) *worldRoom {
	rx0, ry0 := rotateCoord(offX, offY, rot)
	rx1, ry1 := rotateCoord(offX+GridSize-1, offY+GridSize-1, rot)
	rMinX, rMaxX := min(rx0, rx1), max(rx0, rx1)
	rMinY, rMaxY := min(ry0, ry1), max(ry0, ry1)
	return &worldRoom{
		snap:     snap,
		offX:     offX,
		offY:     offY,
		isCenter: isCenter,
		rMinX:    rMinX,
		rMaxX:    rMaxX,
		rMinY:    rMinY,
		rMaxY:    rMaxY,
		minSum:   rMinX + rMinY,
		maxSum:   rMaxX + rMaxY,
		hasTerr:  len(snap.Terrain) >= GridSize*GridSize,
	}
}

func buildWorldRooms(center *screeps.RoomSnapshot, neighbors []*screeps.RoomSnapshot, rot int) []*worldRoom {
	if center == nil {
		return nil
	}
	rooms := make([]*worldRoom, 0, 1+len(neighbors))
	rooms = append(rooms, makeWorldRoom(center, 0, 0, true, rot))

	if len(neighbors) == 0 {
		return rooms
	}
	cwx, cwy, ok := ParseRoomCoords(center.Room)
	if !ok {
		return rooms
	}

	seen := make(map[string]struct{}, 1+len(neighbors))
	seen[strings.ToUpper(strings.TrimSpace(center.Room))] = struct{}{}

	for _, n := range neighbors {
		if n == nil || n.Room == "" {
			continue
		}
		norm := strings.ToUpper(strings.TrimSpace(n.Room))
		if _, dup := seen[norm]; dup {
			continue
		}
		rwx, rwy, rok := ParseRoomCoords(norm)
		if !rok {
			continue
		}
		seen[norm] = struct{}{}
		offX := (rwx - cwx) * GridSize
		offY := (rwy - cwy) * GridSize
		rooms = append(rooms, makeWorldRoom(n, offX, offY, false, rot))
	}

	// Deterministic ordering for neighbors so ground cache key is invariant to slice order.
	if len(rooms) > 2 {
		sort.Slice(rooms[1:], func(i, j int) bool {
			a, b := rooms[1+i], rooms[1+j]
			if a.offY != b.offY {
				return a.offY < b.offY
			}
			return a.offX < b.offX
		})
	}
	return rooms
}

func hashWorldRooms(rooms []*worldRoom) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	mix := func(v uint64) {
		h ^= v
		h *= prime64
	}
	for _, r := range rooms {
		for i := 0; i < len(r.snap.Room); i++ {
			mix(uint64(r.snap.Room[i]))
		}
		mix(uint64(r.offX))
		mix(uint64(r.offY))
		if r.isCenter {
			mix(1)
		} else {
			mix(0)
		}
		mix(uint64(len(r.snap.Terrain)))
		terr := r.snap.Terrain
		i := 0
		for ; i+8 <= len(terr); i += 8 {
			v := uint64(terr[i]) |
				uint64(terr[i+1])<<8 |
				uint64(terr[i+2])<<16 |
				uint64(terr[i+3])<<24 |
				uint64(terr[i+4])<<32 |
				uint64(terr[i+5])<<40 |
				uint64(terr[i+6])<<48 |
				uint64(terr[i+7])<<56
			mix(v)
		}
		for ; i < len(terr); i++ {
			mix(uint64(terr[i]))
		}
	}
	return h
}

type groundCacheKey struct {
	roomHash  uint64
	roomCount int
	rot       int
	zoom      float32
	panX      float32
	panY      float32
	w         float32
	h         float32
}

// Painter implements layout.Painter for the isometric Screeps room (and optional neighbor rooms).
type Painter struct {
	Snap           *screeps.RoomSnapshot
	Neighbors      []*screeps.RoomSnapshot // optional; when populated, renders multi-room neighborhood
	Cam            *Camera
	CreepPos       map[string][2]float32 // interpolated (x, y) per creep ID
	ShowVisuals    bool
	Blueprints     map[string][]screeps.VisualOp
	HideBlueprints bool
	HideSpeech     bool
	HideBorders    bool
	// InWorld reports whether a room is inside the world; each side of a room in view that faces
	// one outside is drawn as the world's edge. Nil: the world has no edge.
	InWorld func(room string) bool
	// Speech lays out what creeps say this tick; the page that owns the painter sets its
	// Shaper and Style in Build. Without a Shaper no speech is drawn.
	Speech    *text.Labels
	HideBeams bool
	// FlowRate is how many times a second pulses run the length of a beam: the page sets it from
	// the tick rate, and zero, as while paused, holds them still.
	FlowRate   float32
	HideHPBars bool
	// HPLabels lays out the hits figures and damage numbers of structures
	// repaired or hit; without a Shaper, walls and ramparts show bars and no
	// numbers are drawn.
	HPLabels *text.Labels
	// ResourceColor is a resource's colour as the page's cards show it, for the factory's
	// press head, deposits and their beams; without it they take MineralColor's.
	ResourceColor func(res string) geom.Color
	ShowGrid      bool
	ShowTowerDPS  bool
	// Marks are the selection's path, range outlines and ruler.
	Marks Marks
	// Traffic tints the room in view by where creeps stood; Pings flash fresh events' tiles.
	Traffic Traffic
	Pings   []Ping
	// Reach tints the room's walkable basins and exits, and PathCosts the
	// selected creep's last path search; either may be nil.
	Reach, PathCosts *TileTints
	// Energy is the Energy layer, or nil.
	Energy         *Energy
	LastSize       geom.Size
	groundLayer    paint.Layer
	groundKey      groundCacheKey
	groundValid    bool
	terrainImg     *paint.Image
	terrainImgHash uint64
	startTime      time.Time
	creepFacing    map[string]float64     // remembered world-space facing angle (radians) per creep/tower ID
	creepLastPos   map[string][2]float32  // last world-space (gfx, gfy) per creep ID for movement heading
	labReactions   map[string]labReaction // each lab's last reaction, drawn until its cooldown ends
	factoryRuns    map[string]factoryRun  // each factory's last run, drawn until its cooldown ends
	flowPhase      float64                // how far beam pulses have run, in beam lengths
	heldBeams      map[string]heldBeam    // each actor's last actions, drawn for at least beamHold
	beamTicks      map[string]int64       // each room's tick when its beams were last drawn
	flowAt         time.Time              // when flowPhase was last moved on
	hp             hpWatch
}

// ClearUnitTracking resets cached creep/tower facing and movement history (e.g. on room switch or sim reset).
func (p *Painter) ClearUnitTracking() {
	clear(p.creepFacing)
	clear(p.creepLastPos)
	clear(p.labReactions)
	clear(p.factoryRuns)
	clear(p.heldBeams)
	clear(p.beamTicks)
}

func roomVisibleYaw(r *worldRoom, originX, originY, halfW, halfH, extMargin, cosY, sinY float32, sz geom.Size) bool {
	corners := [4][2]float32{
		{float32(r.offX) - 0.5, float32(r.offY) - 0.5},
		{float32(r.offX+GridSize) - 0.5, float32(r.offY) - 0.5},
		{float32(r.offX+GridSize) - 0.5, float32(r.offY+GridSize) - 0.5},
		{float32(r.offX) - 0.5, float32(r.offY+GridSize) - 0.5},
	}
	xMin, xMax := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	yMin, yMax := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	for _, c := range corners {
		rx, ry := rotateYawF(c[0], c[1], cosY, sinY)
		sx := originX + (rx-ry)*halfW
		sy := originY + (rx+ry)*halfH
		if sx < xMin {
			xMin = sx
		}
		if sx > xMax {
			xMax = sx
		}
		if sy < yMin {
			yMin = sy
		}
		if sy > yMax {
			yMax = sy
		}
	}
	return !(xMax < -20 || xMin > sz.W+20 || yMax < -40 || yMin-extMargin > sz.H+40)
}

// RoomInView uses the same projected bounds as the painter, before the
// viewer allocates full object snapshots for surrounding rooms.
func (cam Camera) RoomInView(center, neighbor string, sz geom.Size) bool {
	if !cam.Fitted || sz.W <= 0 || sz.H <= 0 {
		return true
	}
	cx, cy, ok := ParseRoomCoords(center)
	nx, ny, valid := ParseRoomCoords(neighbor)
	if !ok || !valid {
		return true
	}
	cosY, sinY := cam.YawCosSin()
	halfH := BaseH / 2 * cam.Zoom
	return roomVisibleYaw(&worldRoom{offX: (nx - cx) * GridSize, offY: (ny - cy) * GridSize}, sz.W/2+cam.PanX, sz.H/2+cam.PanY, BaseW/2*cam.Zoom, halfH, 40*cam.Zoom+4*halfH, cosY, sinY, sz)
}

func (p *Painter) ensureTerrainImage(rooms []*worldRoom) *paint.Image {
	h := hashWorldRooms(rooms)
	if p.terrainImg != nil && p.terrainImgHash == h {
		return p.terrainImg
	}
	const texSize = GridSize * 5 // 250x250 covers 5x5 unrotated world coords [-100..149]
	img := image.NewRGBA(image.Rect(0, 0, texSize, texSize))
	for _, r := range rooms {
		bVal := uint8(128)
		if r.isCenter {
			bVal = 255
		}
		for y := range GridSize {
			rowOff := y * GridSize
			for x := range GridSize {
				ix, iy := r.offX+x+GridSize*2, r.offY+y+GridSize*2
				if ix < 0 || ix >= texSize || iy < 0 || iy >= texSize {
					continue
				}
				var rVal, gVal uint8 = 64, 0
				if r.hasTerr {
					switch r.snap.Terrain[rowOff+x] {
					case '2':
						rVal = 128
					case '1':
						rVal = 192
						gVal = uint8(wallDepth(r.snap.Terrain, x, y) * 85)
					case '3':
						rVal = 255
						gVal = uint8(wallDepth(r.snap.Terrain, x, y) * 85)
					}
				}
				img.SetRGBA(ix, iy, color.RGBA{R: rVal, G: gVal, B: bVal, A: 255})
			}
		}
	}
	p.terrainImg = paint.NewImage(img)
	p.terrainImgHash = h
	return p.terrainImg
}

func drawRoomBorderYaw(cv *paint.Canvas, p *paint.Path, r *worldRoom, originX, originY, halfW, halfH, cosY, sinY float32, col geom.Color, width float32) {
	isoCorner := func(gx, gy float32) (float32, float32) {
		frx, fry := rotateYawF(gx, gy, cosY, sinY)
		return originX + (frx-fry)*halfW, originY + (frx+fry)*halfH
	}
	minX := float32(r.offX) - 0.5
	maxX := float32(r.offX+GridSize) - 0.5
	minY := float32(r.offY) - 0.5
	maxY := float32(r.offY+GridSize) - 0.5

	x0, y0 := isoCorner(minX, minY)
	x1, y1 := isoCorner(maxX, minY)
	x2, y2 := isoCorner(maxX, maxY)
	x3, y3 := isoCorner(minX, maxY)

	p.Reset()
	p.MoveTo(x0, y0)
	p.LineTo(x1, y1)
	p.LineTo(x2, y2)
	p.LineTo(x3, y3)
	p.Close()
	cv.DrawPath(p, paint.Paint{Stroke: &paint.Stroke{Width: width, Color: col}})
}

type creepDraw struct {
	obj   screeps.RoomObject
	room  *worldRoom
	fx    float32
	fy    float32
	gfx   float32
	gfy   float32
	depth float32
	lift  float32 // how high the wall it stands on, in a tunnel, is drawn (wallLiftAt)
}

type roadNode struct {
	cx, cy float32
	wx, wy float32
	deg    int
}

type roadSeg struct {
	x1, y1, x2, y2 float32
}

type drawItem struct {
	depth   float32
	tieKey  string
	isCreep bool
	r       *worldRoom
	x, y    int
	cx, cy  float32
	creep   creepDraw
}

type renderFrame struct {
	p                                                                              *Painter
	cv                                                                             *paint.Canvas
	sz                                                                             geom.Size
	cam                                                                            *Camera
	snap                                                                           *screeps.RoomSnapshot
	halfW, halfH, originX, originY, cosY, sinY, extMargin, objCos, objSin, animSec float32
	flowPhase                                                                      float64 // beam pulses' run, from Painter.advanceFlow
	now                                                                            time.Time
	objYaw, diffMin, diffMax                                                       float64
	animDur                                                                        time.Duration
	rooms, visRooms                                                                []*worldRoom
	roomByOffset                                                                   map[[2]int]*worldRoom
	multiRoom                                                                      bool
	globalMinSum, globalMaxSum, sumStart, sumEnd                                   int
	allCreeps                                                                      []creepDraw
	path                                                                           paint.Path
	roadNodes                                                                      []roadNode
	roadSegs                                                                       []roadSeg
	items                                                                          []drawItem
}

func (p *Painter) Paint(cv *paint.Canvas, sz geom.Size) {
	f := renderFrame{p: p, cv: cv, sz: sz}
	f.draw()
}

func (f *renderFrame) draw() {
	f.fitCamera()
	f.p.LastSize = f.sz
	f.cv.Save()
	f.cv.ClipRect(geom.Rect{W: f.sz.W, H: f.sz.H})

	// Background
	f.cv.DrawRect(geom.Rect{W: f.sz.W, H: f.sz.H}, paint.Paint{Color: geom.Hex(0x0f1216)})
	models.warm(f.cv, time.Now())

	f.snap = f.p.Snap
	f.cam = f.p.Cam
	if f.snap == nil || f.cam == nil {
		f.cv.Restore()
		return
	}

	f.halfW = (BaseW / 2) * f.cam.Zoom
	f.halfH = (BaseH / 2) * f.cam.Zoom
	f.originX = f.sz.W/2 + f.cam.PanX
	f.originY = f.sz.H/2 + f.cam.PanY

	f.rooms = buildWorldRooms(f.snap, f.p.Neighbors, f.cam.Rot)
	if len(f.rooms) == 0 {
		f.cv.Restore()
		return
	}
	f.multiRoom = len(f.rooms) > 1

	f.pruneFacing()
	f.prepareRooms()
	f.indexObjects()
	f.clipBounds()
	f.prepareAnimation()
	f.drawGround()
	f.drawTraffic()
	f.drawTileTints()
	f.drawGrid()
	f.drawTowerZones()
	f.drawHover()
	f.drawSelection()
	f.collectRoads()
	f.drawRoads()
	f.drawGroundMarks() // above roads, which would hide a path along them; below objects
	f.collectStructures()
	f.collectCreeps()
	f.drawItems()
	f.drawTileOutlines()
	f.drawEnergy()
	f.drawBorders()
	f.drawWorldEdge()
	f.drawBeams()
	f.drawVisuals()
	f.drawStructureHP()
	f.drawSpeech()
	f.drawLabBadges()
	f.drawMineralBadges()
	f.drawRuler()
	f.drawPings()
	f.cv.Restore()
}

// fitCamera fits a camera that has not been fitted yet. A fitted camera keeps
// its zoom and pan when the viewport resizes: the pan is measured from the
// viewport's centre, so the world point there stays put and a larger viewport
// shows more of the world at the same scale. Rescaling the zoom instead made
// a round trip through zen mode drift, since the zoom clamp breaks the
// symmetry, and shifted the view whenever the clamp held the zoom but not the
// pan.
func (f *renderFrame) fitCamera() {
	if f.p.Cam != nil && !f.p.Cam.Fitted && f.sz.W > 0 && f.sz.H > 0 {
		f.p.Cam.FitToSize(f.sz)
	}
}

func (f *renderFrame) pruneFacing() {
	// Prune dead creep/tower IDs from facing & movement history maps so they don't grow unbounded.
	if len(f.p.creepFacing) > 0 || len(f.p.creepLastPos) > 0 {
		liveUnits := make(map[string]struct{}, len(f.p.creepFacing))
		for _, r := range f.rooms {
			for _, obj := range r.snap.Objects {
				if obj.Type == "creep" || obj.Type == "powerCreep" || obj.Type == "tower" {
					liveUnits[obj.ID] = struct{}{}
				}
			}
		}
		for id := range f.p.creepFacing {
			if _, ok := liveUnits[id]; !ok {
				delete(f.p.creepFacing, id)
			}
		}
		for id := range f.p.creepLastPos {
			if _, ok := liveUnits[id]; !ok {
				delete(f.p.creepLastPos, id)
			}
		}
	}
}

func (f *renderFrame) prepareRooms() {
	f.cosY, f.sinY = f.cam.YawCosSin()

	// Filter to rooms overlapping the viewport (with generous margin for tall extrusions).
	f.extMargin = 40*f.cam.Zoom + f.halfH*4
	f.visRooms = make([]*worldRoom, 0, len(f.rooms))
	f.roomByOffset = make(map[[2]int]*worldRoom, len(f.rooms))
	f.globalMinSum = math.MaxInt
	f.globalMaxSum = math.MinInt
	for _, r := range f.rooms {
		f.roomByOffset[[2]int{r.offX, r.offY}] = r
		if roomVisibleYaw(r, f.originX, f.originY, f.halfW, f.halfH, f.extMargin, f.cosY, f.sinY, f.sz) {
			f.visRooms = append(f.visRooms, r)
			if r.minSum < f.globalMinSum {
				f.globalMinSum = r.minSum
			}
			if r.maxSum > f.globalMaxSum {
				f.globalMaxSum = r.maxSum
			}
		}
	}
}

func (f *renderFrame) indexObjects() {
	for _, r := range f.visRooms {
		r.byTile = make(map[int][]screeps.RoomObject, len(r.snap.Objects))
		for _, obj := range r.snap.Objects {
			if isSpawningCreep(obj) {
				continue
			}
			if obj.Type == "road" && obj.X >= 0 && obj.X < GridSize && obj.Y >= 0 && obj.Y < GridSize {
				r.hasRoad[obj.Y*GridSize+obj.X] = true
			}
			if obj.Type == "creep" || obj.Type == "powerCreep" {
				indexInterpolatedCreep(obj, f, r)
				continue
			}
			if obj.X >= 0 && obj.X < GridSize && obj.Y >= 0 && obj.Y < GridSize {
				key := obj.Y*GridSize + obj.X
				r.byTile[key] = append(r.byTile[key], obj)
			}
		}

		sortTileLayers(r)
	}
}

func indexInterpolatedCreep(obj screeps.RoomObject, f *renderFrame, r *worldRoom) {
	fx, fy := float32(obj.X), float32(obj.Y)
	if f.p.CreepPos != nil {
		if pos, ok := f.p.CreepPos[obj.ID]; ok {
			fx, fy = pos[0], pos[1]
		}
	}
	gfx := float32(r.offX) + fx
	gfy := float32(r.offY) + fy
	frx, fry := rotateYawF(gfx, gfy, f.cosY, f.sinY)
	f.allCreeps = append(f.allCreeps, creepDraw{
		obj:   obj,
		room:  r,
		fx:    fx,
		fy:    fy,
		gfx:   gfx,
		gfy:   gfy,
		depth: frx + fry,
		lift:  wallLiftAt(r.snap.Terrain, fx, fy, f.cam.Zoom),
	})
}

func sortTileLayers(r *worldRoom) {
	for k, list := range r.byTile {
		if len(list) > 1 {
			sort.Slice(list, func(i, j int) bool {
				return layerOrder(list[i].Type) < layerOrder(list[j].Type)
			})
			r.byTile[k] = list
		}
	}
}

func (f *renderFrame) clipBounds() {
	if len(f.visRooms) > 0 && f.halfH > 0 && f.halfW > 0 {
		visMinSum := int(math.Floor(float64((-40-f.halfH*4-f.originY)/f.halfH))) - 1
		visMaxSum := int(math.Ceil(float64((f.sz.H+40+f.extMargin-f.originY)/f.halfH))) + 1
		f.sumStart = max(f.globalMinSum, visMinSum)
		f.sumEnd = min(f.globalMaxSum, visMaxSum)
		f.diffMin = float64((-20 - f.halfW - f.originX) / f.halfW)
		f.diffMax = float64((f.sz.W + 20 + f.halfW - f.originX) / f.halfW)
	} else {
		f.sumStart = 1
		f.sumEnd = 0
	}
}

func (f *renderFrame) drawWallAt(dst *paint.Canvas, r *worldRoom, rx, ry, x, y int, cx, cy float32) {
	d := wallDepth(r.snap.Terrain, x, y)
	wh := wallHeightFromDepth(d, f.cam.Zoom)
	topCol := geom.Hex(0x3a404d)
	if d == 2 {
		topCol = geom.Hex(0x434a59)
	} else if d >= 3 {
		topCol = geom.Hex(0x4d5566)
	}
	leftCol := geom.Hex(0x2b303a)
	rightCol := geom.Hex(0x21252d)
	if !r.isCenter {
		topCol = darken(topCol, 0.80)
		leftCol = darken(leftCol, 0.80)
		rightCol = darken(rightCol, 0.80)
	}
	// Hidden-face culling: skip left/right faces when occluded by an adjacent foreground wall of >= height.
	drawLeft := true
	if lx, ly := unrotateCoord(rx, ry+1, f.cam.Rot); lx >= r.offX && lx < r.offX+GridSize && ly >= r.offY && ly < r.offY+GridSize {
		if wallDepth(r.snap.Terrain, lx-r.offX, ly-r.offY) >= d {
			drawLeft = false
		}
	}
	drawRight := true
	if rx2, ry2 := unrotateCoord(rx+1, ry, f.cam.Rot); rx2 >= r.offX && rx2 < r.offX+GridSize && ry2 >= r.offY && ry2 < r.offY+GridSize {
		if wallDepth(r.snap.Terrain, rx2-r.offX, ry2-r.offY) >= d {
			drawRight = false
		}
	}
	drawIsoBoxCulled(dst, &f.path, cx, cy, f.halfW, f.halfH, wh, topCol, leftCol, rightCol, drawLeft, drawRight)
}

func (f *renderFrame) renderStaticTerrainAndWalls(dst *paint.Canvas, cached bool) {
	for _, r := range f.visRooms {
		f.drawRoomBase(dst, r, cached)
		f.drawSwamps(dst, r)
		f.drawTerrainGrid(dst, r)
	}
	if f.halfW < 10 {
		f.drawBatchedWalls(dst)
	} else {
		f.drawVisibleWalls(dst)
	}
}

func (f *renderFrame) drawRoomBase(dst *paint.Canvas, r *worldRoom, cached bool) {
	// 1) Single filled quad for the entire 50x50 room floor (replaces 2,500 individual plain diamonds).
	minX := float32(r.rMinX) - 0.5
	maxX := float32(r.rMaxX) + 0.5
	minY := float32(r.rMinY) - 0.5
	maxY := float32(r.rMaxY) + 0.5
	x0, y0 := f.isoCorner(minX, minY)
	x1, y1 := f.isoCorner(maxX, minY)
	x2, y2 := f.isoCorner(maxX, maxY)
	x3, y3 := f.isoCorner(minX, maxY)
	baseFill := geom.Hex(0x1b1f26)
	if cached {
		baseFill = geom.Hex(0x1a1e25)
	}
	if !r.isCenter {
		baseFill = darken(baseFill, 0.78)
	}
	f.path.Reset()
	f.path.MoveTo(x0, y0)
	f.path.LineTo(x1, y1)
	f.path.LineTo(x2, y2)
	f.path.LineTo(x3, y3)
	f.path.Close()
	dst.DrawPath(&f.path, paint.Paint{Color: baseFill})
}

func (f *renderFrame) drawSwamps(dst *paint.Canvas, r *worldRoom) {
	var swampPath paint.Path
	// 2) Batched swamp tiles (1 DrawPath per room).
	if r.hasTerr {
		swampPath.Reset()
		hasSwamp := false
		for y := range GridSize {
			rowOff := y * GridSize
			for x := range GridSize {
				t := r.snap.Terrain[rowOff+x]
				if t != '2' && t != '3' {
					continue
				}
				rx, ry := rotateCoord(r.offX+x, r.offY+y, f.cam.Rot)
				cx := f.originX + float32(rx-ry)*f.halfW
				cy := f.originY + float32(rx+ry)*f.halfH
				if cx+f.halfW < -20 || cx-f.halfW > f.sz.W+20 || cy+f.halfH < -40 || cy-f.halfH > f.sz.H+40 {
					continue
				}
				swampPath.MoveTo(cx, cy-f.halfH)
				swampPath.LineTo(cx+f.halfW, cy)
				swampPath.LineTo(cx, cy+f.halfH)
				swampPath.LineTo(cx-f.halfW, cy)
				swampPath.Close()
				hasSwamp = true
			}
		}
		if hasSwamp {
			swampCol := geom.Hex(0x1c3125)
			if !r.isCenter {
				swampCol = darken(swampCol, 0.78)
			}
			dst.DrawPath(&swampPath, paint.Paint{Color: swampCol})
		}
	}
}

func (f *renderFrame) drawTerrainGrid(dst *paint.Canvas, r *worldRoom) {
	var gridPath paint.Path
	minX, minY := float32(r.rMinX)-0.5, float32(r.rMinY)-0.5
	maxX, maxY := float32(r.rMaxX)+0.5, float32(r.rMaxY)+0.5
	// 3) Batched subtle grid lines (1 DrawPath per room, only when zoomed in enough to see tiles).
	if f.halfW >= 5.0 {
		gridPath.Reset()
		for i := 1; i < GridSize; i++ {
			fi := float32(r.rMinX+i) - 0.5
			gx0, gy0 := f.isoCorner(fi, minY)
			gx1, gy1 := f.isoCorner(fi, maxY)
			gridPath.MoveTo(gx0, gy0)
			gridPath.LineTo(gx1, gy1)

			fj := float32(r.rMinY+i) - 0.5
			hx0, hy0 := f.isoCorner(minX, fj)
			hx1, hy1 := f.isoCorner(maxX, fj)
			gridPath.MoveTo(hx0, hy0)
			gridPath.LineTo(hx1, hy1)
		}
		gridCol := hexAlpha(0x0b0e13, 0.35)
		if !r.isCenter {
			gridCol = hexAlpha(0x0b0e13, 0.22)
		}
		dst.DrawPath(&gridPath, paint.Paint{Stroke: &paint.Stroke{Width: 0.75, Color: gridCol}})
	}
}

func (f *renderFrame) drawBatchedWalls(dst *paint.Canvas) {
	for _, r := range f.visRooms {
		if !r.hasTerr {
			continue
		}
		var faces [5]paint.Path
		var visible [5]bool

		for y := range GridSize {
			rowOff := y * GridSize
			for x := range GridSize {
				t := r.snap.Terrain[rowOff+x]
				if t != '1' && t != '3' {
					continue
				}
				rx, ry := rotateCoord(r.offX+x, r.offY+y, f.cam.Rot)
				cx := f.originX + float32(rx-ry)*f.halfW
				cy := f.originY + float32(rx+ry)*f.halfH
				if cx+f.halfW < -20 || cx-f.halfW > f.sz.W+20 || cy+f.halfH*4 < -40 || cy-f.extMargin > f.sz.H+40 {
					continue
				}
				d, h, drawLeft := leftWallVisibility(r, x, y, f, rx, ry)
				if drawLeft {
					faces[0].MoveTo(cx-f.halfW, cy-h)
					faces[0].LineTo(cx, cy+f.halfH-h)
					faces[0].LineTo(cx, cy+f.halfH)
					faces[0].LineTo(cx-f.halfW, cy)
					faces[0].Close()
					visible[0] = true
				}

				drawRight := rightWallVisibility(rx, ry, f, r, d)
				if drawRight {
					faces[1].MoveTo(cx, cy+f.halfH-h)
					faces[1].LineTo(cx+f.halfW, cy-h)
					faces[1].LineTo(cx+f.halfW, cy)
					faces[1].LineTo(cx, cy+f.halfH)
					faces[1].Close()
					visible[1] = true
				}

				var tp *paint.Path
				switch {
				case d >= 3:
					tp = &faces[4]
					visible[4] = true
				case d == 2:
					tp = &faces[3]
					visible[3] = true
				default:
					tp = &faces[2]
					visible[2] = true
				}
				tp.MoveTo(cx, cy-f.halfH-h)
				tp.LineTo(cx+f.halfW, cy-h)
				tp.LineTo(cx, cy+f.halfH-h)
				tp.LineTo(cx-f.halfW, cy-h)
				tp.Close()
			}
		}
		drawWallFaces(dst, &faces, visible, r.isCenter)
	}
}

func leftWallVisibility(r *worldRoom, x int, y int, f *renderFrame, rx int, ry int) (int, float32, bool) {
	d := wallDepth(r.snap.Terrain, x, y)
	h := wallHeightFromDepth(d, f.cam.Zoom)

	drawLeft := true
	if lx, ly := unrotateCoord(rx, ry+1, f.cam.Rot); lx >= r.offX && lx < r.offX+GridSize && ly >= r.offY && ly < r.offY+GridSize {
		if wallDepth(r.snap.Terrain, lx-r.offX, ly-r.offY) >= d {
			drawLeft = false
		}
	}
	return d, h, drawLeft
}

func rightWallVisibility(rx int, ry int, f *renderFrame, r *worldRoom, d int) bool {
	drawRight := true
	if rx2, ry2 := unrotateCoord(rx+1, ry, f.cam.Rot); rx2 >= r.offX && rx2 < r.offX+GridSize && ry2 >= r.offY && ry2 < r.offY+GridSize {
		if wallDepth(r.snap.Terrain, rx2-r.offX, ry2-r.offY) >= d {
			drawRight = false
		}
	}
	return drawRight
}

func (f *renderFrame) drawVisibleWalls(dst *paint.Canvas) {
	for sum := f.sumStart; sum <= f.sumEnd; sum++ {
		visRxMin := int(math.Floor((float64(sum)+f.diffMin)/2.0)) - 1
		visRxMax := int(math.Ceil((float64(sum)+f.diffMax)/2.0)) + 1
		for _, r := range f.visRooms {
			if !r.hasTerr || sum < r.minSum || sum > r.maxSum {
				continue
			}
			rxMin := max(r.rMinX, max(sum-r.rMaxY, visRxMin))
			rxMax := min(r.rMaxX, min(sum-r.rMinY, visRxMax))
			for rx := rxMin; rx <= rxMax; rx++ {
				ry := sum - rx
				globX, globY := unrotateCoord(rx, ry, f.cam.Rot)
				x := globX - r.offX
				y := globY - r.offY
				t := r.snap.Terrain[y*GridSize+x]
				if t != '1' && t != '3' {
					continue
				}
				cx := f.originX + float32(rx-ry)*f.halfW
				cy := f.originY + float32(rx+ry)*f.halfH
				if cx+f.halfW < -20 || cx-f.halfW > f.sz.W+20 || cy+f.halfH*4 < -40 || cy-f.extMargin > f.sz.H+40 {
					continue
				}
				f.drawWallAt(dst, r, rx, ry, x, y, cx, cy)
			}
		}
	}
}

func (f *renderFrame) prepareAnimation() {
	if f.p.startTime.IsZero() {
		f.p.startTime = time.Now()
	}
	f.animDur = time.Since(f.p.startTime)
	f.animSec = float32(f.animDur.Seconds())
	f.now = time.Now()
	f.flowPhase = f.p.advanceFlow(f.now)

	// Object-local 3D axes align with the isometric tile grid (rotated 45 deg from screen X/Y).
	f.objYaw = float64(f.cam.YawRadians()) + math.Pi/4
	f.objCos, f.objSin = float32(math.Cos(f.objYaw)), float32(math.Sin(f.objYaw))
}

func (f *renderFrame) drawGround() {
	// Pass 1: Static terrain floor + 2.5D walls rendered in a single GPU fragment shader pass.
	// Falls back to cached vector paint.Layer only if shader/texture is unavailable.
	if img := f.p.ensureTerrainImage(f.rooms); img != nil && shaders.Terrain != nil {
		var mr float32
		if f.multiRoom {
			mr = 1
		}
		f.cv.DrawShader(geom.Rect{W: f.sz.W, H: f.sz.H}, paint.ShaderCall{
			Shader: shaders.Terrain,
			Time:   f.animDur,
			Params: paint.ShaderParams{
				f.originX, f.originY, f.halfW, f.halfH,
				f.cam.Zoom, f.cosY, f.sinY, mr,
			},
			Tex0: paint.ShaderTexture{Image: img},
		})
	} else if f.cv.CanDrawLayer() {
		key := groundCacheKey{
			roomHash:  hashWorldRooms(f.rooms),
			roomCount: len(f.rooms),
			rot:       f.cam.Rot,
			zoom:      f.cam.Zoom,
			panX:      f.cam.PanX,
			panY:      f.cam.PanY,
			w:         f.sz.W,
			h:         f.sz.H,
		}
		if !f.p.groundValid || f.p.groundKey != key {
			lcv := f.p.groundLayer.Begin()
			lcv.DrawRect(geom.Rect{W: f.sz.W, H: f.sz.H}, paint.Paint{Color: geom.Hex(0x0f1216)})
			f.renderStaticTerrainAndWalls(lcv, true)
			f.p.groundLayer.End()
			f.p.groundKey = key
			f.p.groundValid = true
		}
		f.cv.DrawLayer(&f.p.groundLayer, geom.Offset{})
	} else {
		f.renderStaticTerrainAndWalls(f.cv, false)
	}
}

func (f *renderFrame) drawGrid() {
	if f.p.ShowGrid {
		step := 5
		if f.cam.Zoom >= 1.25 {
			step = 1
		}
		for i := 0; i <= GridSize; i += step {
			alpha := float32(0.10)
			if i%5 == 0 {
				alpha = 0.22
			}
			col := hexAlpha(0x4fc3f7, alpha)
			// Vertical grid line x = i - 0.5
			x0, y0 := rotateYawF(float32(i)-0.5, -0.5, f.cosY, f.sinY)
			x1, y1 := rotateYawF(float32(i)-0.5, float32(GridSize)-0.5, f.cosY, f.sinY)
			f.path.Reset()
			f.path.MoveTo(f.originX+(x0-y0)*f.halfW, f.originY+(x0+y0)*f.halfH)
			f.path.LineTo(f.originX+(x1-y1)*f.halfW, f.originY+(x1+y1)*f.halfH)
			f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 0.75, Color: col}})

			// Horizontal grid line y = i - 0.5
			x2, y2 := rotateYawF(-0.5, float32(i)-0.5, f.cosY, f.sinY)
			x3, y3 := rotateYawF(float32(GridSize)-0.5, float32(i)-0.5, f.cosY, f.sinY)
			f.path.Reset()
			f.path.MoveTo(f.originX+(x2-y2)*f.halfW, f.originY+(x2+y2)*f.halfH)
			f.path.LineTo(f.originX+(x3-y3)*f.halfW, f.originY+(x3+y3)*f.halfH)
			f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 0.75, Color: col}})
		}
	}
}

func (f *renderFrame) drawTowerZones() {
	if f.p.ShowTowerDPS {
		type dpsZone struct {
			radius float32
			hex    uint32
			fillA  float32
			lineA  float32
		}
		zones := []dpsZone{
			{20.5, 0x66bb6a, 0.04, 0.28},
			{15.5, 0xffca28, 0.05, 0.34},
			{10.5, 0xff9800, 0.07, 0.42},
			{5.5, 0xef5350, 0.12, 0.65},
		}
		for _, r := range f.visRooms {
			for _, obj := range r.snap.Objects {
				if obj.Type != "tower" {
					continue
				}
				tx := float32(r.offX + obj.X)
				ty := float32(r.offY + obj.Y)
				for _, z := range zones {
					corners := [4][2]float32{
						{tx - z.radius, ty - z.radius},
						{tx + z.radius, ty - z.radius},
						{tx + z.radius, ty + z.radius},
						{tx - z.radius, ty + z.radius},
					}
					f.path.Reset()
					for i, c := range corners {
						rx, ry := rotateYawF(c[0], c[1], f.cosY, f.sinY)
						px := f.originX + (rx-ry)*f.halfW
						py := f.originY + (rx+ry)*f.halfH
						if i == 0 {
							f.path.MoveTo(px, py)
						} else {
							f.path.LineTo(px, py)
						}
					}
					f.path.Close()
					f.cv.DrawPath(&f.path, paint.Paint{Color: hexAlpha(z.hex, z.fillA)})
					f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 1.1, Color: hexAlpha(z.hex, z.lineA)}})
				}
			}
		}
	}
}

func (f *renderFrame) drawHover() {
	if f.cam.HoverX >= 0 && f.cam.HoverX < GridSize && f.cam.HoverY >= 0 && f.cam.HoverY < GridSize &&
		(f.cam.HoverX != f.cam.SelectedX || f.cam.HoverY != f.cam.SelectedY) {
		hx, hy := float32(f.cam.HoverX), float32(f.cam.HoverY)
		corners := [4][2]float32{
			{hx - 0.5, hy - 0.5},
			{hx + 0.5, hy - 0.5},
			{hx + 0.5, hy + 0.5},
			{hx - 0.5, hy + 0.5},
		}
		f.path.Reset()
		for i, c := range corners {
			rx, ry := rotateYawF(c[0], c[1], f.cosY, f.sinY)
			px := f.originX + (rx-ry)*f.halfW
			py := f.originY + (rx+ry)*f.halfH
			if i == 0 {
				f.path.MoveTo(px, py)
			} else {
				f.path.LineTo(px, py)
			}
		}
		f.path.Close()
		f.cv.DrawPath(&f.path, paint.Paint{Color: hexAlpha(0x80deea, 0.14)})
		f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 1.0, Color: hexAlpha(0x80deea, 0.65)}})
	}
}

func (f *renderFrame) drawSelection() {
	if f.cam.SelectedX >= 0 && f.cam.SelectedX < GridSize && f.cam.SelectedY >= 0 && f.cam.SelectedY < GridSize {
		sx, sy := float32(f.cam.SelectedX), float32(f.cam.SelectedY)
		corners := [4][2]float32{
			{sx - 0.5, sy - 0.5},
			{sx + 0.5, sy - 0.5},
			{sx + 0.5, sy + 0.5},
			{sx - 0.5, sy + 0.5},
		}
		f.path.Reset()
		for i, c := range corners {
			rx, ry := rotateYawF(c[0], c[1], f.cosY, f.sinY)
			px := f.originX + (rx-ry)*f.halfW
			py := f.originY + (rx+ry)*f.halfH
			if i == 0 {
				f.path.MoveTo(px, py)
			} else {
				f.path.LineTo(px, py)
			}
		}
		f.path.Close()
		f.cv.DrawPath(&f.path, paint.Paint{Color: hexAlpha(0x4fc3f7, 0.25)})
		f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 1.2, Color: geom.Hex(0x4fc3f7)}})
	}
}

func (f *renderFrame) hasRoadAt(r *worldRoom, nx, ny int) bool {
	if nx >= 0 && nx < GridSize && ny >= 0 && ny < GridSize {
		return r.hasRoad[ny*GridSize+nx]
	}
	if !f.multiRoom {
		return false
	}
	dxRoom, lnx := 0, nx
	if lnx < 0 {
		dxRoom = -GridSize
		lnx += GridSize
	} else if lnx >= GridSize {
		dxRoom = GridSize
		lnx -= GridSize
	}
	dyRoom, lny := 0, ny
	if lny < 0 {
		dyRoom = -GridSize
		lny += GridSize
	} else if lny >= GridSize {
		dyRoom = GridSize
		lny -= GridSize
	}
	if nr, ok := f.roomByOffset[[2]int{r.offX + dxRoom, r.offY + dyRoom}]; ok {
		return nr.hasRoad[lny*GridSize+lnx]
	}
	return false
}

func (f *renderFrame) collectRoads() {
	for _, r := range f.visRooms {
		for _, obj := range r.snap.Objects {
			if obj.X < 0 || obj.X >= GridSize || obj.Y < 0 || obj.Y >= GridSize {
				continue
			}
			if obj.Type != "road" && obj.Type != "rampart" && obj.Type != "constructionSite" {
				continue
			}
			rx, ry := rotateYawF(float32(r.offX+obj.X), float32(r.offY+obj.Y), f.cosY, f.sinY)
			cx := f.originX + (rx-ry)*f.halfW
			cy := f.originY + (rx+ry)*f.halfH - wallTopPx(r.snap.Terrain, obj.X, obj.Y, f.cam.Zoom)
			if cx+f.halfW < -20 || cx-f.halfW > f.sz.W+20 || cy+f.halfH*4 < -40 || cy-f.halfH*4 > f.sz.H+40 {
				continue
			}
			if obj.Type == "road" {
				collectRoadSegments(f, r, obj, cx, cy)
			} else {
				drawObject(f.cv, &f.path, cx, cy, f.halfW, f.halfH, f.cam.Zoom, f.objCos, f.objSin, f.animDur, f.animSec, obj, !f.p.HideHPBars, f.p.resourceColor)
			}
		}
	}
}

func collectRoadSegments(f *renderFrame, r *worldRoom, obj screeps.RoomObject, cx float32, cy float32) {
	deg := 0
	for _, d := range [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {-1, -1}, {1, -1}, {-1, 1}} {
		if f.hasRoadAt(r, obj.X+d[0], obj.Y+d[1]) {
			deg++
		}
	}
	f.roadNodes = append(f.roadNodes, roadNode{cx: cx, cy: cy, wx: float32(r.offX + obj.X), wy: float32(r.offY + obj.Y), deg: deg})
	for _, d := range [4][2]int{{1, 0}, {0, 1}, {1, 1}, {1, -1}} {
		nx, ny := obj.X+d[0], obj.Y+d[1]
		if f.hasRoadAt(r, nx, ny) {
			nrx2, nry2 := rotateYawF(float32(r.offX+nx), float32(r.offY+ny), f.cosY, f.sinY)
			f.roadSegs = append(f.roadSegs, roadSeg{
				x1: cx, y1: cy,
				x2: f.originX + (nrx2-nry2)*f.halfW,
				y2: f.originY + (nrx2+nry2)*f.halfH,
			})
		}
	}
}

func (f *renderFrame) drawRoads() {
	// Draw connected sci-fi roadways in 4 clean layers so curbs and intersections merge seamlessly:
	// 1) Outer dark shadow casing  2) Steel-silver curb rails  3) Dark asphalt roadbed  4) Warm-gold dashes & junction diamonds
	if len(f.roadNodes) > 0 {
		roadW := max(float32(2.0), f.halfH*0.64)
		shadowStroke := &paint.Stroke{Width: roadW * 1.34, Color: hexAlpha(0x0b0e14, 0.72)}
		curbStroke := &paint.Stroke{Width: roadW * 1.08, Color: geom.Hex(0x6d7d94)}
		bedStroke := &paint.Stroke{Width: roadW * 0.76, Color: geom.Hex(0x212835)}

		// Layer 1: Outer shadow casing
		for _, n := range f.roadNodes {
			drawIsoEllipse(f.cv, &f.path, n.cx, n.cy, f.halfW*0.42, f.halfH*0.42, hexAlpha(0x0b0e14, 0.65), nil)
		}
		for _, s := range f.roadSegs {
			f.path.Reset()
			f.path.MoveTo(s.x1, s.y1)
			f.path.LineTo(s.x2, s.y2)
			f.cv.DrawPath(&f.path, paint.Paint{Stroke: shadowStroke})
		}

		// Layer 2: Steel-silver outer curb rails
		for _, n := range f.roadNodes {
			drawIsoEllipse(f.cv, &f.path, n.cx, n.cy, f.halfW*0.35, f.halfH*0.35, geom.Hex(0x6d7d94), nil)
		}
		for _, s := range f.roadSegs {
			f.path.Reset()
			f.path.MoveTo(s.x1, s.y1)
			f.path.LineTo(s.x2, s.y2)
			f.cv.DrawPath(&f.path, paint.Paint{Stroke: curbStroke})
		}

		// Layer 3: Dark metallic asphalt roadbed
		for _, n := range f.roadNodes {
			drawIsoEllipse(f.cv, &f.path, n.cx, n.cy, f.halfW*0.26, f.halfH*0.26, geom.Hex(0x212835), nil)
		}
		for _, s := range f.roadSegs {
			f.path.Reset()
			f.path.MoveTo(s.x1, s.y1)
			f.path.LineTo(s.x2, s.y2)
			f.cv.DrawPath(&f.path, paint.Paint{Stroke: bedStroke})
		}

		// Layer 4: Dashed warm-gold centerline & glowing intersection diamond pads
		if f.halfW >= 7 {
			dashStroke := &paint.Stroke{Width: max(float32(1.0), roadW*0.13), Color: hexAlpha(0xffd56b, 0.85)}
			for _, s := range f.roadSegs {
				dx, dy := s.x2-s.x1, s.y2-s.y1
				f.path.Reset()
				f.path.MoveTo(s.x1+dx*0.22, s.y1+dy*0.22)
				f.path.LineTo(s.x1+dx*0.42, s.y1+dy*0.42)
				f.path.MoveTo(s.x1+dx*0.58, s.y1+dy*0.58)
				f.path.LineTo(s.x1+dx*0.78, s.y1+dy*0.78)
				f.cv.DrawPath(&f.path, paint.Paint{Stroke: dashStroke})
			}
			juncStroke := &paint.Stroke{Width: max(float32(1.1), roadW*0.14), Color: hexAlpha(0xd8f3ff, 0.90)}
			for _, n := range f.roadNodes {
				if n.deg < 3 {
					continue
				}
				const rj = float32(0.18)
				corners := [4][2]float32{
					{n.wx - rj, n.wy - rj},
					{n.wx + rj, n.wy - rj},
					{n.wx + rj, n.wy + rj},
					{n.wx - rj, n.wy + rj},
				}
				f.path.Reset()
				for i, c := range corners {
					rx, ry := rotateYawF(c[0], c[1], f.cosY, f.sinY)
					px := f.originX + (rx-ry)*f.halfW
					py := f.originY + (rx+ry)*f.halfH
					if i == 0 {
						f.path.MoveTo(px, py)
					} else {
						f.path.LineTo(px, py)
					}
				}
				f.path.Close()
				f.cv.DrawPath(&f.path, paint.Paint{Color: geom.Hex(0x283242)})
				f.cv.DrawPath(&f.path, paint.Paint{Stroke: juncStroke})
			}
		}
	}
}

func (f *renderFrame) collectStructures() {
	for _, r := range f.visRooms {
		for key, objs := range r.byTile {
			has3D := false
			for _, obj := range objs {
				if obj.Type != "road" && obj.Type != "rampart" && obj.Type != "constructionSite" {
					has3D = true
					break
				}
			}
			if !has3D {
				continue
			}
			x, y := key%GridSize, key/GridSize
			rx, ry := rotateYawF(float32(r.offX+x), float32(r.offY+y), f.cosY, f.sinY)
			cx := f.originX + (rx-ry)*f.halfW
			cy := f.originY + (rx+ry)*f.halfH - wallTopPx(r.snap.Terrain, x, y, f.cam.Zoom)
			if cx+f.halfW < -20 || cx-f.halfW > f.sz.W+20 || cy+f.halfH*4 < -40 || cy-f.extMargin > f.sz.H+40 {
				continue
			}
			f.items = append(f.items, drawItem{
				depth:  rx + ry,
				tieKey: r.snap.Room + ":" + strconv.Itoa(key),
				r:      r,
				x:      x,
				y:      y,
				cx:     cx,
				cy:     cy,
			})
		}
	}
}

func (f *renderFrame) collectCreeps() {
	for _, c := range f.allCreeps {
		frx, fry := rotateYawF(c.gfx, c.gfy, f.cosY, f.sinY)
		ocx := f.originX + (frx-fry)*f.halfW
		ocy := f.originY + (frx+fry)*f.halfH - c.lift
		if ocx+f.halfW < -20 || ocx-f.halfW > f.sz.W+20 || ocy+f.halfH*4 < -40 || ocy-f.extMargin > f.sz.H+40 {
			continue
		}
		f.items = append(f.items, drawItem{
			depth:   c.depth,
			tieKey:  c.obj.ID,
			isCreep: true,
			cx:      ocx,
			cy:      ocy,
			creep:   c,
		})
	}
	sort.Slice(f.items, func(i, j int) bool {
		if f.items[i].depth != f.items[j].depth {
			return f.items[i].depth < f.items[j].depth
		}
		if f.items[i].isCreep != f.items[j].isCreep {
			return !f.items[i].isCreep
		}
		return f.items[i].tieKey < f.items[j].tieKey
	})
}

func (f *renderFrame) drawItems() {
	for _, it := range f.items {
		if it.isCreep {
			drawRaisedCreep(it, f)
			continue
		}
		if objs, ok := it.r.byTile[it.y*GridSize+it.x]; ok {
			var stackH float32
			for _, obj := range objs {
				if obj.Type == "road" || obj.Type == "rampart" || obj.Type == "constructionSite" {
					continue
				}
				oCos, oSin := f.objCos, f.objSin
				if obj.Type == "tower" {
					if ang, ok := f.p.resolveTowerFacing(obj); ok {
						tYaw := f.objYaw + ang
						oCos, oSin = float32(math.Cos(tYaw)), float32(math.Sin(tYaw))
					}
				}
				drawObject(f.cv, &f.path, it.cx, it.cy-stackH, f.halfW, f.halfH, f.cam.Zoom, oCos, oSin, f.animDur, f.animSec, obj, !f.p.HideHPBars, f.p.resourceColor)
				if h, _ := objectBoxMetrics(obj.Type, f.cam.Zoom); h > 0 {
					stackH += h * 0.65
				}
			}
		}
	}
}

func drawRaisedCreep(it drawItem, f *renderFrame) {
	c := it.creep
	var stackH float32
	tx := int(math.Round(float64(c.fx)))
	ty := int(math.Round(float64(c.fy)))
	if tx >= 0 && tx < GridSize && ty >= 0 && ty < GridSize {
		for _, st := range c.room.byTile[ty*GridSize+tx] {
			if h, _ := objectBoxMetrics(st.Type, f.cam.Zoom); h > 0 {
				stackH += h * 0.65
			}
		}
	}
	facing := f.p.resolveUnitFacing(c.obj, c.fx, c.fy, c.gfx, c.gfy)
	cYaw := f.objYaw + facing
	drawObject(f.cv, &f.path, it.cx, it.cy-stackH, f.halfW, f.halfH, f.cam.Zoom, float32(math.Cos(cYaw)), float32(math.Sin(cYaw)), f.animDur, f.animSec, c.obj, !f.p.HideHPBars, f.p.resourceColor)
}

func (f *renderFrame) drawBorders() {
	// Room Boundary Delineation: crisp translucent borders along every rendered 50x50 room
	if f.multiRoom && !f.p.HideBorders {
		for _, r := range f.visRooms {
			if !r.isCenter {
				drawRoomBorderYaw(f.cv, &f.path, r, f.originX, f.originY, f.halfW, f.halfH, f.cosY, f.sinY, hexAlpha(0x78909c, 0.35), 1.0)
			}
		}
		for _, r := range f.visRooms {
			if r.isCenter {
				drawRoomBorderYaw(f.cv, &f.path, r, f.originX, f.originY, f.halfW, f.halfH, f.cosY, f.sinY, hexAlpha(0x4fc3f7, 0.55), 1.5)
			}
		}
	}
}

// worldEdgeColor is the line along a side of a room that faces out of the world.
var worldEdgeColor = hexAlpha(0xfabf4d, 0.85)

// drawWorldEdge draws each side of a room in view that faces a room outside the world.
func (f *renderFrame) drawWorldEdge() {
	if f.p.InWorld == nil {
		return
	}
	for _, r := range f.visRooms {
		wx, wy, ok := ParseRoomCoords(r.snap.Room)
		if !ok {
			continue
		}
		minX, maxX := float32(r.offX)-0.5, float32(r.offX+GridSize)-0.5
		minY, maxY := float32(r.offY)-0.5, float32(r.offY+GridSize)-0.5
		for _, side := range []struct {
			dx, dy         int
			x0, y0, x1, y1 float32
		}{
			{0, -1, minX, minY, maxX, minY},
			{1, 0, maxX, minY, maxX, maxY},
			{0, 1, minX, maxY, maxX, maxY},
			{-1, 0, minX, minY, minX, maxY},
		} {
			if f.p.InWorld(FormatRoomCoords(wx+side.dx, wy+side.dy)) {
				continue
			}
			ax, ay := f.isoPoint(side.x0, side.y0)
			bx, by := f.isoPoint(side.x1, side.y1)
			f.path.Reset()
			f.path.MoveTo(ax, ay)
			f.path.LineTo(bx, by)
			f.cv.DrawPath(&f.path, paint.Paint{Stroke: &paint.Stroke{Width: 2.5, Color: worldEdgeColor}})
		}
	}
}

// isoPoint is the screen point of grid position (gx, gy) at ground level.
func (f *renderFrame) isoPoint(gx, gy float32) (x, y float32) {
	frx, fry := rotateYawF(gx, gy, f.cosY, f.sinY)
	return f.originX + (frx-fry)*f.halfW, f.originY + (frx+fry)*f.halfH
}

func (f *renderFrame) drawBeams() {
	// Pass 3: Action beams (harvest, upgrade, build, repair, attack, heal)
	if !f.p.HideBeams {
		if f.p.beamTicks == nil {
			f.p.beamTicks = map[string]int64{}
		}
		for _, r := range f.visRooms {
			since, ok := f.p.beamTicks[r.snap.Room]
			if !ok || since > r.snap.GameTime {
				since = r.snap.GameTime - 1
			}
			f.p.beamTicks[r.snap.Room] = r.snap.GameTime
			for _, obj := range r.snap.Objects {
				if obj.Raw == nil {
					continue
				}
				al, sx, sy, live := f.p.holdBeams(r.snap.Room, obj, since, f.now)
				if al == nil {
					continue
				}
				if live && (obj.Type == "creep" || obj.Type == "powerCreep") && f.p.CreepPos != nil {
					if pos, ok := f.p.CreepPos[obj.ID]; ok {
						sx, sy = pos[0], pos[1]
					}
				}
				srx, sry := rotateYawF(float32(r.offX)+sx, float32(r.offY)+sy, f.cosY, f.sinY)
				scx := f.originX + (srx-sry)*f.halfW
				scy := f.originY + (srx+sry)*f.halfH - 5*f.cam.Zoom

				drawActionBeam(f.cv, &f.path, scx, scy, f.originX, f.originY, f.halfW, f.halfH, f.cam.Zoom, f.cosY, f.sinY, f.flowPhase, r.offX, r.offY, r.byTile, al, f.p.resourceColor)
			}
		}
		f.drawReactions()
		f.drawProduction()
		f.drawPower()
		f.p.dropHeldBeams(f.now)
	}
}

// beamHold is the least time an action's beam stays on screen: at high speeds a tick is over in
// a frame or two, too soon to see a beam or its pulses.
const beamHold = 600 * time.Millisecond

// heldBeam is an actor's last actionLog, where the actor was when it logged it, and how long its
// beams are drawn.
type heldBeam struct {
	al    map[string]any
	x, y  float32
	until time.Time
	seen  time.Time
}

// holdBeams returns the actions of obj to draw as beams at now, and the tile they start from:
// those it logged this tick, from where it is; or the last it logged since tick since (on a
// tick the viewer did not see), or within beamHold, from where it was then.
func (p *Painter) holdBeams(room string, obj screeps.RoomObject, since int64, now time.Time) (al map[string]any, x, y float32, live bool) {
	if p.heldBeams == nil {
		p.heldBeams = map[string]heldBeam{}
	}
	key := room + "/" + obj.ID
	h, held := p.heldBeams[key]
	if cur, ok := obj.Raw["actionLog"].(map[string]any); ok && len(cur) > 0 {
		h, live = heldBeam{al: cur, x: float32(obj.X), y: float32(obj.Y), until: now.Add(beamHold)}, true
	} else if ra, ok := obj.Raw["recentActions"].(map[string]any); ok && rawFloat(ra["tick"]) > float64(since) {
		log, _ := ra["log"].(map[string]any)
		h = heldBeam{al: log, x: float32(rawFloat(ra["x"])), y: float32(rawFloat(ra["y"])), until: now.Add(beamHold)}
	} else if !held || now.After(h.until) {
		return nil, 0, 0, false
	}
	h.seen = now
	p.heldBeams[key] = h
	return h.al, h.x, h.y, live
}

func rawFloat(v any) float64 {
	f, _ := v.(float64)
	return f
}

// actionsSince returns obj's actions this tick, else the last it logged after tick since.
func actionsSince(obj screeps.RoomObject, since int64) map[string]any {
	if al, ok := obj.Raw["actionLog"].(map[string]any); ok && len(al) > 0 {
		return al
	}
	if ra, ok := obj.Raw["recentActions"].(map[string]any); ok && int64(rawFloat(ra["tick"])) > since {
		al, _ := ra["log"].(map[string]any)
		return al
	}
	return nil
}

// freshActions returns obj's actions this tick, at tick now, or, as the viewer may not have
// drawn the tick before, the actions it logged then; with the tick they were logged. Older
// actions, which the engine keeps until the actor next acts, are none.
func freshActions(obj screeps.RoomObject, now int64) (map[string]any, int64) {
	if al, ok := obj.Raw["actionLog"].(map[string]any); ok && len(al) > 0 {
		return al, now
	}
	if ra, ok := obj.Raw["recentActions"].(map[string]any); ok {
		if tick := int64(rawFloat(ra["tick"])); tick >= now-1 {
			al, _ := ra["log"].(map[string]any)
			return al, tick
		}
	}
	return nil, 0
}

// dropHeldBeams forgets the actions of actors not drawn at now: gone, or held past beamHold.
func (p *Painter) dropHeldBeams(now time.Time) {
	for k, h := range p.heldBeams {
		if !h.seen.Equal(now) {
			delete(p.heldBeams, k)
		}
	}
}

func (f *renderFrame) drawVisuals() {
	// Pass 4: bot blueprints and the RoomVisual overlay, each a layer of its own.
	for _, r := range f.visRooms {
		if !f.p.HideBlueprints {
			for _, v := range f.p.Blueprints[r.snap.Room] {
				drawVisualOp(f.cv, &f.path, f.originX, f.originY, f.halfW, f.halfH, f.cosY, f.sinY, float32(r.offX), float32(r.offY), v)
			}
		}
		if f.p.ShowVisuals {
			for _, v := range r.snap.Visuals {
				drawVisualOp(f.cv, &f.path, f.originX, f.originY, f.halfW, f.halfH, f.cosY, f.sinY, float32(r.offX), float32(r.offY), v)
			}
		}
	}
}

// Speech bubble colours and padding, in pixels: the bubble keeps its size at every zoom so
// the text stays readable.
var (
	speechFill   = geom.RGBA(0.96, 0.97, 0.98, 0.92)
	speechStroke = geom.RGBA(0.12, 0.16, 0.22, 0.55)
	speechInk    = geom.RGBA(0.07, 0.09, 0.12, 1)
)

const speechPadX, speechPadY = 4, 2

// drawSpeech draws what each creep said this tick (Creep.say) in a bubble above it.
func (f *renderFrame) drawSpeech() {
	if f.p.HideSpeech || f.p.Speech == nil || f.p.Speech.Shaper == nil {
		return
	}
	for _, c := range f.allCreeps {
		say, _ := c.obj.Raw["say"].(string)
		if say == "" {
			continue
		}
		frx, fry := rotateYawF(c.gfx, c.gfy, f.cosY, f.sinY)
		cx := f.originX + (frx-fry)*f.halfW
		tip := f.originY + (frx+fry)*f.halfH - 2.2*f.halfH - c.lift
		l := f.p.Speech.Get(say)
		sz := l.Size()
		box := geom.Rect{X: cx - sz.W/2 - speechPadX, Y: tip - sz.H - 2*speechPadY - 3, W: sz.W + 2*speechPadX, H: sz.H + 2*speechPadY}
		if box.X+box.W < 0 || box.X > f.sz.W || box.Y+box.H < 0 || box.Y > f.sz.H {
			continue
		}
		f.cv.DrawRRect(geom.RRectAll(box, 4), paint.Paint{Color: speechFill, Stroke: &paint.Stroke{Width: 1, Color: speechStroke}})
		f.path.Reset() // the pointer under the bubble
		f.path.MoveTo(cx-3, box.Y+box.H-0.5)
		f.path.LineTo(cx+3, box.Y+box.H-0.5)
		f.path.LineTo(cx, tip)
		f.path.Close()
		f.cv.DrawPath(&f.path, paint.Paint{Color: speechFill})
		f.cv.DrawText(l, geom.Offset{X: cx, Y: box.Y + box.H/2}, paint.TextAnchor{X: 0.5, Y: 0.5}, speechInk)
	}
}

func drawIsoEllipse(cv *paint.Canvas, p *paint.Path, cx, cy, rx, ry float32, fill geom.Color, stroke *paint.Stroke) {
	const n = 20
	p.Reset()
	for i := range n {
		ang := float64(i) * (2 * math.Pi / n)
		x := cx + rx*float32(math.Cos(ang))
		y := cy + ry*float32(math.Sin(ang))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	p.Close()
	cv.DrawPath(p, paint.Paint{Color: fill, Stroke: stroke})
}

func drawDiamond(cv *paint.Canvas, p *paint.Path, cx, cy, hw, hh float32, fill, stroke geom.Color) {
	p.Reset()
	p.MoveTo(cx, cy-hh)
	p.LineTo(cx+hw, cy)
	p.LineTo(cx, cy+hh)
	p.LineTo(cx-hw, cy)
	p.Close()
	var st *paint.Stroke
	if stroke.A > 0 {
		st = &paint.Stroke{Width: 0.75, Color: stroke}
	}
	cv.DrawPath(p, paint.Paint{Color: fill, Stroke: st})
}

func drawIsoBox(cv *paint.Canvas, p *paint.Path, cx, cy, hw, hh, h float32, top, left, right geom.Color) {
	drawIsoBoxCulled(cv, p, cx, cy, hw, hh, h, top, left, right, true, true)
}

func drawIsoBoxCulled(cv *paint.Canvas, p *paint.Path, cx, cy, hw, hh, h float32, top, left, right geom.Color, drawLeft, drawRight bool) {
	if drawLeft {
		p.Reset()
		p.MoveTo(cx-hw, cy-h)
		p.LineTo(cx, cy+hh-h)
		p.LineTo(cx, cy+hh)
		p.LineTo(cx-hw, cy)
		p.Close()
		cv.DrawPath(p, paint.Paint{Color: left})
	}

	if drawRight {
		p.Reset()
		p.MoveTo(cx, cy+hh-h)
		p.LineTo(cx+hw, cy-h)
		p.LineTo(cx+hw, cy)
		p.LineTo(cx, cy+hh)
		p.Close()
		cv.DrawPath(p, paint.Paint{Color: right})
	}

	// Top face with subtle beveled inner plateau (skip inner bevel when tiny/zoomed out)
	if hw >= 6 {
		p.Reset()
		p.MoveTo(cx, cy-hh-h)
		p.LineTo(cx+hw, cy-h)
		p.LineTo(cx, cy+hh-h)
		p.LineTo(cx-hw, cy-h)
		p.Close()
		cv.DrawPath(p, paint.Paint{Color: darken(top, 0.92)})

		ihw, ihh := hw*0.82, hh*0.82
		p.Reset()
		p.MoveTo(cx, cy-ihh-h)
		p.LineTo(cx+ihw, cy-h)
		p.LineTo(cx, cy+ihh-h)
		p.LineTo(cx-ihw, cy-h)
		p.Close()
		cv.DrawPath(p, paint.Paint{Color: top})
	} else {
		p.Reset()
		p.MoveTo(cx, cy-hh-h)
		p.LineTo(cx+hw, cy-h)
		p.LineTo(cx, cy+hh-h)
		p.LineTo(cx-hw, cy-h)
		p.Close()
		cv.DrawPath(p, paint.Paint{Color: top})
	}
}

func drawSoftShadow(cv *paint.Canvas, p *paint.Path, cx, cy, rx, ry float32) {
	// Two-layer elliptical drop shadow shifted down-right to match upper-left sun.
	sx, sy := cx+rx*0.14, cy+ry*0.16
	drawIsoEllipse(cv, p, sx, sy, rx*1.12, ry*1.12, hexAlpha(0x000000, 0.22), nil)
	drawIsoEllipse(cv, p, sx, sy, rx*0.82, ry*0.82, hexAlpha(0x000000, 0.34), nil)
}

func objEnergy(obj screeps.RoomObject) (int, int) {
	en := obj.Energy
	capVal := 0
	if obj.Raw != nil {
		if v, ok := obj.Raw["energyCapacity"].(float64); ok {
			capVal = int(v)
		}
		if st, ok := obj.Raw["store"].(map[string]any); ok {
			if v, ok := st["energy"].(float64); ok {
				en = int(v)
			}
		}
		if sc, ok := obj.Raw["storeCapacityResource"].(map[string]any); ok {
			if v, ok := sc["energy"].(float64); ok && int(v) > capVal {
				capVal = int(v)
			}
		}
		if capVal == 0 {
			if v, ok := obj.Raw["storeCapacity"].(float64); ok {
				capVal = int(v)
			}
		}
	}
	return en, capVal
}

func creepRoleFlags(obj screeps.RoomObject) (hasAttack, hasHeal, hasWork, hasCarry bool) {
	if obj.Raw == nil {
		return false, false, false, false
	}
	body, ok := obj.Raw["body"].([]any)
	if !ok {
		return false, false, false, false
	}
	for _, raw := range body {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		switch m["type"] {
		case "attack", "ranged_attack":
			hasAttack = true
		case "heal":
			hasHeal = true
		case "work":
			hasWork = true
		case "carry":
			hasCarry = true
		}
	}
	return hasAttack, hasHeal, hasWork, hasCarry
}

func creepRoleFlag(obj screeps.RoomObject) float32 {
	// Prefer explicit role prefix in creep name (e.g. "harvester_123", "R_skirmisher_456", "dismantler_789").
	lower := strings.ToLower(obj.Name)
	switch {
	case strings.Contains(lower, "pioneer"), strings.Contains(lower, "remotebuilder"):
		return 11
	case strings.Contains(lower, "mineral"):
		return 10
	case strings.Contains(lower, "claimer"), strings.Contains(lower, "reserver"):
		return 9
	case strings.Contains(lower, "skirmisher"):
		return 8
	case strings.Contains(lower, "healer"), strings.Contains(lower, "medic"):
		return 7
	case strings.Contains(lower, "dismantler"):
		return 6
	case strings.Contains(lower, "defender"), strings.Contains(lower, "brawler"),
		strings.Contains(lower, "guardian"), strings.Contains(lower, "assault"):
		return 5
	case strings.Contains(lower, "scout"):
		return 4
	case strings.Contains(lower, "upgrader"):
		return 3
	case strings.Contains(lower, "builder"), strings.HasPrefix(lower, "b_"):
		return 2
	case strings.Contains(lower, "hauler"), strings.Contains(lower, "transporter"):
		return 1
	case strings.Contains(lower, "harvester"), strings.Contains(lower, "miner"):
		return 0
	}
	return inferBodyRole(obj)
}

func objectActionAngle(obj screeps.RoomObject, fx, fy float32) (float64, bool) {
	if obj.Raw == nil {
		return 0, false
	}
	al, ok := obj.Raw["actionLog"].(map[string]any)
	if !ok || len(al) == 0 {
		return 0, false
	}
	for _, key := range []string{"attack", "rangedAttack", "dismantle", "harvest", "upgradeController", "claimController", "reserveController", "attackController", "build", "repair", "heal", "rangedHeal", "transfer", "withdraw", "pickup"} {
		raw, exists := al[key]
		if !exists || raw == nil {
			continue
		}
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		tx, okX := m["x"].(float64)
		ty, okY := m["y"].(float64)
		if !okX || !okY {
			continue
		}
		dx := tx - float64(fx)
		dy := ty - float64(fy)
		if dx*dx+dy*dy > 1e-4 {
			return math.Atan2(dy, dx), true
		}
	}
	return 0, false
}

func lerpAngle(cur, target, alpha float64) float64 {
	diff := math.Mod(target-cur+math.Pi, 2*math.Pi)
	if diff < 0 {
		diff += 2 * math.Pi
	}
	diff -= math.Pi
	return cur + diff*alpha
}

func (p *Painter) resolveUnitFacing(obj screeps.RoomObject, fx, fy, gfx, gfy float32) float64 {
	if p.creepFacing == nil {
		p.creepFacing = make(map[string]float64, 64)
	}
	if p.creepLastPos == nil {
		p.creepLastPos = make(map[string][2]float32, 64)
	}
	cur, hasCur := p.creepFacing[obj.ID]

	// 1. Prioritize active work/combat target from actionLog.
	if targetAng, ok := objectActionAngle(obj, fx, fy); ok {
		if hasCur {
			cur = lerpAngle(cur, targetAng, 0.35)
		} else {
			cur = targetAng
		}
		p.creepFacing[obj.ID] = cur
		p.creepLastPos[obj.ID] = [2]float32{gfx, gfy}
		return cur
	}

	// 2. Otherwise track movement vector in world coordinates.
	if prev, ok := p.creepLastPos[obj.ID]; ok {
		dx := float64(gfx - prev[0])
		dy := float64(gfy - prev[1])
		dist2 := dx*dx + dy*dy
		if dist2 > 0.0004 && dist2 < 9.0 {
			moveAng := math.Atan2(dy, dx)
			if hasCur {
				cur = lerpAngle(cur, moveAng, 0.28)
			} else {
				cur = moveAng
			}
			p.creepFacing[obj.ID] = cur
		}
	}
	p.creepLastPos[obj.ID] = [2]float32{gfx, gfy}
	return cur
}

func (p *Painter) resolveTowerFacing(obj screeps.RoomObject) (float64, bool) {
	if p.creepFacing == nil {
		p.creepFacing = make(map[string]float64, 64)
	}
	if ang, ok := objectActionAngle(obj, float32(obj.X), float32(obj.Y)); ok {
		if cur, has := p.creepFacing[obj.ID]; has {
			ang = lerpAngle(cur, ang, 0.35)
		}
		p.creepFacing[obj.ID] = ang
		return ang, true
	}
	if cur, has := p.creepFacing[obj.ID]; has {
		return cur, true
	}
	return 0, false
}

func sdfObjectKind(obj screeps.RoomObject) (kind float32, padX, padTop, padBot float32, ok bool) {
	m, ok := sdfModels[obj.Type]
	if obj.Type == "ruin" && ruinStructureType(obj) == "tower" {
		m = ruinedTowerSDF
	}
	return m.kind, m.x, m.top, m.bottom, ok
}

// ruinStructureType returns the type of the structure a ruin was left by. The server stores it as
// structure.type; the game API names it structureType.
func ruinStructureType(obj screeps.RoomObject) string {
	s, ok := obj.Raw["structure"].(map[string]any)
	if !ok {
		return ""
	}
	if t, ok := s["type"].(string); ok {
		return t
	}
	t, _ := s["structureType"].(string)
	return t
}

func drawObject(cv *paint.Canvas, p *paint.Path, cx, cy, hw, hh, z, cosY, sinY float32, animDur time.Duration, animSec float32, obj screeps.RoomObject, showHP bool, ink func(string) geom.Color) {
	if obj.Type == "road" {
		drawIsoEllipse(cv, p, cx, cy, hw*0.36, hh*0.36, geom.Hex(0x4b515d), nil)
		return
	}
	if obj.Type == "rampart" {
		col := geom.Hex(0x36c778)
		if obj.User != "" {
			col = mixColor(col, UserColor(obj.User), 0.35)
		}
		fill := col
		fill.A = 0.16
		rim := col
		rim.A = 0.72
		drawIsoEllipse(cv, p, cx, cy, hw*0.84, hh*0.84, fill, &paint.Stroke{Width: max(float32(1), 0.9*z), Color: rim})
		return
	}
	if obj.Type == "constructionSite" {
		col := geom.Hex(0x4fc3f7)
		if obj.User != "" {
			col = mixColor(col, UserColor(obj.User), 0.45)
		}
		fill := col
		fill.A = 0.14
		stroke := col
		stroke.A = 0.80
		drawIsoEllipse(cv, p, cx, cy, hw*0.56, hh*0.56, fill,
			&paint.Stroke{Width: max(float32(1), 0.9*z), Color: stroke})
		if obj.Raw != nil {
			prog, _ := obj.Raw["progress"].(float64)
			tot, _ := obj.Raw["progressTotal"].(float64)
			if tot > 0 && prog > 0 {
				ratio := geom.Clamp32(float32(prog/tot), 0.12, 1.0)
				inner := col
				inner.A = 0.45
				drawIsoEllipse(cv, p, cx, cy, hw*0.46*ratio, hh*0.46*ratio, inner, nil)
			}
		}
		return
	}

	if drawObjectShader(cv, cx, cy, hw, hh, z, cosY, sinY, animDur, obj, showHP, ink) {
		return
	}

	drawFallbackObject(cv, p, cx, cy, hw, hh, z, animSec, obj)
}

func objectFactionColor(obj screeps.RoomObject, ink func(string) geom.Color) geom.Color {
	var factionCol geom.Color
	switch obj.Type {
	case "source", "resource":
		factionCol = geom.Hex(0xffb300)
	case "mineral":
		factionCol = geom.Hex(0x00acc1)
		if typ, _ := mineralOf(obj); typ != "" {
			factionCol = ink(typ)
		}
	case "controller":
		if obj.User != "" {
			factionCol = mixColor(geom.Hex(0x80cbc4), UserColor(obj.User), 0.55)
		} else {
			factionCol = geom.Hex(0x90a4ae)
		}
	case "spawn":
		factionCol = mixColor(geom.Hex(0x66bb6a), UserColor(obj.User), 0.55)
	case "tower":
		factionCol = mixColor(geom.Hex(0xef5350), UserColor(obj.User), 0.40)
	case "storage", "terminal":
		factionCol = geom.Hex(0xab47bc)
	case "factory":
		factionCol = factoryColor
		if product, _ := obj.Raw["product"].(string); product != "" {
			factionCol = ink(product)
		}
	case "deposit":
		dt, _ := obj.Raw["depositType"].(string)
		factionCol = ink(dt)
	case "container":
		factionCol = geom.Hex(0x8d6e63)
	case "constructedWall":
		factionCol = geom.Hex(0x607d8b)
	case "lab":
		res, _ := labContents(obj)
		factionCol = MineralColor(res)
	default:
		factionCol = UserColor(obj.User)
	}
	return factionCol
}

func drawDamagedCreepHealth(showHP bool, obj screeps.RoomObject, z float32, hw float32, cx float32, cy float32, hh float32, cv *paint.Canvas) {
	if showHP && (obj.Type == "creep" || obj.Type == "powerCreep") && obj.HitsMax > 0 && obj.Hits < obj.HitsMax {
		h, _ := objectBoxMetrics(obj.Type, z)
		ratio := geom.Clamp32(float32(obj.Hits)/float32(obj.HitsMax), 0, 1)
		barW := hw * 1.1
		barH := max(float32(2), 2.5*z)
		bx := cx - barW/2
		by := cy - hh - (h + 5*z)
		hpCol := geom.Hex(0x66bb6a)
		if ratio < 0.35 {
			hpCol = geom.Hex(0xef5350)
		} else if ratio < 0.70 {
			hpCol = geom.Hex(0xffb74d)
		}
		cv.DrawRect(geom.Rect{X: bx, Y: by, W: barW, H: barH}, paint.Paint{Color: geom.Hex(0x1a2228)})
		cv.DrawRect(geom.Rect{X: bx, Y: by, W: barW * ratio, H: barH}, paint.Paint{Color: hpCol})
	}
}

func drawIsoPyramid(cv *paint.Canvas, p *paint.Path, cx, cy, hw, hh, h float32, left, right, base geom.Color) {
	// Left-front face
	p.Reset()
	p.MoveTo(cx, cy-h-hh*0.3)
	p.LineTo(cx, cy+hh)
	p.LineTo(cx-hw, cy)
	p.Close()
	cv.DrawPath(p, paint.Paint{Color: left})

	// Right-front face
	p.Reset()
	p.MoveTo(cx, cy-h-hh*0.3)
	p.LineTo(cx+hw, cy)
	p.LineTo(cx, cy+hh)
	p.Close()
	cv.DrawPath(p, paint.Paint{Color: right, Stroke: &paint.Stroke{Width: 0.6, Color: base}})
}

func drawIsoOctagon(cv *paint.Canvas, p *paint.Path, cx, cy, hw, hh, h float32, top, left, right geom.Color) {
	// Smooth 16-segment isometric cylinder with directional shading across the curved front wall.
	const n = 16
	var pts [n]geom.Offset
	for i := range n {
		ang := float64(i) * (2 * math.Pi / n)
		pts[i] = geom.Offset{
			X: cx + hw*float32(math.Cos(ang)),
			Y: cy + hh*float32(math.Sin(ang)),
		}
	}

	// Front-facing half of the cylinder (angles 0..pi, indices 0..n/2)
	for i := range n / 2 {
		a := pts[i]
		b := pts[i+1]
		t := float32(i) / float32(n/2-1) // 0=right, 1=left
		col := mixColor(right, left, t)
		p.Reset()
		p.MoveTo(a.X, a.Y-h)
		p.LineTo(b.X, b.Y-h)
		p.LineTo(b.X, b.Y)
		p.LineTo(a.X, a.Y)
		p.Close()
		cv.DrawPath(p, paint.Paint{Color: col})
	}

	// Smooth top ellipse with subtle bright rim
	p.Reset()
	p.MoveTo(pts[0].X, pts[0].Y-h)
	for i := 1; i < n; i++ {
		p.LineTo(pts[i].X, pts[i].Y-h)
	}
	p.Close()
	rim := mixColor(top, geom.Hex(0xffffff), 0.18)
	rim.A = 0.55
	cv.DrawPath(p, paint.Paint{Color: top, Stroke: &paint.Stroke{Width: 0.65, Color: rim}})
}

func isSpawningCreep(obj screeps.RoomObject) bool {
	if obj.Type != "creep" && obj.Type != "powerCreep" {
		return false
	}
	if obj.Raw == nil {
		return false
	}
	b, ok := obj.Raw["spawning"].(bool)
	return ok && b
}

func layerOrder(typ string) int {
	switch typ {
	case "road":
		return 0
	case "rampart":
		return 1
	case "constructionSite", "resource", "tombstone", "ruin":
		return 2
	case "creep", "powerCreep":
		return 4
	default:
		return 3
	}
}

// NPCColor marks an NPC script, such as the Source Keepers' or the Invaders', where a player
// would show its own colour: a steel blue-grey that no player has.
var NPCColor = geom.Hex(0x78909c)

// UserColor is the colour a player is drawn in, by user ID.
func UserColor(user string) geom.Color {
	switch user {
	case "2": // Invader
		return geom.Hex(0xef5350)
	case "3": // Source Keeper
		return geom.Hex(0xff7043)
	case "":
		return geom.Hex(0xbdbdbd)
	case "f6d0563cab8ac07": // Hivemind
		return geom.Hex(0x4c78f0)
	case "adcd51f1dcf2c09": // StarterBot (Raider)
		return geom.Hex(0xff5252)
	default:
		palette := []uint32{
			0x4c78f0, // cobalt-periwinkle blue
			0xff5252, // crimson
			0xab47bc, // violet
			0xffb74d, // amber
			0x26a69a, // teal
			0xec407a, // rose
			0x9ccc65, // lime
			0x7e57c2, // indigo
		}
		var h uint32 = 2166136261
		for i := 0; i < len(user); i++ {
			h ^= uint32(user[i])
			h *= 16777619
		}
		return geom.Hex(palette[int(h)%len(palette)])
	}
}

func hexAlpha(rgb uint32, a float32) geom.Color {
	c := geom.Hex(rgb)
	c.A = a
	return c
}

// actionBeams are the actions drawn as beams, with their colours. Inward is set where what the
// action moves comes to the actor: energy harvested, withdrawn or picked up.
var actionBeams = []struct {
	key    string
	col    geom.Color
	inward bool
}{
	{"harvest", geom.Hex(0xffd54f), true},
	{"transfer", geom.Hex(0xffe082), false},
	{"withdraw", geom.Hex(0xffe082), true},
	{"pickup", geom.Hex(0xffe082), true},
	{"upgradeController", geom.Hex(0x4dd0e1), false},
	{"build", geom.Hex(0x81d4fa), false},
	{"repair", geom.Hex(0x81d4fa), false},
	{"attack", geom.Hex(0xef5350), false},
	{"rangedAttack", geom.Hex(0xef5350), false},
	{"heal", geom.Hex(0x66bb6a), false},
	{"rangedHeal", geom.Hex(0x66bb6a), false},
}

// drawActionBeam draws the beams of an actor's actions this tick, from the actor at (sx, sy) to
// each target, with pulses running the way what it moves goes.
func drawActionBeam(cv *paint.Canvas, p *paint.Path, sx, sy, originX, originY, hw, hh, z, cosY, sinY float32, flow float64, offX, offY int, byTile map[int][]screeps.RoomObject, al map[string]any, ink func(string) geom.Color) {
	for _, b := range actionBeams {
		tgt, ok := al[b.key].(map[string]any)
		if !ok {
			continue
		}
		tx, ok1 := tgt["x"].(float64)
		ty, ok2 := tgt["y"].(float64)
		if !ok1 || !ok2 {
			continue
		}
		ix, iy := int(tx), int(ty)
		var targetH float32
		col := b.col
		if ix >= 0 && ix < GridSize && iy >= 0 && iy < GridSize {
			for _, st := range byTile[iy*GridSize+ix] {
				if h, _ := objectBoxMetrics(st.Type, z); h > targetH {
					targetH = h * 0.6
				}
				if dt, _ := st.Raw["depositType"].(string); st.Type == "deposit" && b.key == "harvest" && dt != "" {
					col = ink(dt) // a deposit's harvest runs in its resource's colour
				}
			}
		}

		trx, try := rotateYawF(float32(offX)+float32(tx), float32(offY)+float32(ty), cosY, sinY)
		tcx := originX + (trx-try)*hw
		tcy := originY + (trx+try)*hh - targetH

		p.Reset()
		p.MoveTo(sx, sy)
		p.LineTo(tcx, tcy)

		// Outer soft glow
		glow := col
		glow.A = 0.25
		cv.DrawPath(p, paint.Paint{Stroke: &paint.Stroke{Width: max(float32(1.5), 2.0*z), Color: glow}})

		// Crisp inner core
		core := col
		core.A = 0.90
		cv.DrawPath(p, paint.Paint{Stroke: &paint.Stroke{Width: max(float32(0.75), 0.75*z), Color: core}})

		// Impact spark at target
		sr := max(float32(1.5), 2.2*z)
		drawIsoEllipse(cv, p, tcx, tcy, sr, sr*0.55, core, nil)

		ax, ay, bx, by := sx, sy, tcx, tcy
		if b.inward {
			ax, ay, bx, by = tcx, tcy, sx, sy
		}
		drawBeamPulses(cv, p, ax, ay, bx, by, z, flow, core)
	}
}

// drawBeamPulses puts two pulses on a beam from (x1, y1) to (x2, y2), running toward (x2, y2),
// flow beam lengths along.
func drawBeamPulses(cv *paint.Canvas, p *paint.Path, x1, y1, x2, y2, z float32, flow float64, col geom.Color) {
	r := max(float32(1), 1.1*z)
	for k := range 2 {
		t := float32(math.Mod(flow+float64(k)*0.5, 1))
		drawIsoEllipse(cv, p, x1+(x2-x1)*t, y1+(y2-y1)*t, r, r, col, nil)
	}
}

// advanceFlow moves the beam pulses on by FlowRate for the time since it last did, and returns
// how far they have run.
func (p *Painter) advanceFlow(now time.Time) float64 {
	if !p.flowAt.IsZero() {
		p.flowPhase = math.Mod(p.flowPhase+now.Sub(p.flowAt).Seconds()*float64(p.FlowRate), 1)
	}
	p.flowAt = now
	return p.flowPhase
}

func drawVisualOp(cv *paint.Canvas, p *paint.Path, originX, originY, hw, hh, cosY, sinY, offX, offY float32, v screeps.VisualOp) {
	isoPt := func(gx, gy float32) (float32, float32) {
		rx, ry := rotateYawF(offX+gx, offY+gy, cosY, sinY)
		return originX + (rx-ry)*hw, originY + (rx+ry)*hh
	}
	opac := geom.Clamp32(v.Opac, 0.1, 1.0)
	var fillCol geom.Color
	if hasVisualColor(v.Fill) {
		fillCol = parseHexColor(v.Fill, geom.Hex(0xffffff), opac)
	}
	var strokeCol geom.Color
	if hasVisualColor(v.Col) {
		strokeCol = parseHexColor(v.Col, geom.Hex(0xffffff), opac)
	} else if fillCol.A == 0 {
		strokeCol = parseHexColor("", geom.Hex(0xffffff), opac)
	}

	makeStroke := func(w float32) *paint.Stroke {
		if strokeCol.A <= 0 {
			return nil
		}
		return &paint.Stroke{Width: w, Color: strokeCol}
	}

	switch v.Type {
	case "l": // line
		x1, y1 := isoPt(v.X, v.Y)
		x2, y2 := isoPt(v.X2, v.Y2)
		p.Reset()
		p.MoveTo(x1, y1)
		p.LineTo(x2, y2)
		cv.DrawPath(p, paint.Paint{Stroke: makeStroke(max(float32(1), v.SW*hw))})
	case "c": // circle
		r := v.R
		if r <= 0 {
			r = 0.35
		}
		cx, cy := isoPt(v.X, v.Y)
		drawIsoEllipse(cv, p, cx, cy, r*hw, r*hh, fillCol, makeStroke(max(float32(0.75), v.SW*hw*0.5)))
	case "r": // rect
		x1, y1 := isoPt(v.X, v.Y)
		x2, y2 := isoPt(v.X+v.W, v.Y)
		x3, y3 := isoPt(v.X+v.W, v.Y+v.H)
		x4, y4 := isoPt(v.X, v.Y+v.H)
		p.Reset()
		p.MoveTo(x1, y1)
		p.LineTo(x2, y2)
		p.LineTo(x3, y3)
		p.LineTo(x4, y4)
		p.Close()
		cv.DrawPath(p, paint.Paint{
			Color:  fillCol,
			Stroke: makeStroke(max(float32(0.75), v.SW*hw*0.5)),
		})
	case "p": // poly
		if len(v.Pts) < 2 {
			return
		}
		p.Reset()
		x0, y0 := isoPt(v.Pts[0][0], v.Pts[0][1])
		p.MoveTo(x0, y0)
		for _, pt := range v.Pts[1:] {
			px, py := isoPt(pt[0], pt[1])
			p.LineTo(px, py)
		}
		cv.DrawPath(p, paint.Paint{
			Color:  fillCol,
			Stroke: makeStroke(max(float32(1), v.SW*hw)),
		})
	}
}

func parseHexColor(s string, fallback geom.Color, alpha float32) geom.Color {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		c := fallback
		c.A = alpha
		return c
	}
	val, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		c := fallback
		c.A = alpha
		return c
	}
	c := geom.Hex(uint32(val))
	c.A = alpha
	return c
}

func tintedBase(accent geom.Color) (top, left, right geom.Color) {
	slate := geom.Hex(0x607d8b)
	top = mixColor(slate, accent, 0.28)
	left = darken(top, 0.78)
	right = darken(top, 0.60)
	return top, left, right
}

func mixColor(a, b geom.Color, t float32) geom.Color {
	return geom.Color{
		R: a.R*(1-t) + b.R*t,
		G: a.G*(1-t) + b.G*t,
		B: a.B*(1-t) + b.B*t,
		A: a.A*(1-t) + b.A*t,
	}
}

func darken(c geom.Color, factor float32) geom.Color {
	return geom.Color{
		R: c.R * factor,
		G: c.G * factor,
		B: c.B * factor,
		A: c.A,
	}
}

func (f *renderFrame) isoCorner(frx, fry float32) (float32, float32) {
	return f.originX + (frx-fry)*f.halfW, f.originY + (frx+fry)*f.halfH
}

type sdfDimensions struct{ kind, x, top, bottom float32 }

var sdfModels = map[string]sdfDimensions{
	"spawn":           {1, 1.65, 1.95, 0.85},
	"controller":      {2, 1.65, 2.55, 0.85},
	"source":          {3, 1.50, 1.75, 0.80},
	"mineral":         {4, 1.50, 1.75, 0.80},
	"extension":       {5, 1.30, 1.45, 0.75},
	"tower":           {6, 1.60, 1.90, 0.85},
	"storage":         {7, 1.60, 1.85, 0.85},
	"factory":         {19, 1.60, 2.05, 0.85},
	"container":       {8, 1.25, 1.35, 0.72},
	"creep":           {9, 1.45, 1.72, 0.76},
	"powerCreep":      {24, 1.45, 2.40, 0.76},
	"resource":        {10, 1.10, 1.20, 0.65},
	"constructedWall": {11, 1.35, 1.40, 0.72},
	"tombstone":       {12, 1.30, 1.65, 0.72},
	"ruin":            {12, 1.30, 1.65, 0.72},
	"extractor":       {13, 1.55, 1.95, 0.82},
	"keeperLair":      {1, 1.65, 1.95, 0.85}, // the spawn's model, coloured by the theme
	"link":            {14, 1.32, 1.35, 0.72},
	"terminal":        {15, 1.50, 1.95, 0.80},
	"lab":             {18, 1.40, 1.85, 0.80},
	"invaderCore":     {17, 1.55, 2.05, 0.85},
	"deposit":         {20, 1.55, 2.70, 0.85},
	"powerBank":       {21, 1.60, 2.30, 0.85},
	"powerSpawn":      {22, 1.60, 2.20, 0.85},
	"observer":        {23, 1.45, 2.30, 0.82},
}

// ruinedTowerSDF is the model for a ruin left by a tower, in place of the generic ruin headstone.
var ruinedTowerSDF = sdfDimensions{16, 1.60, 1.90, 0.85}

func inferBodyRole(obj screeps.RoomObject) float32 {
	// Fallback: infer from body parts.
	parts := bodyPartSet(obj)
	hasMelee, hasRanged, hasHeal, hasWork, hasCarry, hasClaim, hasTough := parts["attack"], parts["ranged_attack"], parts["heal"], parts["work"], parts["carry"], parts["claim"], parts["tough"]

	if role, ok := combatRole(hasClaim, hasHeal, hasMelee, hasRanged, hasWork, hasTough, hasCarry); ok {
		return role
	}
	switch {
	case !hasWork && !hasCarry:
		return 4
	case hasCarry && !hasWork:
		return 1
	default:
		return 0
	}
}

func drawFallbackConstructedWall(cv *paint.Canvas, p *paint.Path, cx float32, cy float32, hw float32, hh float32, h float32, sc float32) {
	drawSoftShadow(cv, p, cx, cy, hw*0.88, hh*0.88)
	drawIsoBox(cv, p, cx, cy, hw*sc, hh*sc, h,
		geom.Hex(0x5a6270), geom.Hex(0x404652), geom.Hex(0x2d323b))
}

func drawFallbackSource(cv *paint.Canvas, p *paint.Path, cx float32, cy float32, hw float32, hh float32, z float32, animSec float32, obj screeps.RoomObject) {
	// Soft warm glow + shadow + dark volcanic pedestal + 3 glowing golden crystal spires
	pulse := float32(0.5 + 0.5*math.Sin(float64(animSec)*2.2+float64(obj.X)))
	drawSoftShadow(cv, p, cx, cy, hw*0.85, hh*0.85)
	drawIsoEllipse(cv, p, cx, cy, hw*0.98, hh*0.98, hexAlpha(0xffb300, 0.10+0.06*pulse), nil)
	bTop, bLeft, bRight := tintedBase(geom.Hex(0xffb300))
	drawIsoOctagon(cv, p, cx, cy, hw*0.76, hh*0.76, 2.4*z, bTop, bLeft, bRight)
	drawIsoPyramid(cv, p, cx-hw*0.18, cy-2*z, hw*0.36, hh*0.36, (11.2+0.6*pulse)*z,
		geom.Hex(0xffe082), geom.Hex(0xffb300), geom.Hex(0xe65100))
	drawIsoPyramid(cv, p, cx+hw*0.18, cy-2*z, hw*0.30, hh*0.30, 8.5*z,
		geom.Hex(0xfff59d), geom.Hex(0xfbc02d), geom.Hex(0xf57f17))
	drawIsoPyramid(cv, p, cx+hw*0.02, cy+hh*0.15-2*z, hw*0.24, hh*0.24, 6.5*z,
		geom.Hex(0xffecb3), geom.Hex(0xffca28), geom.Hex(0xef6c00))
}

func drawFallbackMineral(cv *paint.Canvas, p *paint.Path, cx float32, cy float32, hw float32, hh float32, z float32) {
	drawSoftShadow(cv, p, cx, cy, hw*0.78, hh*0.78)
	drawIsoEllipse(cv, p, cx, cy, hw*0.92, hh*0.92, hexAlpha(0x00e5ff, 0.10), nil)
	bTop, bLeft, bRight := tintedBase(geom.Hex(0x00acc1))
	drawIsoOctagon(cv, p, cx, cy, hw*0.72, hh*0.72, 2.4*z, bTop, bLeft, bRight)
	drawIsoPyramid(cv, p, cx-hw*0.06, cy-2*z, hw*0.42, hh*0.42, 12*z,
		geom.Hex(0x80deea), geom.Hex(0x00acc1), geom.Hex(0x006064))
	drawIsoPyramid(cv, p, cx+hw*0.22, cy-1.5*z, hw*0.22, hh*0.22, 6.5*z,
		geom.Hex(0xb2ebf2), geom.Hex(0x26c6da), geom.Hex(0x00838f))
}

func drawFallbackController(cv *paint.Canvas, p *paint.Path, cx float32, cy float32, hw float32, hh float32, z float32, animSec float32, obj screeps.RoomObject) {
	bob := float32(math.Sin(float64(animSec)*2.0)) * 1.1 * z
	drawSoftShadow(cv, p, cx, cy, hw*0.94, hh*0.94)
	top := geom.Hex(0x90a4ae)
	left := geom.Hex(0x607d8b)
	right := geom.Hex(0x455a64)
	core := geom.Hex(0xb0bec5)
	if obj.User != "" {
		uCol := UserColor(obj.User)
		top = mixColor(geom.Hex(0x80cbc4), uCol, 0.55)
		left = darken(top, 0.78)
		right = darken(top, 0.58)
		core = mixColor(top, geom.Hex(0xffffff), 0.45)
		aura := uCol
		aura.A = 0.14
		drawIsoEllipse(cv, p, cx, cy, hw*1.08, hh*1.08, aura, nil)
	}
	bTop, bLeft, bRight := tintedBase(top)
	drawIsoOctagon(cv, p, cx, cy, hw*0.88, hh*0.88, 3.5*z, bTop, bLeft, bRight)
	drawIsoPyramid(cv, p, cx, cy-3.5*z, hw*0.52, hh*0.52, 13.5*z, top, left, right)
	drawIsoPyramid(cv, p, cx, cy-17.5*z+bob, hw*0.24, hh*0.24, 4.5*z, core, darken(core, 0.8), darken(core, 0.6))
}

func drawFallbackSpawn(cv *paint.Canvas, p *paint.Path, cx float32, cy float32, hw float32, hh float32, z float32, animSec float32, obj screeps.RoomObject) {
	uCol := UserColor(obj.User)
	ringCol := mixColor(geom.Hex(0x66bb6a), uCol, 0.50)
	spawning := len(obj.Spawning) > 0
	pulse := float32(0.5 + 0.5*math.Sin(float64(animSec)*5.0))
	if spawning {
		ringCol = mixColor(ringCol, geom.Hex(0x00e676), 0.45+0.25*pulse)
	}
	drawSoftShadow(cv, p, cx, cy, hw*0.96, hh*0.96)
	if spawning {
		glow := ringCol
		glow.A = 0.16 + 0.08*pulse
		drawIsoEllipse(cv, p, cx, cy, hw*1.12, hh*1.12, glow, nil)
	}
	bTop, bLeft, bRight := tintedBase(ringCol)
	drawIsoOctagon(cv, p, cx, cy, hw*0.88, hh*0.88, 4.5*z, bTop, bLeft, bRight)
	drawIsoOctagon(cv, p, cx, cy-4.5*z, hw*0.64, hh*0.64, 2.5*z,
		ringCol, darken(ringCol, 0.78), darken(ringCol, 0.62))
	// Inner dark reactor well + proportional golden energy core
	drawIsoEllipse(cv, p, cx, cy-7.1*z, hw*0.36, hh*0.36, geom.Hex(0x161d22), nil)
	en, capVal := objEnergy(obj)
	if capVal <= 0 {
		capVal = 300
	}
	if en > 0 {
		ratio := geom.Clamp32(float32(en)/float32(capVal), 0.2, 1.0)
		drawIsoEllipse(cv, p, cx, cy-7.2*z, hw*0.30*ratio, hh*0.30*ratio, geom.Hex(0xffe082), nil)
	}
}

func drawFallbackExtension(cv *paint.Canvas, p *paint.Path, cx float32, cy float32, hw float32, hh float32, z float32, obj screeps.RoomObject) {
	en, capVal := objEnergy(obj)
	if capVal <= 0 {
		capVal = 50
	}
	ratio := geom.Clamp32(float32(en)/float32(capVal), 0, 1)
	capCol := mixColor(geom.Hex(0x525742), geom.Hex(0xffee58), ratio)
	drawSoftShadow(cv, p, cx, cy, hw*0.64, hh*0.64)
	if ratio > 0.8 {
		drawIsoEllipse(cv, p, cx, cy, hw*0.74, hh*0.74, hexAlpha(0xffee58, 0.10), nil)
	}
	bTop, bLeft, bRight := tintedBase(capCol)
	drawIsoOctagon(cv, p, cx, cy, hw*0.58, hh*0.58, 2.4*z, bTop, bLeft, bRight)
	drawIsoOctagon(cv, p, cx, cy-2.4*z, hw*(0.24+0.18*ratio), hh*(0.24+0.18*ratio), (1.2+1.0*ratio)*z,
		capCol, darken(capCol, 0.82), darken(capCol, 0.68))
}

func drawFallbackTower(cv *paint.Canvas, p *paint.Path, cx float32, cy float32, hw float32, hh float32, z float32, obj screeps.RoomObject) {
	uCol := UserColor(obj.User)
	turretCol := mixColor(geom.Hex(0xef5350), uCol, 0.35)
	drawSoftShadow(cv, p, cx, cy, hw*0.86, hh*0.86)
	bTop, bLeft, bRight := tintedBase(turretCol)
	drawIsoOctagon(cv, p, cx, cy, hw*0.78, hh*0.78, 4.5*z, bTop, bLeft, bRight)
	drawIsoOctagon(cv, p, cx, cy-4.5*z, hw*0.48, hh*0.48, 6.2*z,
		turretCol, darken(turretCol, 0.82), darken(turretCol, 0.62))
	// Metallic cannon barrel + bright muzzle tip
	p.Reset()
	p.MoveTo(cx, cy-9.5*z)
	p.LineTo(cx+hw*0.62, cy-7.5*z)
	p.LineTo(cx+hw*0.62, cy-5.6*z)
	p.LineTo(cx, cy-7.6*z)
	p.Close()
	cv.DrawPath(p, paint.Paint{Color: geom.Hex(0xcfd8dc)})
	drawIsoEllipse(cv, p, cx+hw*0.62, cy-6.5*z, hw*0.10, hh*0.10, geom.Hex(0xffab40), nil)
}

func drawFallbackStorage(cv *paint.Canvas, p *paint.Path, cx float32, cy float32, hw float32, hh float32, z float32) {
	bTop, bLeft, bRight := tintedBase(geom.Hex(0xab47bc))
	drawSoftShadow(cv, p, cx, cy, hw*0.92, hh*0.92)
	drawIsoBox(cv, p, cx, cy, hw*0.84, hh*0.84, 5*z, bTop, bLeft, bRight)
	drawIsoOctagon(cv, p, cx, cy-5*z, hw*0.60, hh*0.60, 6.5*z,
		geom.Hex(0xab47bc), geom.Hex(0x8e24aa), geom.Hex(0x6a1b9a))
}

func drawFallbackContainer(cv *paint.Canvas, p *paint.Path, cx float32, cy float32, hw float32, hh float32, z float32, h float32, sc float32, obj screeps.RoomObject) {
	drawSoftShadow(cv, p, cx, cy, hw*0.68, hh*0.68)
	drawIsoBox(cv, p, cx, cy, hw*sc, hh*sc, h,
		geom.Hex(0x8d6e63), geom.Hex(0x6d4c41), geom.Hex(0x4e342e))
	en, capVal := objEnergy(obj)
	if capVal <= 0 {
		capVal = 2000
	}
	if en > 0 {
		ratio := geom.Clamp32(float32(en)/float32(capVal), 0.15, 1.0)
		drawDiamond(cv, p, cx, cy-h-0.3*z, hw*sc*0.68*ratio, hh*sc*0.68*ratio, geom.Hex(0xffd54f), geom.Color{})
	}
}

func drawFallbackResource(cv *paint.Canvas, p *paint.Path, cx float32, cy float32, hw float32, hh float32, z float32) {
	drawSoftShadow(cv, p, cx, cy, hw*0.42, hh*0.42)
	drawIsoEllipse(cv, p, cx, cy, hw*0.52, hh*0.52, hexAlpha(0xfff176, 0.16), nil)
	drawIsoPyramid(cv, p, cx, cy, hw*0.36, hh*0.36, 4.5*z,
		geom.Hex(0xfff176), geom.Hex(0xfbc02d), geom.Hex(0xf57f17))
}

func drawFallbackTombstone(cv *paint.Canvas, p *paint.Path, cx float32, cy float32, hw float32, hh float32, h float32, sc float32) {
	drawSoftShadow(cv, p, cx, cy, hw*0.55, hh*0.55)
	drawIsoBox(cv, p, cx, cy, hw*sc, hh*sc, h,
		geom.Hex(0x78909c), geom.Hex(0x546e7a), geom.Hex(0x37474f))
}

func drawFallbackCreep(cv *paint.Canvas, p *paint.Path, cx float32, cy float32, hw float32, hh float32, z float32, h float32, obj screeps.RoomObject) {
	col := UserColor(obj.User)
	bTop, bLeft, bRight := tintedBase(col)
	hasAttack, hasHeal, _, _ := creepRoleFlags(obj)
	en, _ := objEnergy(obj)

	drawSoftShadow(cv, p, cx, cy, hw*0.62, hh*0.62)
	if hasAttack {
		// Crisp tactical combat ring around brawlers/defenders/skirmishers
		drawIsoEllipse(cv, p, cx, cy, hw*0.70, hh*0.70, hexAlpha(0xff5252, 0.12),
			&paint.Stroke{Width: max(float32(0.8), 0.75*z), Color: hexAlpha(0xff8a65, 0.70)})
	} else if hasHeal {
		drawIsoEllipse(cv, p, cx, cy, hw*0.70, hh*0.70, hexAlpha(0x66bb6a, 0.14),
			&paint.Stroke{Width: max(float32(0.8), 0.75*z), Color: hexAlpha(0x66bb6a, 0.75)})
	}
	drawIsoOctagon(cv, p, cx, cy, hw*0.56, hh*0.56, 2.2*z, bTop, bLeft, bRight)
	drawIsoOctagon(cv, p, cx, cy-2.2*z, hw*0.44, hh*0.44, 2.8*z,
		col, darken(col, 0.78), darken(col, 0.62))
	coreCol := mixColor(col, geom.Hex(0xffffff), 0.65)
	if en > 0 {
		coreCol = geom.Hex(0xffe082) // glowing gold core when carrying energy
	}
	drawIsoOctagon(cv, p, cx, cy-5.0*z, hw*0.21, hh*0.21, 1.0*z,
		coreCol, darken(coreCol, 0.85), darken(coreCol, 0.7))

	if obj.HitsMax > 0 && obj.Hits < obj.HitsMax {
		ratio := geom.Clamp32(float32(obj.Hits)/float32(obj.HitsMax), 0, 1)
		barW := hw * 1.1
		barH := max(float32(2), 2.5*z)
		bx := cx - barW/2
		by := cy - hh - (h + 5*z)
		hpCol := geom.Hex(0x66bb6a)
		if ratio < 0.35 {
			hpCol = geom.Hex(0xef5350)
		} else if ratio < 0.70 {
			hpCol = geom.Hex(0xffb74d)
		}
		cv.DrawRect(geom.Rect{X: bx, Y: by, W: barW, H: barH}, paint.Paint{Color: geom.Hex(0x1a2228)})
		cv.DrawRect(geom.Rect{X: bx, Y: by, W: barW * ratio, H: barH}, paint.Paint{Color: hpCol})
	}
}

func drawFallbackObject(cv *paint.Canvas, p *paint.Path, cx, cy, hw, hh, z, animSec float32, obj screeps.RoomObject) {
	h, sc := objectBoxMetrics(obj.Type, z)
	switch obj.Type {
	case "constructedWall":
		drawFallbackConstructedWall(cv, p, cx, cy, hw, hh, h, sc)
	case "source":
		drawFallbackSource(cv, p, cx, cy, hw, hh, z, animSec, obj)
	case "mineral":
		drawFallbackMineral(cv, p, cx, cy, hw, hh, z)
	case "controller":
		drawFallbackController(cv, p, cx, cy, hw, hh, z, animSec, obj)
	case "spawn":
		drawFallbackSpawn(cv, p, cx, cy, hw, hh, z, animSec, obj)
	case "invaderCore":
		drawSoftShadow(cv, p, cx, cy, hw*0.85, hh*0.85)
		drawIsoBox(cv, p, cx, cy, hw*sc, hh*sc, h,
			geom.Hex(0xef5350), geom.Hex(0x37474f), geom.Hex(0x263238))
	case "extension":
		drawFallbackExtension(cv, p, cx, cy, hw, hh, z, obj)
	case "tower":
		drawFallbackTower(cv, p, cx, cy, hw, hh, z, obj)
	case "storage", "terminal", "factory":
		drawFallbackStorage(cv, p, cx, cy, hw, hh, z)
	case "container":
		drawFallbackContainer(cv, p, cx, cy, hw, hh, z, h, sc, obj)
	case "resource":
		drawFallbackResource(cv, p, cx, cy, hw, hh, z)
	case "tombstone", "ruin":
		drawFallbackTombstone(cv, p, cx, cy, hw, hh, h, sc)
	case "creep", "powerCreep":
		drawFallbackCreep(cv, p, cx, cy, hw, hh, z, h, obj)

	default:
		drawSoftShadow(cv, p, cx, cy, hw*0.70, hh*0.70)
		drawIsoBox(cv, p, cx, cy, hw*sc, hh*sc, h,
			geom.Hex(0xb0bec5), geom.Hex(0x78909c), geom.Hex(0x546e7a))
	}
}

// objectShaderFlags is the model's flags: a spawn spawning, an invader core deploying, a creep's
// role, a lab's fill, a factory's or deposit's cooldown left, a power bank's decay left, a power
// spawn's power, and an observer observing.
func objectShaderFlags(obj screeps.RoomObject) float32 {
	switch obj.Type {
	case "spawn":
		if len(obj.Spawning) > 0 {
			return 4
		}
	case "invaderCore":
		if dt, ok := obj.Raw["deployTime"].(float64); ok && dt > 0 {
			return 1
		}
	case "creep", "powerCreep":
		return creepRoleFlag(obj)
	case "lab":
		return labFill(obj)
	case "factory", "deposit":
		return cooldownLeft(obj)
	case "powerBank", "powerSpawn", "observer":
		return powerFlags(obj)
	case "mineral":
		if _, full := mineralOf(obj); full {
			return 1
		}
	}
	return 0
}

func drawObjectShader(cv *paint.Canvas, cx, cy, hw, hh, z, cosY, sinY float32, animDur time.Duration, obj screeps.RoomObject, showHP bool, ink func(string) geom.Color) bool {
	// Render true 3D raymarched SDF models on the GPU when available.
	if kind, pX, pTop, pBot, ok := sdfObjectKind(obj); ok {
		if !ModelsReady() {
			return true // the loading notice covers the world until the models are compiled
		}
		flags := objectShaderFlags(obj)
		if shader := shaders.Objects(kind, flags); shader != nil {
			factionCol := objectFactionColor(obj, ink)

			en, capVal := objEnergy(obj)
			var enRatio float32
			if capVal > 0 {
				enRatio = geom.Clamp32(float32(en)/float32(capVal), 0, 1)
			} else if en > 0 {
				enRatio = 1
			}

			if obj.Type == "powerBank" && obj.HitsMax > 0 {
				enRatio = geom.Clamp32(float32(obj.Hits)/float32(obj.HitsMax), 0, 1)
			}

			rx := hw * pX
			rTop := hw * pTop
			rBot := hw * pBot
			rect := geom.Rect{
				X: cx - rx,
				Y: cy - rTop,
				W: rx * 2,
				H: rTop + rBot,
			}
			cv.DrawShader(rect, paint.ShaderCall{
				Shader: shader,
				Time:   animDur,
				Params: paint.ShaderParams{
					kind, cosY, sinY, enRatio,
					factionCol.R, factionCol.G, factionCol.B, flags,
					rx, rTop, hw, 0,
				},
			})

			// Crisp HP bar above damaged creeps
			drawDamagedCreepHealth(showHP, obj, z, hw, cx, cy, hh, cv)
			return true
		}
	}
	return false
}

func hasVisualColor(color string) bool {
	return color != "" && !strings.EqualFold(color, "transparent") && !strings.EqualFold(color, "none")
}

type roomGridIndex map[[2]int]*worldRoom

func (byGrid roomGridIndex) lookupTile(wx, wy int) (*worldRoom, int, int, bool) {
	rx, ry := wx/GridSize, wy/GridSize
	if wx < 0 {
		rx = (wx+1)/GridSize - 1
	}
	if wy < 0 {
		ry = (wy+1)/GridSize - 1
	}
	r := byGrid[[2]int{rx, ry}]
	if r == nil {
		return nil, 0, 0, false
	}
	lx, ly := wx-r.offX, wy-r.offY
	if lx < 0 || lx >= GridSize || ly < 0 || ly >= GridSize {
		return nil, 0, 0, false
	}
	return r, lx, ly, true
}

func drawWallFaces(dst *paint.Canvas, faces *[5]paint.Path, visible [5]bool, center bool) {
	for i, col := range [...]geom.Color{geom.Hex(0x2b303a), geom.Hex(0x21252d), geom.Hex(0x3a404d), geom.Hex(0x434a59), geom.Hex(0x4d5566)} {
		if !visible[i] {
			continue
		}
		if !center {
			col = darken(col, .8)
		}
		dst.DrawPath(&faces[i], paint.Paint{Color: col})
	}
}

func bodyPartSet(obj screeps.RoomObject) map[string]bool {
	parts := map[string]bool{}
	body, _ := obj.Raw["body"].([]any)
	for _, raw := range body {
		m, _ := raw.(map[string]any)
		if k, ok := m["type"].(string); ok {
			parts[k] = true
		}
	}
	return parts
}

func combatRole(claim, heal, melee, ranged, work, tough, carry bool) (float32, bool) {
	switch {
	case claim:
		return 9, true
	case heal && !melee && !ranged:
		return 7, true
	case ranged && !melee:
		return 8, true
	case work && tough && !carry && !melee:
		return 6, true
	case melee || ranged || heal:
		return 5, true
	}
	return 0, false
}

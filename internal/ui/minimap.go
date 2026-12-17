package ui

import (
	"math"
	"slices"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
)

type minimapPainter struct {
	style                         *viewerStyle
	world                         *engine.World
	center, hovered, primaryOwner string
	// alerts marks rooms with recent fighting (combatAlert) or a raid (raidAlert).
	alerts map[string]roomAlert
	// bookmarks are the bookmarked rooms, each starred in its top-left corner;
	// the room in view gets an outline star when it is not one of them.
	bookmarks []string
	// shipments are the terminal transfers the Shipments layer shows.
	shipments []shipment
}

// roomAlert is how urgently the minimap marks a room: a raid aimed at it or creeps entering
// it uninvited, or fighting that killed creeps or destroyed structures there.
type roomAlert int

const (
	noAlert roomAlert = iota
	raidAlert
	combatAlert
)

// alertWindow is how many ticks an event keeps its room marked.
const alertWindow = 100

// roomAlerts marks the rooms with combat, danger or raid events in the last alertWindow
// ticks, and the rooms a bot's raid is under way against.
func roomAlerts(events []engine.WorldEvent, now int64, raidTargets []string) map[string]roomAlert {
	alerts := map[string]roomAlert{}
	raise := func(room string, a roomAlert) {
		if room != "" && a > alerts[room] {
			alerts[room] = a
		}
	}
	for _, ev := range events {
		if now-ev.Tick > alertWindow {
			continue
		}
		switch ev.Kind {
		case "combat", "danger":
			raise(ev.Room, combatAlert)
		case "raid":
			raise(ev.Room, raidAlert)
		}
	}
	for _, r := range raidTargets {
		raise(r, raidAlert)
	}
	return alerts
}

func mmFill(col geom.Color) paint.Paint {
	return paint.Paint{Color: col}
}

func mmStroke(w float32, col geom.Color) paint.Paint {
	return paint.Paint{Stroke: &paint.Stroke{Width: w, Color: col}}
}

func (p *minimapPainter) Paint(c *paint.Canvas, sz geom.Size) {
	sty := p.style
	if sz.W <= 0 || sz.H <= 0 {
		return
	}
	const gridN = 5
	cellW := sz.W / gridN
	cellH := sz.H / gridN

	// Deep tactical radar backdrop.
	c.DrawRect(geom.Rect{W: sz.W, H: sz.H}, mmFill(sty.Map.Background))

	w := p.world

	if w != nil {
		w.RLock()
	}

	p.drawSector(c, cellW, cellH)

	if w != nil {
		w.RUnlock()
	}

	// Faint tactical radar gridlines (room boundaries + subtle 2x sub-lines).
	subGrid := mmFill(sty.Map.SubGrid)
	roomGrid := mmFill(sty.Map.RoomGrid)
	for i := 1; i < gridN*2; i++ {
		pt := subGrid
		if i%2 == 0 {
			pt = roomGrid
		}
		x := float32(i) * (cellW / 2)
		y := float32(i) * (cellH / 2)
		c.DrawRect(geom.Rect{X: x, Y: 0, W: 1, H: sz.H}, pt)
		c.DrawRect(geom.Rect{X: 0, Y: y, W: sz.W, H: 1}, pt)
	}

	// Glowing cyan viewport reticle centered on the active room (dx=0, dy=0), matching SB-1.jpg.
	cx := 2 * cellW
	cy := 2 * cellH
	c.DrawRect(geom.Rect{X: cx, Y: cy, W: cellW, H: cellH}, mmFill(sty.Map.CenterWash))
	c.DrawRect(geom.Rect{X: cx + 1, Y: cy + 1, W: cellW - 2, H: cellH - 2}, mmStroke(1.5, sty.Status.Accent))

	// Bright cyan corner brackets & edge crosshair ticks on active room reticle.
	tickCol := mmFill(sty.Map.CenterTick)
	const brk = float32(7)
	const thk = float32(2)
	// Top-left bracket
	c.DrawRect(geom.Rect{X: cx, Y: cy, W: brk, H: thk}, tickCol)
	c.DrawRect(geom.Rect{X: cx, Y: cy, W: thk, H: brk}, tickCol)
	// Top-right bracket
	c.DrawRect(geom.Rect{X: cx + cellW - brk, Y: cy, W: brk, H: thk}, tickCol)
	c.DrawRect(geom.Rect{X: cx + cellW - thk, Y: cy, W: thk, H: brk}, tickCol)
	// Bottom-left bracket
	c.DrawRect(geom.Rect{X: cx, Y: cy + cellH - thk, W: brk, H: thk}, tickCol)
	c.DrawRect(geom.Rect{X: cx, Y: cy + cellH - brk, W: thk, H: brk}, tickCol)
	// Bottom-right bracket
	c.DrawRect(geom.Rect{X: cx + cellW - brk, Y: cy + cellH - thk, W: brk, H: thk}, tickCol)
	c.DrawRect(geom.Rect{X: cx + cellW - thk, Y: cy + cellH - brk, W: thk, H: brk}, tickCol)
	// 4 outer edge crosshair ticks
	c.DrawRect(geom.Rect{X: cx + cellW/2 - 1, Y: cy - 4, W: 2, H: 4}, tickCol)
	c.DrawRect(geom.Rect{X: cx + cellW/2 - 1, Y: cy + cellH, W: 2, H: 4}, tickCol)
	c.DrawRect(geom.Rect{X: cx - 4, Y: cy + cellH/2 - 1, W: 4, H: 2}, tickCol)
	c.DrawRect(geom.Rect{X: cx + cellW, Y: cy + cellH/2 - 1, W: 4, H: 2}, tickCol)
	p.drawShipments(c, sz)
}

func drawRadarTerrain(subN int, step int, rm *engine.Room, sty *viewerStyle, c *paint.Canvas, ox float32, subW float32, oy float32, subH float32) {
	for sy := range subN {
		for sx := range subN {
			walls, swamps := 0, 0
			for ty := sy * step; ty < (sy+1)*step; ty++ {
				base := ty * iso.GridSize
				for tx := sx * step; tx < (sx+1)*step; tx++ {
					t := rm.Terrain[base+tx]
					if t&engine.TerrainMaskWall != 0 {
						walls++
					} else if t&engine.TerrainMaskSwamp != 0 {
						swamps++
					}
				}
			}
			// Low-brightness terrain palette so buildings (medium) and units (high) pop clearly.
			var tileCol geom.Color
			switch {
			case walls >= (step*step)/2:
				tileCol = sty.Map.Wall // very dark wall mass
			case swamps >= 5:
				tileCol = sty.Map.SwampDense // muted dark emerald swamp
			case swamps > 0:
				tileCol = sty.Map.Swamp
			default:
				tileCol = sty.Map.Plain // dark walkable plain
			}
			c.DrawRect(geom.Rect{
				X: ox + float32(sx)*subW,
				Y: oy + float32(sy)*subH,
				W: subW + 0.4,
				H: subH + 0.4,
			}, mmFill(tileCol))
		}
	}
}

func drawStructureBlips(rm *engine.Room, ox float32, cellW float32, oy float32, cellH float32, sty *viewerStyle, w *engine.World, primaryOwner string, c *paint.Canvas) {
	for _, e := range rm.Entities {
		blipCol, bsz, ok := structureBlip(e, sty, w, primaryOwner)
		if !ok {
			continue
		}
		px := ox + (float32(e.X)+0.5)/iso.GridSize*cellW
		py := oy + (float32(e.Y)+0.5)/iso.GridSize*cellH
		c.DrawRect(geom.Rect{X: px - bsz/2, Y: py - bsz/2, W: bsz, H: bsz}, mmFill(blipCol))
	}
}

// structureBlip is how the minimap marks e, when it is a structure, source or deposit: its
// colour and its size in pixels.
func structureBlip(e *engine.Entity, sty *viewerStyle, w *engine.World, primaryOwner string) (geom.Color, float32, bool) {
	switch e.Type {
	case engine.TypeSource:
		return sty.Map.Source, 2.0, true // muted gold
	case engine.TypeDeposit:
		return sty.Map.Deposit, 2.6, true
	case engine.StructurePowerBank:
		return sty.Map.PowerBank, 3.0, true
	case engine.StructureSpawn, engine.StructureController:
		switch {
		case e.User == "":
			return sty.Map.NeutralBuilding, 3.2, true
		case w.Users[e.User] == primaryOwner:
			return sty.Map.HomeBuilding, 3.2, true // medium-bright blue
		default:
			return sty.Map.RivalBuilding, 3.2, true // medium-bright purple
		}
	case engine.StructureTower, engine.StructureExtension, engine.StructureStorage,
		engine.StructureContainer, engine.StructureLink, engine.StructureExtractor, engine.StructureKeeperLair, engine.StructureTerminal, engine.StructureLab, engine.StructureFactory,
		engine.StructurePowerSpawn, engine.StructureObserver:
		switch {
		case w.Users[e.User] == primaryOwner:
			return sty.Map.HomeStructure, 2.2, true
		case e.User != "":
			return sty.Map.RivalStructure, 2.2, true
		default:
			return sty.Map.NeutralStructure, 2.2, true
		}
	}
	return geom.Color{}, 0, false
}

func drawCreepBlips(rm *engine.Room, ox float32, cellW float32, oy float32, cellH float32, w *engine.World, primaryOwner string, sty *viewerStyle, c *paint.Canvas) {
	for _, e := range rm.Entities {
		if e.Type != engine.TypeCreep {
			continue
		}
		px := ox + (float32(e.X)+0.5)/iso.GridSize*cellW
		py := oy + (float32(e.Y)+0.5)/iso.GridSize*cellH
		var unitCol geom.Color
		if w.Users[e.User] == primaryOwner {
			unitCol = sty.Map.HomeUnit // high-brightness neon green/cyan
		} else {
			unitCol = sty.Map.RivalUnit // high-brightness crimson/coral
		}
		c.DrawRect(geom.Rect{X: px - 1.5, Y: py - 1.5, W: 3.0, H: 3.0}, mmFill(unitCol))
	}
}

func (s *worldPaneState) sidebarMinimap() core.Widget {
	m := sectorMinimap{width: 266, height: 216, repaint: &s.signal, onSelect: func(room string) { s.switchRoom(room) }, onHover: func(room string) {
		if room != s.hoverMinimapRoom {
			s.SetState(func() { s.hoverMinimapRoom = room })
		}
	}}
	m.sector.center, m.sector.hovered = s.snap.Room, s.hoverMinimapRoom
	if list := s.Widget().bookmarks; list != nil {
		m.sector.bookmarks = *list
	}
	if runner := s.session.localRunner; runner != nil {
		m.sector.world = runner.World()
		summaries := runner.BotSummaries()
		if len(summaries) > 0 {
			m.sector.primaryOwner = summaries[0].Username
		}
		var raids []string
		for _, b := range summaries {
			if b.RaidActive {
				raids = append(raids, b.RaidTarget)
			}
		}
		m.sector.alerts = roomAlerts(runner.World().RecentEvents(0), s.snap.GameTime, raids)
		if s.layers.shipments {
			m.sector.shipments = sectorShipments(runner.World().TransactionsSince(s.snap.GameTime-shipmentWindow), s.snap.Room)
		}
	}
	return m
}

type sectorMinimap struct {
	core.StatelessBase
	sector            minimapPainter
	width, height     float32
	repaint           *layout.RepaintSignal
	onHover, onSelect func(string)
}

func (m sectorMinimap) Build(ctx core.BuildContext) core.Widget {
	sty := styleOf(basic.ThemeOf(ctx))
	m.sector.style = sty
	mmW, mmH := m.width, m.height

	roomAt := m.roomAt

	return basic.Container{
		Color:  sty.Map.Background,
		Radius: 7,
		Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.SizedBox{
			Width:  mmW,
			Height: mmH,
			Child: interact.MouseRegion{
				OnHover: func(pos geom.Offset) {
					if m.onHover != nil {
						m.onHover(roomAt(pos))
					}
				},
				OnExit: func() {
					if m.onHover != nil {
						m.onHover("")
					}
				},
				Child: interact.Listener{
					OnPointer: func(e *core.PointerEvent) {
						if e.Kind == core.PointerDown {
							if target := roomAt(e.Pos); target != "" && target != m.sector.center && m.onSelect != nil {
								m.onSelect(target)
							}
						}
					},
					Child: basic.Stack{Children: append([]core.Widget{basic.SizedBox{Width: mmW, Height: mmH, Child: control.CustomPaint{
						Painter: &m.sector,
						Repaint: m.repaint,
					}}}, shipmentLabels(basic.ThemeOf(ctx), m.sector.shipments, geom.Size{W: mmW, H: mmH}, 0)...)},
				},
			},
		},
	}
}

// roomAt is the room under pos on the minimap, or "" off it or outside the world.
func (m sectorMinimap) roomAt(pos geom.Offset) string {
	if pos.X < 0 || pos.Y < 0 || pos.X >= m.width || pos.Y >= m.height {
		return ""
	}
	dx := int(pos.X/(m.width/5)) - 2
	dy := int(pos.Y/(m.height/5)) - 2
	if rName, ok := engine.AdjacentRoomName(m.sector.center, dx, dy); ok && m.sector.inWorld(rName) {
		return rName
	}
	return ""
}

func (p *minimapPainter) drawSector(c *paint.Canvas, cellW, cellH float32) {
	w, sty, primaryOwner := p.world, p.style, p.primaryOwner
	// Render terrain + territory + entity blips for each room in the 5x5 sector.
	const subN = 10 // 10x10 downsampled terrain blocks per 50x50 room
	subW := cellW / subN
	subH := cellH / subN
	step := iso.GridSize / subN

	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			col := dx + 2
			row := dy + 2
			ox := float32(col) * cellW
			oy := float32(row) * cellH

			rName, ok := engine.AdjacentRoomName(p.center, dx, dy)
			if !ok {
				continue
			}
			if !p.inWorld(rName) {
				c.DrawRect(geom.Rect{X: ox, Y: oy, W: cellW, H: cellH}, mmFill(sty.Map.Void))
				continue
			}

			var rm *engine.Room
			if w != nil {
				rm = w.Rooms[rName]
			}
			if rm != nil && len(rm.Terrain) >= iso.GridSize*iso.GridSize {
				// Downsample 50x50 terrain into 10x10 glowing emerald/slate radar cells.
				drawRadarTerrain(subN, step, rm, sty, c, ox, subW, oy, subH)

				// Subtle territory wash for owned rooms.
				if ctrl := rm.FindController(); ctrl != nil && ctrl.User != "" {
					ownerName := w.Users[ctrl.User]
					wash := sty.Map.RivalWash // rival purple
					if ownerName == primaryOwner {
						wash = sty.Map.HomeWash // friendly cyan
					}
					c.DrawRect(geom.Rect{X: ox, Y: oy, W: cellW, H: cellH}, mmFill(wash))
				}

				// Pass 1: Medium-brightness buildings & muted sources.
				drawStructureBlips(rm, ox, cellW, oy, cellH, sty, w, primaryOwner, c)

				// Pass 2: High-brightness units (creeps) drawn on top so they pop immediately.
				drawCreepBlips(rm, ox, cellW, oy, cellH, w, primaryOwner, sty, c)
			}

			if a := p.alerts[rName]; a != noAlert {
				drawRoomAlert(c, sty, a, ox, oy, cellW, cellH)
			}
			p.drawBookmark(c, rName, ox, oy)
			p.drawWorldEdge(c, rName, ox, oy, cellW, cellH)

			// Hover highlight cell.
			if rName != "" && rName == p.hovered {
				c.DrawRect(geom.Rect{X: ox + 0.5, Y: oy + 0.5, W: cellW - 1, H: cellH - 1},
					mmStroke(1, sty.Map.Hover))
			}
		}
	}
}

// inWorld reports whether room is inside the world's bounds; with no world, or no bounds, every
// room is.
func (p *minimapPainter) inWorld(room string) bool {
	return p.world == nil || p.world.InBounds(room)
}

// drawWorldEdge marks each side of room's cell at (ox, oy) that faces out of the world.
func (p *minimapPainter) drawWorldEdge(c *paint.Canvas, room string, ox, oy, cellW, cellH float32) {
	const thk = float32(2)
	edge := mmFill(p.style.Map.WorldEdge)
	for _, side := range []struct {
		dx, dy int
		r      geom.Rect
	}{
		{0, -1, geom.Rect{X: ox, Y: oy, W: cellW, H: thk}},
		{0, 1, geom.Rect{X: ox, Y: oy + cellH - thk, W: cellW, H: thk}},
		{-1, 0, geom.Rect{X: ox, Y: oy, W: thk, H: cellH}},
		{1, 0, geom.Rect{X: ox + cellW - thk, Y: oy, W: thk, H: cellH}},
	} {
		if rn, ok := engine.AdjacentRoomName(room, side.dx, side.dy); ok && !p.inWorld(rn) {
			c.DrawRect(side.r, edge)
		}
	}
}

// bookmarkStarRadius is the outer radius of the star in a bookmarked room's
// top-left corner.
const bookmarkStarRadius = 6

// drawBookmark stars the room cell at (ox, oy) if room is bookmarked, or
// outlines a star there if it is the room in view and is not.
func (p *minimapPainter) drawBookmark(c *paint.Canvas, room string, ox, oy float32) {
	switch {
	case p.bookmarks == nil:
	case slices.Contains(p.bookmarks, room):
		drawBookmarkStar(c, mmFill(p.style.Status.Warning), ox, oy)
	case room == p.center:
		drawBookmarkStar(c, mmStroke(1, p.style.Text.Primary), ox, oy)
	}
}

// drawBookmarkStar draws the bookmark star in the top-left corner of the room
// cell at (ox, oy): filled for a bookmark, outlined for the room in view.
func drawBookmarkStar(c *paint.Canvas, pt paint.Paint, ox, oy float32) {
	cx, cy := ox+2+bookmarkStarRadius, oy+2+bookmarkStarRadius
	var star paint.Path
	for k := range 10 {
		r := float32(bookmarkStarRadius)
		if k%2 == 1 {
			r *= 0.42
		}
		a := float64(k)*math.Pi/5 - math.Pi/2
		x, y := cx+r*float32(math.Cos(a)), cy+r*float32(math.Sin(a))
		if k == 0 {
			star.MoveTo(x, y)
		} else {
			star.LineTo(x, y)
		}
	}
	star.Close()
	c.DrawPath(&star, pt)
}

// drawRoomAlert outlines an alerted room and puts a flag in its top-right corner: red for
// fighting, the raid colour for a raid.
func drawRoomAlert(c *paint.Canvas, sty *viewerStyle, a roomAlert, ox, oy, cellW, cellH float32) {
	col := sty.Status.Raid
	if a == combatAlert {
		col = sty.Status.Danger
	}
	c.DrawRect(geom.Rect{X: ox + 1, Y: oy + 1, W: cellW - 2, H: cellH - 2}, mmStroke(2, col))
	var flag paint.Path
	flag.MoveTo(ox+cellW-12, oy+1)
	flag.LineTo(ox+cellW-1, oy+1)
	flag.LineTo(ox+cellW-1, oy+12)
	flag.Close()
	c.DrawPath(&flag, mmFill(col))
}

package engine

import (
	"errors"
	"fmt"
	"sort"
)

// TemplateStructure is one structure of a stronghold template, offset from the core.
type TemplateStructure struct {
	Type     string
	DX, DY   int
	Level    int    // the core's
	Behavior string // the core's strongholdBehavior
}

// StrongholdTemplate is a stronghold layout (common/lib/strongholds.js templates).
type StrongholdTemplate struct {
	RewardLevel int
	Structures  []TemplateStructure
}

const (
	// StrongholdDeployTime is how long a new stronghold waits before it deploys.
	StrongholdDeployTime = 5000
	// StrongholdGenInterval is how often sectors without a core get one. The reference cron
	// runs genStrongholds every five minutes of wall time; this engine counts ticks.
	StrongholdGenInterval = 300
)

// strongholdTemplatePool are the templates genStrongholds picks from. bunker4 and bunker5
// field boosted defenders, which this engine cannot apply yet, so they are left out.
var strongholdTemplatePool = []string{"bunker1", "bunker2", "bunker3"}

// strongholdDepositTypes are _.keys(coreRewards), in the reference's order.
var strongholdDepositTypes = []string{ResourceSilicon, ResourceMetal, ResourceBiomass, ResourceMist}

// strongholdRandom is the stronghold code's Math.random: the nth draw for key at this tick.
type strongholdRandom struct {
	key  string
	tick int64
	n    int
}

func (r *strongholdRandom) next() float64 {
	r.n++
	return mineralRandom("strongholds:"+r.key, r.tick, r.n)
}

// sample is _.sample's index into a list of n.
func (r *strongholdRandom) sample(n int) int {
	return min(int(r.next()*float64(n)), n-1)
}

// SetStrongholds turns stronghold generation on or off for this world.
func (w *World) SetStrongholds(on bool) {
	w.mu.Lock()
	w.Strongholds = on
	w.mu.Unlock()
}

// sectorOf is the sector a room belongs to: its coordinates with the last digit dropped.
func sectorOf(wx, wy int) [2]int {
	f := func(c int) int {
		if c < 0 {
			return -1 - (-c-1)/10
		}
		return c / 10
	}
	return [2]int{f(wx), f(wy)}
}

// genStrongholdsLocked is genStrongholds (backend/lib/strongholds.js): every
// StrongholdGenInterval ticks, each sector holding neither an invader core nor a core's ruin
// gets a stronghold in one of its keeper rooms. The reference looks only at sectors whose
// centre room exists; here a sector is any that holds a room of the world. w.mu is held for
// writing.
func (w *World) genStrongholdsLocked() {
	if !w.Strongholds || w.GameTime%StrongholdGenInterval != 0 {
		return
	}
	names := make([]string, 0, len(w.Rooms))
	for name := range w.Rooms {
		names = append(names, name)
	}
	sort.Strings(names)
	sectors := map[[2]int][]string{}
	var order [][2]int
	taken := map[[2]int]bool{}
	for _, name := range names {
		wx, wy, ok := ParseRoomCoords(name)
		if !ok {
			continue
		}
		s := sectorOf(wx, wy)
		if _, seen := sectors[s]; !seen {
			order = append(order, s)
		}
		sectors[s] = append(sectors[s], name)
		for _, e := range w.Rooms[name].Entities {
			if e.Type == StructureInvaderCore || (e.Type == TypeRuin && e.Ruin != nil && e.Ruin.Type == StructureInvaderCore) {
				taken[s] = true
			}
		}
	}
	for _, s := range order {
		if !taken[s] {
			w.selectStrongholdRoom(sectors[s])
		}
	}
}

// selectStrongholdRoom is selectRoom: a keeper room of the sector (not its centre) that no
// one owns, reserves or brings a CLAIM creep into gets a stronghold.
func (w *World) selectStrongholdRoom(rooms []string) {
	var possible []string
	for _, name := range rooms {
		wx, wy, _ := ParseRoomCoords(name)
		if !isSectorCenter(wx, wy) || isSectorVeryCenter(wx, wy) {
			continue
		}
		room := w.Rooms[name]
		if ctrl := room.FindController(); ctrl != nil {
			if ctrl.User != "" || ctrl.ReservationUser != "" || roomHasClaimCreep(room) {
				continue
			}
		}
		possible = append(possible, name)
	}
	if len(possible) == 0 {
		return
	}
	rnd := &strongholdRandom{key: possible[0], tick: w.GameTime}
	room := w.Rooms[possible[rnd.sample(len(possible))]]
	_ = w.spawnStronghold(room, "", StrongholdDeployTime, rnd)
}

func roomHasClaimCreep(room *Room) bool {
	for _, e := range room.Entities {
		if e.Type == TypeCreep && hasPart(e, PartClaim) {
			return true
		}
	}
	return false
}

// SpawnStronghold places a stronghold in roomName that deploys deployDelay ticks from now,
// from the named template or, if template is "", from any of them that fits.
func (w *World) SpawnStronghold(roomName, template string, deployDelay int64) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	room := w.Rooms[roomName]
	if room == nil {
		return errors.New("invalid room")
	}
	if template != "" {
		if _, ok := strongholdTemplates[template]; !ok {
			return errors.New("invalid template")
		}
	}
	return w.spawnStronghold(room, template, deployDelay, &strongholdRandom{key: roomName, tick: w.GameTime})
}

// spawnStronghold is spawnStronghold: it picks a template and a spot where every tile of it is
// free of walls, ramparts and obstacles, and places the core and public 1-hit ramparts, which
// stay until the stronghold deploys (deployStronghold builds the rest). The core is
// invulnerable until then. A controller in the room is taken over.
func (w *World) spawnStronghold(room *Room, template string, deployDelay int64, rnd *strongholdRandom) error {
	ctrl := room.FindController()
	if ctrl != nil && (ctrl.User != "" || (ctrl.ReservationUser != "" && ctrl.ReservationUser != InvaderUserID)) {
		return errors.New("room occupied")
	}
	names := strongholdTemplatePool
	if template != "" {
		names = []string{template}
	}
	found, spots := findStrongholdSpots(room, names)
	if len(found) == 0 {
		return errors.New("no spots")
	}
	name := found[rnd.sample(len(found))]
	spot := spots[name][rnd.sample(len(spots[name]))]
	deposit := strongholdDepositTypes[rnd.sample(len(strongholdDepositTypes))]

	deployTime := w.GameTime + deployDelay
	id := fmt.Sprintf("%s_%d", room.Name, w.GameTime)
	shield := []Effect{{Effect: EffectInvulnerability, EndTime: deployTime, Duration: StrongholdDeployTime}}
	w.placeStrongholdShell(room, id, name, deposit, spot, deployTime, shield)
	if ctrl != nil {
		ctrl.User, ctrl.Level, ctrl.Progress, ctrl.DowngradeTime = InvaderUserID, 8, 0, deployTime
		ctrl.Effects = cloneEffects(shield)
	}
	return nil
}

func findStrongholdSpots(room *Room, names []string) ([]string, map[string][][2]int) {
	blocked := map[[2]int]bool{}
	for _, e := range room.Entities {
		if e.Type == StructureRampart || obstacleTypes[e.Type] {
			blocked[[2]int{e.X, e.Y}] = true
		}
	}
	spots := map[string][][2]int{}
	var found []string // _.keys(spots): in the order each template first fit
	for x := 4; x < 45; x++ {
		for y := 4; y < 45; y++ {
			for _, name := range names {
				if !templateFits(room, strongholdTemplates[name], x, y, blocked) {
					continue
				}
				if spots[name] == nil {
					found = append(found, name)
				}
				spots[name] = append(spots[name], [2]int{x, y})
			}
		}
	}
	return found, spots
}

func (w *World) placeStrongholdShell(room *Room, id, name, deposit string, spot [2]int, deployTime int64, shield []Effect) {
	for _, s := range strongholdTemplates[name].Structures {
		x, y := spot[0]+s.DX, spot[1]+s.DY
		switch s.Type {
		case StructureInvaderCore:
			eid := w.nextEntityID("core")
			room.Entities[eid] = &Entity{
				ID: eid, Type: StructureInvaderCore, Room: room.Name, X: x, Y: y, User: InvaderUserID,
				Level: s.Level, Hits: InvaderCoreHits, HitsMax: InvaderCoreHits, Store: map[string]int{},
				StrongholdID: id, Effects: cloneEffects(shield),
				Core: &CoreInfo{
					TemplateName: name, DepositType: deposit, Behavior: s.Behavior,
					DeployTime: deployTime, NextExpandTime: deployTime + InvaderCoreExpandTime[s.Level],
				},
			}
		case StructureRampart:
			eid := w.nextEntityID("rampart")
			room.Entities[eid] = &Entity{
				ID: eid, Type: StructureRampart, Room: room.Name, X: x, Y: y, User: InvaderUserID,
				Hits: 1, HitsMax: 1, IsPublic: true, StrongholdID: id, NextDecayTime: deployTime,
			}
		}
	}
}

func templateFits(room *Room, t StrongholdTemplate, x, y int, blocked map[[2]int]bool) bool {
	for _, s := range t.Structures {
		tx, ty := x+s.DX, y+s.DY
		if room.TerrainAt(tx, ty) == TerrainMaskWall || blocked[[2]int{tx, ty}] {
			return false
		}
	}
	return true
}

package ui

import (
	"bytes"
	"embed"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/field"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

//go:embed art/*.png
var colonyArt embed.FS

var colonyImages = sync.OnceValue(func() map[string]*paint.Image {
	images := map[string]*paint.Image{}
	for _, kind := range []string{"colony-hivemind", "colony-raider", "colony-expansion", "event-tower-destroyed"} {
		data, err := colonyArt.ReadFile("art/" + kind + ".png")
		if err != nil {
			panic(err)
		}
		im, err := paint.DecodeImage(bytes.NewReader(data))
		if err != nil {
			panic(err)
		}
		images[kind] = im
	}
	return images
})

type dashboardRoom struct {
	name, owner, target             string
	level, creeps, energy, capacity int
	spawnHP, spawnMax, hostiles     int
	names                           []string
	// stock is what the room's storage, terminal and containers hold; terminal is whether it
	// has the owner's terminal, with that terminal's energy and cooldown left.
	stock                      map[string]int
	terminal                   bool
	terminalEnergy, terminalCD int
}

// stockpile reports whether e is where a room keeps its stock: the owner's storage or
// terminal, or a container.
func stockpile(e *engine.Entity, owner string) bool {
	switch e.Type {
	case engine.StructureStorage, engine.StructureTerminal:
		return e.User == owner
	case engine.StructureContainer:
		return true
	}
	return false
}

func (c *dashboardRoom) addStock(store map[string]int) {
	for res, n := range store {
		if n > 0 {
			if c.stock == nil {
				c.stock = map[string]int{}
			}
			c.stock[res] += n
		}
	}
}

// industrial reports whether the room's card shows its stockpiles in place of the threat
// and target: it has a terminal, or holds anything but energy.
func (c dashboardRoom) industrial() bool {
	if c.terminal {
		return true
	}
	for res := range c.stock {
		if res != engine.ResourceEnergy {
			return true
		}
	}
	return false
}

func ownedRoomCards(w *engine.World) []dashboardRoom {
	w.RLock()
	defer w.RUnlock()
	var rooms []dashboardRoom
	for _, room := range w.Rooms {
		ctrl := room.FindController()
		if ctrl == nil || ctrl.User == "" {
			continue
		}
		c := dashboardRoom{name: room.Name, owner: w.Users[ctrl.User], level: ctrl.Level, energy: room.EnergyAvailable(ctrl.User), capacity: room.EnergyCapacityAvailable(ctrl.User)}
		for _, e := range room.Entities {
			switch {
			case e.Type == engine.TypeCreep && e.User == ctrl.User:
				c.creeps++
				c.names = append(c.names, e.Name)
			case e.Type == engine.TypeCreep && e.User != "":
				c.hostiles++
			case e.Type == engine.StructureSpawn && e.User == ctrl.User:
				c.spawnHP += e.Hits
				c.spawnMax += e.HitsMax
			}
			if stockpile(e, ctrl.User) {
				c.addStock(e.Store)
			}
			if e.Type == engine.StructureTerminal && e.User == ctrl.User {
				c.terminal, c.terminalEnergy = true, e.Store[engine.ResourceEnergy]
				c.terminalCD = int(max(0, e.CooldownTime-w.GameTime))
			}
		}
		rooms = append(rooms, c)
	}
	slices.SortFunc(rooms, func(a, b dashboardRoom) int { return strings.Compare(a.name, b.name) })
	return rooms
}

func (s *coloniesPaneState) coloniesOverview(th *theme.Theme) core.Widget {
	runner := s.Widget().runner
	rooms := ownedRoomCards(runner.World())
	active := s.selectedColony
	if len(rooms) == 0 {
		active = ""
	} else if owned := func(name string) bool {
		return slices.ContainsFunc(rooms, func(c dashboardRoom) bool { return c.name == name })
	}; !owned(active) {
		// The room World shows, when it is a colony; else the first.
		active = rooms[0].name
		if owned(s.Widget().room) {
			active = s.Widget().room
		}
	}
	s.selectedColony = active
	var cards []core.Widget
	seen := map[string]bool{}
	strategies := runner.BotSummaries()
	for i, r := range rooms {
		for _, b := range strategies {
			if b.Username == r.owner && b.HomeRoom == r.name {
				r.target = strings.Join(b.RemoteRooms, ", ")
				if b.RaidTarget != "" {
					r.target = b.RaidTarget + " (raid)"
				}
				break
			}
		}
		kind := "expansion"
		if !seen[r.owner] {
			kind = "hivemind"
			if strings.Contains(strings.ToLower(r.owner), "raider") {
				kind = "raider"
			}
			seen[r.owner] = true
		}
		cards = append(cards, core.Keyed(r.name, s.dashboardCard(th, r, kind, r.name == active, i)))
	}
	if len(cards) == 0 {
		cards = append(cards, widgets.Empty(th, "No owned colonies."))
	}
	centerName := active
	if centerName == "" {
		centerName = s.Widget().room
	}
	if s.sectorFocus != "" {
		centerName = s.sectorFocus
	}
	cardsPanel := widgets.Panel(th, icons.Glyph("colonies"), "Colony Dashboard", nil, basic.Expanded{Child: basic.Scroll{Controller: &s.cardScroll, Child: widgets.Column(cards...)}})
	center := widgets.Column(basic.Expanded{Child: cardsPanel}, widgets.Panel(th, icons.Glyph("sector"), "5×5 Sector Minimap   ·   "+centerName, s.shipmentsToggle(), s.dashboardSector(th, centerName, rooms)))
	return widgets.Page(th, basic.Expanded{Flex: 16, Child: s.roomDirectory(th, rooms, strategies)}, basic.Expanded{Flex: 46, Child: center}, basic.Expanded{Flex: 38, Child: s.dashboardEvents(th)})
}

func dashboardRoles(th *theme.Theme, s lua.BotSummary) core.Widget {
	roles := maps.Clone(s.RoleCounts)
	if roles == nil {
		roles = map[string]int{}
	}
	maps.Copy(roles, s.DesiredRoles)
	var columns [2][]string
	idx := 0
	for _, k := range slices.Sorted(maps.Keys(roles)) {
		goal := "—"
		if n, ok := s.DesiredRoles[k]; ok {
			if n == 0 && s.RoleCounts[k] == 0 {
				continue
			}
			goal = fmt.Sprint(n)
		}
		columns[idx%2] = append(columns[idx%2], fmt.Sprintf("%s   %d/%s", k, s.RoleCounts[k], goal))
		idx++
	}
	var cells []core.Widget
	for _, col := range columns {
		cells = append(cells, basic.Expanded{Child: basic.Text{Content: strings.Join(col, "\n"), Style: th.Text.Caption.WithSize(10)}})
	}
	return widgets.Column(basic.Text{Content: "Roles (actual / desired)", Style: th.Text.Caption.WithWeight(600)}, basic.Row{Cross: layout.CrossStart, Spacing: 4, Children: cells})
}

func dashboardValue(text string) string {
	if text == "" {
		return "—"
	}
	return text
}

// openWorldRoom shows room in World, unless it is outside the world.
func (s *viewerState) openWorldRoom(name string) {
	if s.switchRoom(name) {
		s.showPage(worldPage)
	}
}

// openWorldTile opens room in World with the camera on tile (x, y).
func (s *viewerState) openWorldTile(room string, x, y int) {
	s.openWorldRoom(room)
	s.cam.CenterOnTile(x, y)
	s.cam.Fitted = true
	s.syncViewerState()
	s.signal.Notify()
}

// coloniesModel is what the Colonies page keeps while another page shows:
// the selected colony, the sector in focus, the bookmarks, the event filter
// and preview, and the Jump to Room box. viewerState owns it and saves the
// bookmarks with the world.
type coloniesModel struct {
	selectedColony  string
	sectorFocus     string
	bookmarks       []string // sorted
	directoryInput  field.InputController
	directoryText   string // the Jump to Room box's text, kept so the box shows it again
	cardScroll      basic.ScrollController
	eventFilter     string
	previewID       uint64
	financePlayer   string // the user ID the Finances page shows
	financeScroll   basic.ScrollController
	inventoryScroll basic.ScrollController
	// The Manufacturing page: the producer picked in its table, the window (an index of
	// manufacturingWindows) and its scroll.
	manufacturingPick   string
	manufacturingWindow int
	manufacturingScroll basic.ScrollController
}

// coloniesPane is the Colonies page: the room directory, the colony cards
// with the sector minimap, and the event feed; with finances set, the Finances page, which
// shares its model. It is a widget of its own, so
// picking a colony, an event or a filter redraws only the page. What leaves
// the page goes through the viewer: open shows a room in World, openTile
// centres the camera on a tile there, and saved stores the bookmarks.
type coloniesPane struct {
	core.StatefulBase
	model    *coloniesModel
	runner   *lua.LocalRunner
	room     string // the room World shows, the sector's centre when no colony is
	finances bool   // the Finances page
	// manufacturing: the Manufacturing page, which shares the Finances page's players.
	manufacturing bool
	open          func(room string)
	openTile      func(room string, x, y int)
	saved         func()
	// shipments is the Shipments layer's switch, which the sector map shares with World's
	// minimap; nil leaves the sector map without it.
	shipments *bool
}

func (coloniesPane) CreateState() core.State { return &coloniesPaneState{} }

// coloniesPaneState embeds the model, so the page's methods read its fields
// as their own.
type coloniesPaneState struct {
	core.StateOf[coloniesPane]
	*coloniesModel
}

func (s *coloniesPaneState) InitState()                  { s.coloniesModel = s.Widget().model }
func (s *coloniesPaneState) DidUpdateWidget(core.Widget) { s.coloniesModel = s.Widget().model }

func (s *coloniesPaneState) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	runner := s.Widget().runner
	if !s.Widget().finances && !s.Widget().manufacturing {
		return s.coloniesOverview(th)
	}
	bots := runner.Bots()
	if s.Widget().manufacturing {
		return s.manufacturingOverview(th, s.financeUser(bots), bots, ownedRoomCards(runner.World()))
	}
	return s.financesOverview(th, s.financeUser(bots), bots, ownedRoomCards(runner.World()))
}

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
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"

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
		}
		rooms = append(rooms, c)
	}
	slices.SortFunc(rooms, func(a, b dashboardRoom) int { return strings.Compare(a.name, b.name) })
	return rooms
}

func (s *viewerState) coloniesOverview(th *theme.Theme) core.Widget {
	runner := s.session.localRunner
	rooms := ownedRoomCards(runner.World())
	active := s.selectedColony
	if len(rooms) == 0 {
		active = ""
	} else if !slices.ContainsFunc(rooms, func(c dashboardRoom) bool { return c.name == active }) {
		active = rooms[0].name
	}
	s.selectedColony = active
	var cards []core.Widget
	seen := map[string]bool{}
	strategies := runner.BotSummaries()
	for i, r := range rooms {
		for _, b := range strategies {
			if b.Username == r.owner && b.HomeRoom == r.name {
				r.target = b.RemoteRoom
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
		cards = append(cards, s.dashboardCard(th, r, kind, r.name == active, i))
	}
	if len(cards) == 0 {
		cards = append(cards, widgets.Empty(th, "No owned colonies."))
	}
	centerName := active
	if centerName == "" {
		centerName = s.snap.Room
	}
	if s.sectorFocus != "" {
		centerName = s.sectorFocus
	}
	cardsPanel := widgets.Panel(th, icons.Glyph("colonies"), "Colony Dashboard", nil, basic.Expanded{Child: basic.Scroll{Controller: &s.cardScroll, Child: widgets.Column(cards...)}})
	center := widgets.Column(basic.Expanded{Child: cardsPanel}, widgets.Panel(th, icons.Glyph("sector"), "5×5 Sector Minimap   ·   "+centerName, nil, s.dashboardSector(th, centerName, rooms)))
	return basic.Container{Color: styleOf(th).Surface.Background, Padding: geom.All(6), Child: basic.Row{Cross: layout.CrossStretch, Spacing: 6, Children: []core.Widget{basic.Expanded{Flex: 16, Child: s.roomDirectory(th, rooms, strategies)}, basic.Expanded{Flex: 46, Child: center}, basic.Expanded{Flex: 38, Child: s.dashboardEvents(th)}}}}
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

func (s *viewerState) openWorldRoom(name string) { s.showPage(worldPage); s.switchRoom(name) }

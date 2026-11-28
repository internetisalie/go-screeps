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
	"github.com/bankai-tensei/gowaku/widgets/interact"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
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
	name, owner                     string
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
	for i, r := range rooms {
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
		cards = append(cards, basic.Text{Content: "No owned colonies."})
	}
	centerName := active
	if centerName == "" {
		centerName = s.snap.Room
	}
	if s.sectorFocus != "" {
		centerName = s.sectorFocus
	}
	cardsPanel := dashboardPanel(th, "Colony Dashboard", basic.Expanded{Child: basic.Scroll{Controller: &s.cardScroll, Child: dashboardColumn(cards...)}})
	center := dashboardColumn(basic.Expanded{Child: cardsPanel}, dashboardPanel(th, "5×5 Sector Minimap   ·   "+centerName, s.dashboardSector(th, centerName, rooms)))
	return basic.Container{Color: styleOf(th).Surface.Background, Padding: geom.All(6), Child: basic.Row{Cross: layout.CrossStretch, Spacing: 6, Children: []core.Widget{basic.Expanded{Flex: 16, Child: s.roomDirectory(th, rooms)}, basic.Expanded{Flex: 46, Child: center}, basic.Expanded{Flex: 38, Child: s.dashboardEvents(th)}}}}
}

func (s *viewerState) dashboardCard(th *theme.Theme, r dashboardRoom, kind string, expanded bool, index int) core.Widget {
	sty := styleOf(th)
	size := float32(40)
	color := sty.Surface.Border
	tag := "Owned"
	if r.hostiles > 0 {
		tag = "Threat"
	} else if kind == "expansion" {
		tag = "Expansion"
	}
	details := []core.Widget{basic.Row{Cross: layout.CrossCenter, Spacing: 4, Children: []core.Widget{basic.Expanded{Child: basic.Text{Content: r.name + " — " + r.owner, Style: th.Text.Body.WithWeight(600)}}, sbPill(tag, false, nil, th), rclBadge(r.level, th)}}}
	if expanded {
		size = 80
		color = sty.Surface.Focus
		details = append(details, stacked.gauge("Energy", fmt.Sprintf("%d / %d   ·   %d%%", r.energy, r.capacity, 100*r.energy/max(1, r.capacity)), r.energy, r.capacity, sty.Status.Success, th))
		strategy := s.session.localRunner.RoomStrategy(r.owner, r.name, r.names)
		status := dashboardColumn(basic.Text{Content: fmt.Sprintf("Creeps   %d   ·   Hostiles   %d", r.creeps, r.hostiles), Style: th.Text.Caption}, basic.Text{Content: "Next spawn   " + dashboardValue(strategy.NextSpawn), Style: th.Text.Caption}, basic.Text{Content: "Target   " + dashboardValue(strategy.RemoteRoom), Style: th.Text.Caption}, sbPill("Open in World", false, func() { s.openWorldRoom(r.name) }, th))
		details = append(details, basic.Text{Content: fmt.Sprintf("Spawn HP   %d / %d", r.spawnHP, r.spawnMax), Style: th.Text.Caption}, basic.Row{Cross: layout.CrossStart, Spacing: 6, Children: []core.Widget{basic.Expanded{Flex: 2, Child: dashboardRoles(th, strategy)}, basic.Expanded{Child: status}}})
	} else {
		details = append(details, basic.Row{Cross: layout.CrossCenter, Spacing: 12, Children: []core.Widget{basic.Expanded{Child: stacked.gauge("Energy", fmt.Sprintf("%d / %d", r.energy, r.capacity), r.energy, r.capacity, sty.Status.Success, th)}, basic.Text{Content: fmt.Sprintf("Creeps %d", r.creeps), Style: th.Text.Caption}, basic.Text{Content: fmt.Sprintf("Hostiles %d", r.hostiles), Style: th.Text.Caption}}})
	}
	const compactHeight = 66
	var height float32
	if !expanded {
		height = compactHeight
	}
	return interact.Pressable{Label: r.name, OnPress: func() {
		s.SetState(func() { s.selectedColony = r.name; s.sectorFocus = "" })
		if !expanded {
			s.cardScroll.JumpTo(float64(index * (compactHeight + 6)))
		}
	}, Child: basic.Container{Height: height, Padding: geom.All(8), Color: sty.Surface.Card, Border: paint.Stroke{Width: 1, Color: color}, Radius: 6, Child: basic.Row{Cross: layout.CrossCenter, Spacing: 10, Children: []core.Widget{basic.Image{Source: colonyImages()["colony-"+kind], Width: size, Height: size}, basic.Expanded{Child: basic.Column{Cross: layout.CrossStretch, Spacing: 4, Children: details}}}}}}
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
		cells = append(cells, basic.Expanded{Child: basic.Text{Content: strings.Join(col, "\n"), Style: th.Text.Caption}})
	}
	return dashboardColumn(basic.Text{Content: "Roles (actual / desired)", Style: th.Text.Caption.WithWeight(600)}, basic.Row{Cross: layout.CrossStart, Spacing: 4, Children: cells})
}

func dashboardValue(text string) string {
	if text == "" {
		return "—"
	}
	return text
}

func (s *viewerState) openWorldRoom(name string) { s.showPage(worldPage); s.switchRoom(name) }

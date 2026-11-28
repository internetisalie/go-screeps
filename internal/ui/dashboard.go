package ui

import (
	"bytes"
	"embed"
	"fmt"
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
)

//go:embed art/colony-*.png
var colonyArt embed.FS

var colonyImages = sync.OnceValue(func() map[string]*paint.Image {
	images := map[string]*paint.Image{}
	for _, kind := range []string{"hivemind", "raider", "expansion"} {
		data, err := colonyArt.ReadFile("art/colony-" + kind + ".png")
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
			if e.Type == engine.TypeCreep && e.User == ctrl.User {
				c.creeps++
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
	homeArt := map[string]string{}
	bots := runner.BotSummaries()
	for i, b := range bots {
		if i == 0 {
			homeArt[b.HomeRoom] = "hivemind"
		} else {
			homeArt[b.HomeRoom] = "raider"
		}
	}
	active := s.selectedColony
	if len(rooms) == 0 {
		active = ""
	} else if !slices.ContainsFunc(rooms, func(c dashboardRoom) bool { return c.name == active }) {
		active = rooms[0].name
	}
	s.selectedColony = active
	var cards []core.Widget
	for _, r := range rooms {
		kind := homeArt[r.name]
		if kind == "" {
			kind = "expansion"
		}
		cards = append(cards, s.dashboardCard(th, r, kind, r.name == active))
	}
	if len(cards) == 0 {
		cards = append(cards, basic.Text{Content: "No owned colonies."})
	}
	sector := sectorMinimap{width: 266, height: 216, repaint: &s.signal, onSelect: s.openWorldRoom}
	sector.sector.world = runner.World()
	sector.sector.center = active
	if len(rooms) == 0 {
		sector.sector.center = s.snap.Room
	}
	if len(bots) > 0 {
		sector.sector.primaryOwner = bots[0].Username
	}
	return basic.Container{Color: styleOf(th).Surface.Background, Padding: geom.All(12), Child: basic.Column{Cross: layout.CrossStretch, Spacing: 8, Children: []core.Widget{basic.Text{Content: "Colony Dashboard", Style: th.Text.Title}, basic.Expanded{Child: basic.Scroll{Child: basic.Column{Cross: layout.CrossStretch, Spacing: 6, Children: cards}}}, basic.Text{Content: "5×5 Sector Minimap", Style: th.Text.Body}, basic.Align{Alignment: layout.AlignCenterLeft, Child: sector}}}}
}

func (s *viewerState) dashboardCard(th *theme.Theme, r dashboardRoom, kind string, expanded bool) core.Widget {
	sty := styleOf(th)
	size := float32(40)
	color := sty.Surface.Border
	details := []core.Widget{basic.Text{Content: r.name + " — " + r.owner, Style: th.Text.Body.WithWeight(600)}, basic.Text{Content: fmt.Sprintf("RCL %d   ·   %d creeps", r.level, r.creeps), Style: th.Text.Caption}}
	if expanded {
		size = 80
		color = sty.Surface.Focus
		details = append(details, compact.gauge("Energy", fmt.Sprintf("%d / %d", r.energy, r.capacity), r.energy, r.capacity, sty.Gauge.Energy, th))
	}
	return interact.Pressable{Label: r.name, OnPress: func() { s.SetState(func() { s.selectedColony = r.name }) }, Child: basic.Container{Padding: geom.All(8), Color: sty.Surface.Card, Border: paint.Stroke{Width: 1, Color: color}, Radius: 6, Child: basic.Row{Cross: layout.CrossCenter, Spacing: 10, Children: []core.Widget{basic.Image{Source: colonyImages()[kind], Width: size, Height: size}, basic.Expanded{Child: basic.Column{Cross: layout.CrossStart, Spacing: 4, Children: details}}, sbPill("Open in World", false, func() { s.openWorldRoom(r.name) }, th)}}}}
}

func (s *viewerState) openWorldRoom(name string) { s.showPage(worldPage); s.switchRoom(name) }

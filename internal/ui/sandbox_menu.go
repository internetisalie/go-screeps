package ui

import (
	"fmt"
	"strings"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

// testRaids are the squads Send test raid offers: a lone invader as a small
// raid starts, a mixed small squad, and the biggest squad a raid on an RCL 8
// room brings.
var testRaids = []struct {
	label   string
	kinds   []string
	boosted bool
}{
	{"Lone melee invader", []string{engine.InvaderSmallMelee}, false},
	{"Small squad (melee, ranged, healer)", []string{engine.InvaderSmallMelee, engine.InvaderSmallRanged, engine.InvaderSmallHealer}, false},
	{"Big squad (5, boosted)", []string{engine.InvaderBigMelee, engine.InvaderBigRanged, engine.InvaderBigRanged, engine.InvaderBigHealer, engine.InvaderBigHealer}, true},
}

// raidMenu is Send test raid's submenu for a tile of the room in view: the
// edge the raid enters on, nearest the tile, and the squads to send. It is
// empty outside a local simulation or in a room with no open edge.
func (s *worldPaneState) raidMenu(x, y int) []overlay.MenuItem {
	runner, room := s.session.localRunner, s.snap.Room
	if runner == nil {
		return nil
	}
	edge := runner.World().RaidEdge(room, x, y)
	if edge == 0 {
		return nil
	}
	items := []overlay.MenuItem{{Action: interact.Action{Label: "From the " + engine.EdgeNames[edge] + " edge"}}}
	for _, r := range testRaids {
		items = append(items, overlay.MenuItem{Action: interact.Action{Label: r.label, OnInvoke: func() {
			_, _ = runner.SandboxRaid(room, x, y, r.kinds, r.boosted)
		}}})
	}
	return items
}

// sandboxHitShares are the shares of its most hits Set HP offers.
var sandboxHitShares = []int{75, 50, 25, 10}

// sandboxButton opens a creep's Sandbox menu below it, in a local simulation.
func (s *worldPaneState) sandboxButton(obj screeps.RoomObject) core.Widget {
	return basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
		return widgets.IconButton("Sandbox", "Sandbox: change this creep now", icons.Glyph("flask"), false, func() {
			overlay.ShowMenuBelow(ctx, ctx.RenderObject(), s.sandboxMenu(obj), false)
		})
	}}
}

// sandboxMenu is what the sandbox can do to a creep at once, paused or not:
// its energy, its hits, or kill it, leaving a tombstone to inspect.
func (s *worldPaneState) sandboxMenu(obj screeps.RoomObject) []overlay.MenuItem {
	runner := s.session.localRunner
	if runner == nil || obj.Type != "creep" {
		return nil
	}
	edit := func(label string, e lua.SandboxEdit) overlay.MenuItem {
		return overlay.MenuItem{Action: interact.Action{Label: label, OnInvoke: func() { _ = runner.Sandbox(obj.ID, e) }}}
	}
	var hp []overlay.MenuItem
	for _, n := range sandboxHitShares {
		hp = append(hp, edit(fmt.Sprintf("%d%%", n), lua.SandboxEdit{HitsPercent: n}))
	}
	return []overlay.MenuItem{
		edit("Fill energy", lua.SandboxEdit{Energy: 1}),
		edit("Empty energy", lua.SandboxEdit{Energy: -1}),
		{Separator: true},
		{Action: interact.Action{Label: "Set HP"}, Items: hp},
		edit("Heal to full", lua.SandboxEdit{HitsPercent: 100}),
		{Separator: true},
		edit("Kill (leaves a tombstone)", lua.SandboxEdit{Kill: true}),
	}
}

// placeSites are the construction sites Place offers, roughly in the order a
// base grows.
var placeSites = []string{
	engine.StructureRoad, engine.StructureExtension, engine.StructureContainer, engine.StructureTower,
	engine.StructureRampart, engine.StructureWall, engine.StructureSpawn, engine.StructureStorage, engine.StructureLink,
	engine.StructureTerminal,
}

// placeMenu is Place's submenu for a tile of the room in view: construction
// sites, greyed where the game's rules refuse them, a built container or
// storage full of energy, and an energy pile. Sites and structures go to the
// room's owner; in a room nobody owns, each bot gets a submenu of its own. It
// is empty outside a local simulation and on a wall.
func (s *worldPaneState) placeMenu(x, y int) []overlay.MenuItem {
	runner, room := s.session.localRunner, s.snap.Room
	if runner == nil || terrainAt(&s.snap, x, y) == "wall" {
		return nil
	}
	do := func(label string, edit func(*engine.World) error) overlay.MenuItem {
		return overlay.MenuItem{Action: interact.Action{Label: label, OnInvoke: func() { _ = runner.SandboxDo(edit) }}}
	}
	forOwner := func(owner string) []overlay.MenuItem {
		var sites []overlay.MenuItem
		for _, st := range placeSites {
			label := strings.ToUpper(st[:1]) + st[1:]
			if st == engine.StructureWall {
				label = "Wall"
			}
			if runner.World().SandboxSiteCode(owner, room, x, y, st) != engine.OK {
				sites = append(sites, overlay.MenuItem{Action: interact.Action{Label: label}})
				continue
			}
			sites = append(sites, do(label, func(w *engine.World) error {
				if code := w.SandboxSite(owner, room, x, y, st); code != engine.OK {
					return fmt.Errorf("site refused: %d", code)
				}
				return nil
			}))
		}
		fits := runner.World().SandboxStructureFits(room, x, y)
		built := func(label, st string) overlay.MenuItem {
			if !fits {
				return overlay.MenuItem{Action: interact.Action{Label: label}}
			}
			return do(label, func(w *engine.World) error { return w.SandboxStructure(owner, room, x, y, st) })
		}
		return []overlay.MenuItem{
			{Action: interact.Action{Label: "Construction site"}, Items: sites},
			built("Built container (full of energy)", engine.StructureContainer),
			built("Built storage (full of energy)", engine.StructureStorage),
		}
	}
	var items []overlay.MenuItem
	if owner := s.roomOwner(); owner != "" {
		items = forOwner(owner)
	} else {
		for _, bot := range runner.Bots() {
			items = append(items, overlay.MenuItem{Action: interact.Action{Label: "For " + bot.Username}, Items: forOwner(bot.UserID)})
		}
	}
	return append(items, overlay.MenuItem{Separator: true}, do("Energy pile (1,000)", func(w *engine.World) error {
		return w.SandboxEnergyPile(room, x, y, 1000)
	}))
}

// roomOwner is the ID of the player who owns the room in view's controller,
// or "".
func (s *worldPaneState) roomOwner() string {
	for _, o := range s.snap.Objects {
		if o.Type == "controller" {
			return o.User
		}
	}
	return ""
}

// controllerSandboxButton opens an owned controller's Sandbox menu: set its
// RCL, or raise its owner's GCL a level.
func (s *worldPaneState) controllerSandboxButton(ctrl screeps.RoomObject) core.Widget {
	runner, room := s.session.localRunner, s.snap.Room
	return basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
		return widgets.IconButton("Sandbox", "Sandbox: change this controller now", icons.Glyph("flask"), false, func() {
			var levels []overlay.MenuItem
			for n := 1; n <= 8; n++ {
				levels = append(levels, overlay.MenuItem{Action: interact.Action{
					Label: fmt.Sprintf("RCL %d", n), Checkable: true, Checked: n == ctrl.Level,
					OnInvoke: func() { _ = runner.SandboxDo(func(w *engine.World) error { return w.SandboxRCL(room, n) }) },
				}})
			}
			overlay.ShowMenuBelow(ctx, ctx.RenderObject(), []overlay.MenuItem{
				{Action: interact.Action{Label: "Set RCL"}, Items: levels},
				{Action: interact.Action{Label: "GCL +1 for " + s.snap.Users[ctrl.User], OnInvoke: func() {
					_ = runner.SandboxDo(func(w *engine.World) error { w.SandboxGCLUp(ctrl.User); return nil })
				}}},
			}, false)
		})
	}}
}

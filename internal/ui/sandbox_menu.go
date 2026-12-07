package ui

import (
	"fmt"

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

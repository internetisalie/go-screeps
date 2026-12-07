package ui

import (
	"fmt"

	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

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

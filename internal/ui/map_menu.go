package ui

import (
	"fmt"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

// openTileMenu selects the tile of the room in view under pos, without
// following, and opens its menu there.
func (s *worldPaneState) openTileMenu(ctx core.BuildContext, pos geom.Offset) {
	if s.painter.LastSize.W <= 0 {
		return
	}
	room, x, y, ok := s.cam.ScreenToWorldTile(pos, s.painter.LastSize, &s.snap, s.painter.Neighbors)
	if !ok || (room != "" && room != s.snap.Room) {
		return
	}
	s.update(func() { s.selectTile(x, y, false) })
	s.signal.Notify()
	overlay.ShowPopupMenu(ctx, pos, s.tileMenu(ctx, x, y))
}

// tileMenu is what can be done with a tile and the entity on top of it: copy
// them for the Console, send a test raid in from the nearest edge, place
// structures and energy, and follow, open or change a creep.
func (s *worldPaneState) tileMenu(ctx core.BuildContext, x, y int) []overlay.MenuItem {
	copyText := func(label, text string) overlay.MenuItem {
		return overlay.MenuItem{Action: interact.Action{Label: label, OnInvoke: func() { ctx.Host().SetClipboardText(text) }}}
	}
	var items []overlay.MenuItem
	objs := selectionStack(s)
	if len(objs) > 0 {
		items = append(items, copyText("Copy ID", objs[0].ID))
	}
	items = append(items, copyText("Copy RoomPosition", fmt.Sprintf("new RoomPosition(%d, %d, '%s')", x, y, s.snap.Room)))
	if raid := s.raidMenu(x, y); len(raid) > 0 {
		items = append(items, overlay.MenuItem{Separator: true}, overlay.MenuItem{Action: interact.Action{Label: "Send test raid"}, Items: raid})
	}
	if place := s.placeMenu(x, y); len(place) > 0 {
		items = append(items, overlay.MenuItem{Action: interact.Action{Label: "Place"}, Items: place})
	}
	if len(objs) == 0 || (objs[0].Type != "creep" && objs[0].Type != "powerCreep") {
		return items
	}
	creep := objs[0]
	items = append(items, overlay.MenuItem{Separator: true}, overlay.MenuItem{Action: interact.Action{Label: "Follow", OnInvoke: func() {
		s.update(func() { s.cam.FollowID, s.followCam = creep.ID, true; s.centerOnFollowedUnit() })
	}}})
	if open := s.Widget().openConsole; open != nil && s.session.localRunner != nil {
		bot, path := s.snap.Users[creep.User], creepMemoryPath(creep)
		items = append(items, overlay.MenuItem{Action: interact.Action{Label: "Open in Memory", OnInvoke: func() { open(bot, path) }}})
	}
	if sandbox := s.sandboxMenu(creep); len(sandbox) > 0 {
		items = append(items, overlay.MenuItem{Action: interact.Action{Label: "Sandbox"}, Items: sandbox})
	}
	return items
}

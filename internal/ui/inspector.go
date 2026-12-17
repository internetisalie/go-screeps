package ui

import (
	"fmt"
	"sort"
	"strings"

	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"

	"go-screeps/internal/iso"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
)

func (s *worldPaneState) buildHoverCard(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	if s.cam.HoverX < 0 || s.cam.HoverY < 0 || s.cam.HoverX >= iso.GridSize || s.cam.HoverY >= iso.GridSize {
		return nil
	}
	objs := hoverTileObjects(s)
	if len(objs) == 0 {
		return nil
	}
	sort.Slice(objs, func(i, j int) bool {
		return entityInspectPriority(objs[i].Type) < entityInspectPriority(objs[j].Type)
	})
	top := objs[0]
	title := top.Name
	if title == "" {
		title = strings.ToUpper(top.Type)
	}
	owner := "Neutral"
	if top.User != "" {
		owner = top.User
		if u, ok := s.snap.Users[top.User]; ok && u != "" {
			owner = u
		}
	}
	titleRow := make([]core.Widget, 0, 3)
	if ico := entityIconWidget(th, top, 15); ico != nil {
		titleRow = append(titleRow, ico)
	}
	titleRow = append(titleRow,
		basic.Text{Content: title, Style: th.Text.Body.WithColor(th.Color.Ink)},
		widgets.Muted(th, fmt.Sprintf("(%d, %d)", s.cam.HoverX, s.cam.HoverY)),
	)
	rows := []core.Widget{
		basic.Row{
			Size:     layout.MainMin,
			Cross:    layout.CrossCenter,
			Spacing:  6,
			Children: titleRow,
		},
		basic.Text{
			Content: fmt.Sprintf("%s • %s", top.Type, owner),
			Style:   widgets.MutedStyle(th),
		},
	}
	if top.HitsMax > 0 {
		rows = append(rows, basic.Text{
			Content: fmt.Sprintf("HP %d / %d", top.Hits, top.HitsMax),
			Style:   th.Text.Caption.WithColor(sty.Gauge.Health),
		})
	}
	if act := formatActionLog(top); act != "" {
		rows = append(rows, basic.Text{
			Content: act,
			Style:   th.Text.Caption.WithColor(sty.Status.Info),
		})
	}
	if len(objs) > 1 {
		rows = append(rows, basic.Text{
			Content: fmt.Sprintf("+%d more on tile • Click to inspect", len(objs)-1),
			Style:   widgets.MutedStyle(th),
		})
	}
	return widgets.Box(th, sty.Surface.Hover, sty.Surface.HoverBorder, basic.Column{
		Size:     layout.MainMin,
		Cross:    layout.CrossStart,
		Spacing:  2,
		Children: rows,
	})
}

func hoverTileObjects(s *worldPaneState) []screeps.RoomObject {
	var objs []screeps.RoomObject
	for _, obj := range s.snap.Objects {
		if obj.X == s.cam.HoverX && obj.Y == s.cam.HoverY {
			objs = append(objs, obj)
		}
	}
	return objs
}

func entityInspectPriority(typ string) int {
	switch typ {
	case "creep", "powerCreep":
		return 0
	case "spawn", "invaderCore":
		return 1
	case "controller":
		return 2
	case "tower":
		return 3
	case "storage", "terminal", "lab", "factory", "link", "extractor", "extension", "container":
		return 4
	case "source", "mineral":
		return 5
	case "tombstone", "ruin", "resource":
		return 6
	case "constructionSite":
		return 7
	case "rampart", "constructedWall":
		return 8
	case "road":
		return 9
	default:
		return 10
	}
}

func formatActionLog(obj screeps.RoomObject) string {
	if obj.Raw == nil {
		return ""
	}
	al, ok := obj.Raw["actionLog"].(map[string]any)
	if !ok || len(al) == 0 {
		return ""
	}
	for _, key := range []string{"attack", "rangedAttack", "rangedMassAttack", "dismantle", "heal", "rangedHeal", "harvest", "build", "repair", "upgradeController", "claimController", "reserveController", "attackController", "transfer", "withdraw", "pickup", "receive"} {
		raw, exists := al[key]
		if !exists || raw == nil {
			continue
		}
		if m, ok := raw.(map[string]any); ok {
			tx, okX := intField(m, "x")
			ty, okY := intField(m, "y")
			if okX && okY {
				if key == "receive" || key == "withdraw" || key == "pickup" {
					return fmt.Sprintf("Action: %s ← (%d, %d)", key, tx, ty)
				}
				return fmt.Sprintf("Action: %s → (%d, %d)", key, tx, ty)
			}
		}
		return "Action: " + key
	}
	return ""
}

func (s *worldPaneState) stackTabs(objects []screeps.RoomObject, th *theme.Theme) core.Widget {
	return entityTabs{objects: objects, selected: s.selectedStackIdx, th: th, selectIndex: func(i int) { s.SetState(func() { s.selectedStackIdx = i }) }}
}

func (s *worldPaneState) followButton(id string) core.Widget {
	return followButton{following: s.followCam && s.cam.FollowID == id, toggle: func() {
		s.update(func() { s.followCam = !s.followCam || s.cam.FollowID != id; s.cam.FollowID = id })
	}}
}

// creepControls are a creep's card buttons: its Memory in the Console and
// the Sandbox menu, when the simulation is local, and Follow.
func (s *worldPaneState) creepControls(obj screeps.RoomObject) core.Widget {
	var buttons []core.Widget
	if open := s.Widget().openConsole; open != nil && s.session.localRunner != nil {
		bot, path := s.snap.Users[obj.User], creepMemoryPath(obj)
		buttons = append(buttons, widgets.IconButton("Open "+path.Lua()+" in the Console", "", icons.Glyph("console"), false, func() { open(bot, path) }))
	}
	if s.session.localRunner != nil && obj.Type == "creep" {
		buttons = append(buttons, s.pathSearchButton(), s.sandboxButton(obj))
	}
	buttons = append(buttons, s.followButton(obj.ID))
	return basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: theme.Space4, Children: buttons}
}

// creepMemoryPath is where a creep's Memory lives: Memory.creeps[name], or
// Memory.powerCreeps[name] for a power creep.
func creepMemoryPath(obj screeps.RoomObject) lua.MemoryPath {
	table := "creeps"
	if obj.Type == "powerCreep" {
		table = "powerCreeps"
	}
	return lua.MemoryPath{{Name: table}, {Name: obj.Name}}
}

// Floating Bottom-Right Location & Entity Detail Card (dismissible via ✕).
func (s *worldPaneState) buildFloatingSelectionCard(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	if s.cam.SelectedX < 0 || s.cam.SelectedY < 0 {
		return nil
	}
	if creep, ok := s.searchedCreep(); ok {
		return s.pathSearchCard(th, creep)
	}

	terrainName := s.selectedTerrain()
	tileObjs := selectionStack(s)
	cost := tileCostOf(terrainName, s.tileObjects(s.cam.SelectedX, s.cam.SelectedY), s.snap.Users)

	rows := []core.Widget{
		basic.Row{
			Cross: layout.CrossCenter,
			Children: []core.Widget{
				basic.Expanded{
					Child: basic.Text{
						Content: fmt.Sprintf("Location %s (%d, %d)", s.snap.Room, s.cam.SelectedX, s.cam.SelectedY),
						Style:   th.Text.Body.WithColor(sty.Text.Primary),
					},
				},
				widgets.IconButton("Close location", "Close", icons.Glyph("close"), false, func() {
					s.update(func() {
						s.cam.SelectedX = -1
						s.cam.SelectedY = -1
						s.cam.FollowID = ""
						s.followCam = false
						s.searchView = false
					})
					s.signal.Notify()
				}),
			},
		},
		widgets.Muted(th, cost.terrainLine(terrainName)),
		widgets.Muted(th, cost.pathLine()),
	}

	if len(tileObjs) > 0 {
		if s.selectedStackIdx < 0 || s.selectedStackIdx >= len(tileObjs) {
			s.selectedStackIdx = 0
		}
		if len(tileObjs) > 1 {
			rows = append(rows,
				widgets.Divider(th),
				basic.Text{
					Content: "Entities on tile (Tab to cycle):",
					Style:   widgets.MutedStyle(th).WithSize(10.5),
				},
			)
			rows = append(rows, s.stackTabs(tileObjs, th))
		}

		selObj := tileObjs[s.selectedStackIdx]
		controls := s.cardControls(selObj)
		d := describeEntity(selObj, s.snap.GameTime)
		if d.deposit != nil {
			d.deposit.workers = depositWorkersOf(selObj, s.snap.Objects)
		}
		if d.lab != nil {
			d.lab.reaction = labReactionOf(selObj, d.lab, s.snap.Objects)
		}
		if d.powerBank != nil {
			d.powerBank.attackers = bankAttackersOf(selObj, s.snap.Objects)
		}
		if d.powerCreep != nil {
			d.powerCreep.roomsEnabled = powersEnabledIn(s.snap.Objects)
		}
		if d.factory != nil {
			d.factory.target = s.factoryChain(selObj)
		}
		d.assignment = s.creepAssignment(selObj)
		rows = append(rows, entityCard{details: d, users: s.snap.Users, trailing: controls, th: th})
	} else {
		rows = append(rows, widgets.Empty(th, "Empty tile."))
	}

	return basic.SizedBox{
		Width: viewportCardWidth,
		Child: widgets.Box(th, sty.Surface.Panel, sty.Surface.Focus, basic.Column{
			Size:     layout.MainMin,
			Cross:    layout.CrossStretch,
			Spacing:  6,
			Children: rows,
		}),
	}
}

func selectionStack(s *worldPaneState) []screeps.RoomObject {
	var tileObjs []screeps.RoomObject
	for _, obj := range s.snap.Objects {
		if obj.X == s.cam.SelectedX && obj.Y == s.cam.SelectedY {
			if s.followCam && s.cam.FollowID != "" && obj.ID != s.cam.FollowID {
				continue
			}
			tileObjs = append(tileObjs, obj)
		}
	}
	sort.Slice(tileObjs, func(i, j int) bool {
		pi, pj := entityInspectPriority(tileObjs[i].Type), entityInspectPriority(tileObjs[j].Type)
		if pi != pj {
			return pi < pj
		}
		if tileObjs[i].Name != tileObjs[j].Name {
			return tileObjs[i].Name < tileObjs[j].Name
		}
		return tileObjs[i].ID < tileObjs[j].ID
	})
	return tileObjs
}

// selectedTerrain names the selected tile's terrain.
func (s *worldPaneState) selectedTerrain() string {
	return terrainAt(&s.snap, s.cam.SelectedX, s.cam.SelectedY)
}

// tileObjects is every object on a tile of the room in view, the followed creep's filter
// aside.
func (s *worldPaneState) tileObjects(x, y int) []screeps.RoomObject {
	var objs []screeps.RoomObject
	for _, o := range s.snap.Objects {
		if o.X == x && o.Y == y {
			objs = append(objs, o)
		}
	}
	return objs
}

// cardControls are the buttons on a selected object's card: a creep's, or the Sandbox menu of an
// owned controller or lab in a local simulation; nil for others.
func (s *worldPaneState) cardControls(obj screeps.RoomObject) core.Widget {
	switch {
	case obj.Type == "creep" || obj.Type == "powerCreep":
		return s.creepControls(obj)
	case obj.User == "" || s.session.localRunner == nil:
		return nil
	case obj.Type == "controller":
		return s.controllerSandboxButton(obj)
	case obj.Type == "lab":
		return s.labSandboxButton(obj)
	}
	return nil
}

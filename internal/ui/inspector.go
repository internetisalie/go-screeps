package ui

import (
	"fmt"
	"sort"
	"strings"

	"go-screeps/internal/iso"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

func (s *viewerState) buildHoverCard(th *theme.Theme) core.Widget {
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
		basic.Text{Content: fmt.Sprintf("(%d, %d)", s.cam.HoverX, s.cam.HoverY), Style: th.Text.Caption.WithColor(th.Color.Ink2)},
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
			Style:   th.Text.Caption.WithColor(th.Color.Ink2),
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
			Style:   th.Text.Caption.WithColor(th.Color.Ink2),
		})
	}
	return basic.Container{
		Color:   sty.Surface.Hover,
		Padding: geom.All(theme.Space8),
		Radius:  th.Radius.Control,
		Border:  paint.Stroke{Width: 1, Color: sty.Surface.HoverBorder},
		Child: basic.Column{
			Size:     layout.MainMin,
			Cross:    layout.CrossStart,
			Spacing:  2,
			Children: rows,
		},
	}
}

func hoverTileObjects(s *viewerState) []screeps.RoomObject {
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
	case "spawn":
		return 1
	case "controller":
		return 2
	case "tower":
		return 3
	case "storage", "terminal", "link", "extractor", "extension", "container":
		return 4
	case "source", "mineral":
		return 5
	case "tombstone", "resource":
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
	for _, key := range []string{"attack", "rangedAttack", "rangedMassAttack", "dismantle", "heal", "rangedHeal", "harvest", "build", "repair", "upgradeController", "claimController", "reserveController", "attackController", "transfer", "withdraw", "receive"} {
		raw, exists := al[key]
		if !exists || raw == nil {
			continue
		}
		if m, ok := raw.(map[string]any); ok {
			tx, okX := intField(m, "x")
			ty, okY := intField(m, "y")
			if okX && okY {
				if key == "receive" || key == "withdraw" {
					return fmt.Sprintf("Action: %s ← (%d, %d)", key, tx, ty)
				}
				return fmt.Sprintf("Action: %s → (%d, %d)", key, tx, ty)
			}
		}
		return "Action: " + key
	}
	return ""
}

func (s *viewerState) selectAndCenter(obj screeps.RoomObject, follow bool) {
	s.SetState(func() {
		s.cam.SelectedX = obj.X
		s.cam.SelectedY = obj.Y
		s.selectedStackIdx = 0
		if follow {
			s.cam.FollowID = obj.ID
			s.followCam = true
		} else {
			s.cam.FollowID = ""
			s.followCam = false
		}
		s.cam.CenterOnTile(obj.X, obj.Y)
	})
	s.signal.Notify()
}

func (s *viewerState) stackTabs(objects []screeps.RoomObject, th *theme.Theme) core.Widget {
	return entityTabs{objects: objects, selected: s.selectedStackIdx, th: th, selectIndex: func(i int) { s.SetState(func() { s.selectedStackIdx = i }) }}
}

func (s *viewerState) followButton(id string) core.Widget {
	return followButton{following: s.followCam && s.cam.FollowID == id, toggle: func() {
		s.SetState(func() { s.followCam = !s.followCam || s.cam.FollowID != id; s.cam.FollowID = id })
	}}
}

func (s *viewerState) buildObjectCard(obj screeps.RoomObject, users map[string]string, gameTime int64, creepMemJSON string, trailing core.Widget, th *theme.Theme) core.Widget {
	card := entityCard{details: describeEntity(obj, gameTime), users: users, trailing: trailing, th: th}
	if card.details.creep != nil && s.session.localRunner != nil {
		open := s.openMemoryID == obj.ID
		icon := basic.SizedBox{Width: theme.Space12, Height: theme.Space12, Child: control.CustomPaint{Painter: strokedEventIconPainter{path: icons.Glyph("memory"), color: styleOf(th).Status.Info}}}
		card.memory = propertyInspector{title: "Memory", leading: icon, path: fmt.Sprintf("Memory.creeps[%q]", obj.Name), raw: creepMemJSON, first: []string{"role", "room", "targetRoom"}, open: open, th: th, toggle: func() {
			s.SetState(func() {
				if open {
					s.openMemoryID = ""
				} else {
					s.openMemoryID = obj.ID
				}
			})
		}}
	}
	return card
}

// Floating Bottom-Right Location & Entity Detail Card (dismissible via ✕).
func (s *viewerState) buildFloatingSelectionCard(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	if s.cam.SelectedX < 0 || s.cam.SelectedY < 0 {
		return nil
	}

	terrainName, moveCost := s.selectedTerrain()

	tileObjs := selectionStack(s)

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
				sbPill("✕", false, func() {
					s.SetState(func() {
						s.cam.SelectedX = -1
						s.cam.SelectedY = -1
						s.cam.FollowID = ""
						s.followCam = false
					})
					s.signal.Notify()
				}, th),
			},
		},
		basic.Text{
			Content: fmt.Sprintf("Terrain: %s • Move Cost: %d", terrainName, moveCost),
			Style:   th.Text.Caption.WithColor(sty.Text.Secondary),
		},
	}

	if len(tileObjs) > 0 {
		if s.selectedStackIdx < 0 || s.selectedStackIdx >= len(tileObjs) {
			s.selectedStackIdx = 0
		}
		if len(tileObjs) > 1 {
			rows = append(rows,
				basic.Container{Color: sty.Surface.Border, Height: 1},
				basic.Text{
					Content: "Entities on tile (Tab to cycle):",
					Style:   th.Text.Caption.WithSize(10.5).WithColor(sty.Text.Secondary),
				},
			)
			rows = append(rows, s.stackTabs(tileObjs, th))
		}

		selObj := tileObjs[s.selectedStackIdx]
		var followToggle core.Widget
		if selObj.Type == "creep" || selObj.Type == "powerCreep" {
			followToggle = s.followButton(selObj.ID)
		}
		var creepMem string
		if s.session.localRunner != nil && (selObj.Type == "creep" || selObj.Type == "powerCreep") {
			creepMem = s.session.localRunner.CreepMemoryJSON(selObj.User, selObj.Name)
		}
		rows = append(rows, s.buildObjectCard(selObj, s.snap.Users, s.snap.GameTime, creepMem, followToggle, th))
	} else {
		rows = append(rows, basic.Text{
			Content: "Empty tile.",
			Style:   th.Text.Caption.WithColor(sty.Text.Secondary),
		})
	}

	return basic.SizedBox{
		Width: 312,
		Child: basic.Container{
			Color:   sty.Surface.Panel,
			Padding: geom.All(10),
			Radius:  8,
			Border:  paint.Stroke{Width: 1, Color: sty.Surface.Focus},
			Child: basic.Column{
				Size:     layout.MainMin,
				Cross:    layout.CrossStretch,
				Spacing:  6,
				Children: rows,
			},
		},
	}
}

func selectionStack(s *viewerState) []screeps.RoomObject {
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

func (s *viewerState) selectedTerrain() (string, int) {
	terrainName, moveCost := "plain", 2
	if len(s.snap.Terrain) >= iso.GridSize*iso.GridSize {
		switch s.snap.Terrain[s.cam.SelectedY*iso.GridSize+s.cam.SelectedX] {
		case '1':
			terrainName, moveCost = "wall", 255
		case '2':
			terrainName, moveCost = "swamp", 10
		case '3':
			terrainName, moveCost = "wall+swamp", 255
		}
	}
	return terrainName, moveCost
}

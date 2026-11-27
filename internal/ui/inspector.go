package ui

import (
	"fmt"
	"sort"
	"strings"

	"go-screeps/internal/iso"
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

func (s *viewerState) buildHoverCard(th *theme.Theme) core.Widget {
	if s.cam.HoverX < 0 || s.cam.HoverY < 0 || s.cam.HoverX >= iso.GridSize || s.cam.HoverY >= iso.GridSize {
		return nil
	}
	var objs []screeps.RoomObject
	for _, obj := range s.snap.Objects {
		if obj.X == s.cam.HoverX && obj.Y == s.cam.HoverY {
			objs = append(objs, obj)
		}
	}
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
	if ico := entityIconWidget(top, 15); ico != nil {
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
			Style:   th.Text.Caption.WithColor(geom.Hex(0x66bb6a)),
		})
	}
	if act := describeEntity(top, s.snap.GameTime).action; act != "" {
		rows = append(rows, basic.Text{
			Content: act,
			Style:   th.Text.Caption.WithColor(geom.Hex(0x4fc3f7)),
		})
	}
	if len(objs) > 1 {
		rows = append(rows, basic.Text{
			Content: fmt.Sprintf("+%d more on tile • Click to inspect", len(objs)-1),
			Style:   th.Text.Caption.WithColor(th.Color.Ink2),
		})
	}
	return basic.Container{
		Color:   geom.Hex(0x131b26),
		Padding: geom.All(theme.Space8),
		Radius:  th.Radius.Control,
		Border:  paint.Stroke{Width: 1, Color: geom.Hex(0x4fc3f7)},
		Child: basic.Column{
			Size:     layout.MainMin,
			Cross:    layout.CrossStart,
			Spacing:  2,
			Children: rows,
		},
	}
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

func (s *viewerState) buildInspector(th *theme.Theme) core.Widget {
	var creepObjs []screeps.RoomObject
	var landmarkObjs []screeps.RoomObject
	spawns, sources := 0, 0
	var ctrlSummary string
	for _, obj := range s.snap.Objects {
		switch obj.Type {
		case "creep", "powerCreep":
			creepObjs = append(creepObjs, obj)
		case "spawn":
			spawns++
			landmarkObjs = append(landmarkObjs, obj)
		case "source":
			sources++
		case "controller":
			landmarkObjs = append(landmarkObjs, obj)
			owner := "unowned"
			if obj.User != "" {
				owner = obj.User
				if u, ok := s.snap.Users[obj.User]; ok {
					owner = u
				}
			}
			ctrlSummary = fmt.Sprintf("RCL %d (%s)", obj.Level, owner)
			if prog, ok := intField(obj.Raw, "progress"); ok {
				if tot, ok2 := intField(obj.Raw, "progressTotal"); ok2 && tot > 0 {
					ctrlSummary += fmt.Sprintf(" • %d/%d", prog, tot)
				}
			}
		}
	}
	sort.Slice(creepObjs, func(i, j int) bool { return creepObjs[i].Name < creepObjs[j].Name })
	sort.Slice(landmarkObjs, func(i, j int) bool { return landmarkObjs[i].Type < landmarkObjs[j].Type })

	overview := fmt.Sprintf("Creeps: %d  •  Spawns: %d  •  Sources: %d", len(creepObjs), spawns, sources)
	if ctrlSummary != "" {
		overview += "\nController: " + ctrlSummary
	}

	lines := []core.Widget{
		basic.Text{
			Content: fmt.Sprintf("Room %s", s.snap.Room),
			Style:   th.Text.Title.WithColor(th.Color.Ink),
		},
		basic.Container{
			Color:   th.Color.Canvas,
			Padding: geom.All(theme.Space8),
			Radius:  th.Radius.Control,
			Child: basic.Text{
				Content: overview,
				Style:   th.Text.Caption.WithColor(th.Color.Ink2),
			},
		},
	}

	// Fixed-position Landmarks row right below Room Overview
	if len(landmarkObjs) > 0 {
		var chips []core.Widget
		for _, lm := range landmarkObjs {
			target := lm
			lbl := target.Type
			if target.Name != "" {
				lbl = target.Name
			}
			chips = append(chips, control.Button{
				Label:   lbl,
				Size:    control.ButtonSmall,
				OnPress: func() { s.selectAndCenter(target, false) },
			})
		}
		lines = append(lines, basic.Wrap{
			Spacing:    theme.Space4,
			RunSpacing: theme.Space4,
			Children:   chips,
		})
	}

	if s.cam.SelectedX < 0 || s.cam.SelectedY < 0 {
		lines = append(lines, basic.Text{
			Content: "Drag to pan • Right-drag to rotate\nScroll to zoom • Click any tile",
			Style:   th.Text.Caption.WithColor(th.Color.Ink2),
		})
	} else {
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
		exitTag := ""
		if s.cam.SelectedX == 0 {
			exitTag += " [W-Exit]"
		} else if s.cam.SelectedX == iso.GridSize-1 {
			exitTag += " [E-Exit]"
		}
		if s.cam.SelectedY == 0 {
			exitTag += " [N-Exit]"
		} else if s.cam.SelectedY == iso.GridSize-1 {
			exitTag += " [S-Exit]"
		}

		lines = append(lines, basic.Text{
			Content: fmt.Sprintf("Location %s (%d, %d) • %s (cost %d)%s", s.snap.Room, s.cam.SelectedX, s.cam.SelectedY, terrainName, moveCost, exitTag),
			Style:   th.Text.Body.WithColor(th.Color.Accent),
		})

		var tileObjs []screeps.RoomObject
		for _, obj := range s.snap.Objects {
			if obj.X == s.cam.SelectedX && obj.Y == s.cam.SelectedY {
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
		if len(tileObjs) > 0 {
			if s.selectedStackIdx < 0 || s.selectedStackIdx >= len(tileObjs) {
				s.selectedStackIdx = 0
			}
			// Stacked entity disambiguation pills (UC-3.2).
			if len(tileObjs) > 1 {
				var tabs []core.Widget
				for idx, obj := range tileObjs {
					i := idx
					lbl := obj.Type
					if obj.Name != "" {
						lbl = obj.Name
					}
					if i == s.selectedStackIdx {
						lbl = "● " + lbl
					}
					tabs = append(tabs, control.Button{
						Label: lbl,
						Size:  control.ButtonSmall,
						OnPress: func() {
							s.SetState(func() { s.selectedStackIdx = i })
						},
					})
				}
				lines = append(lines, basic.Wrap{
					Spacing:    theme.Space4,
					RunSpacing: theme.Space4,
					Children:   tabs,
				})
			}

			selObj := tileObjs[s.selectedStackIdx]
			if selObj.Type == "creep" || selObj.Type == "powerCreep" {
				followLbl := "Follow Creep"
				if s.followCam && s.cam.FollowID == selObj.ID {
					followLbl = "● Following (Stop)"
				}
				targetID := selObj.ID
				lines = append(lines, control.Button{
					Label: followLbl,
					Size:  control.ButtonSmall,
					OnPress: func() {
						s.SetState(func() {
							if s.followCam && s.cam.FollowID == targetID {
								s.followCam = false
							} else {
								s.cam.FollowID = targetID
								s.followCam = true
							}
						})
					},
				})
			}
			var creepMem string
			if s.localRunner != nil && (selObj.Type == "creep" || selObj.Type == "powerCreep") {
				creepMem = s.localRunner.CreepMemoryJSON(selObj.User, selObj.Name)
			}
			lines = append(lines, s.buildObjectCard(selObj, s.snap.Users, s.snap.GameTime, creepMem, nil, th))
		} else {
			lines = append(lines, basic.Text{
				Content: "No objects on this tile.",
				Style:   th.Text.Caption.WithColor(th.Color.Ink2),
			})
		}
	}

	if s.localRunner != nil {
		if summaries := s.localRunner.BotSummaries(); len(summaries) > 0 {
			brainWidgets := make([]core.Widget, 0, len(summaries)+1)
			brainWidgets = append(brainWidgets, basic.Text{
				Content: "Bot Brains",
				Style:   th.Text.Body.WithColor(th.Color.Accent),
			})
			for _, bs := range summaries {
				brainWidgets = append(brainWidgets, s.buildBotBrainCard(bs, th))
			}
			lines = append(lines, basic.Column{
				Cross:    layout.CrossStretch,
				Spacing:  theme.Space4,
				Children: brainWidgets,
			})
		}

		if events := s.localRunner.World().RecentEvents(8); len(events) > 0 {
			evWidgets := make([]core.Widget, 0, len(events)+1)
			evWidgets = append(evWidgets, basic.Text{
				Content: "Colony Events",
				Style:   th.Text.Body.WithColor(th.Color.Accent),
			})
			for _, ev := range events {
				evCol := th.Color.Ink2
				switch ev.Kind {
				case "danger":
					evCol = geom.Hex(0xff5252)
				case "combat":
					evCol = geom.Hex(0xff8a65)
				case "raid":
					evCol = geom.Hex(0xffab40)
				case "rcl":
					evCol = geom.Hex(0x4fc3f7)
				case "build":
					evCol = geom.Hex(0x81c784)
				}
				evWidgets = append(evWidgets, basic.Text{
					Content: fmt.Sprintf("t%d [%s] %s", ev.Tick, ev.Room, ev.Message),
					Style:   th.Text.Caption.WithColor(evCol),
				})
			}
			lines = append(lines, basic.Container{
				Color:   th.Color.Canvas,
				Padding: geom.All(theme.Space8),
				Radius:  th.Radius.Control,
				Border:  paint.Stroke{Width: 1, Color: th.Color.Hair},
				Child: basic.Column{
					Cross:    layout.CrossStretch,
					Spacing:  2,
					Children: evWidgets,
				},
			})
		}

		if logs := s.localRunner.Logs(); len(logs) > 0 {
			const maxLines = 6
			if len(logs) > maxLines {
				logs = logs[len(logs)-maxLines:]
			}
			logWidgets := make([]core.Widget, 0, len(logs)+1)
			logWidgets = append(logWidgets, basic.Text{
				Content: "Console",
				Style:   th.Text.Body.WithColor(th.Color.Accent),
			})
			for _, line := range logs {
				logWidgets = append(logWidgets, basic.Text{
					Content: line,
					Style:   th.Text.Caption.WithColor(th.Color.Ink2),
				})
			}
			lines = append(lines, basic.Container{
				Color:   th.Color.Canvas,
				Padding: geom.All(theme.Space8),
				Radius:  th.Radius.Control,
				Border:  paint.Stroke{Width: 1, Color: th.Color.Hair},
				Child: basic.Column{
					Cross:    layout.CrossStretch,
					Spacing:  2,
					Children: logWidgets,
				},
			})
		}
	}

	return basic.Column{
		Cross:    layout.CrossStretch,
		Spacing:  theme.Space8,
		Children: lines,
	}
}

func (s *viewerState) buildObjectCard(obj screeps.RoomObject, users map[string]string, gameTime int64, creepMemJSON string, trailing core.Widget, th *theme.Theme) core.Widget {
	card := entityCard{details: describeEntity(obj, gameTime), users: users, trailing: trailing, th: th}
	if card.details.creep && s.localRunner != nil {
		open := s.openMemoryID == obj.ID
		card.memory = propertyInspector{title: "Memory", path: fmt.Sprintf("Memory.creeps[%q]", obj.Name), raw: creepMemJSON, first: []string{"role", "room", "targetRoom"}, open: open, th: th, toggle: func() {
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
	if s.cam.SelectedX < 0 || s.cam.SelectedY < 0 {
		return nil
	}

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

	rows := []core.Widget{
		basic.Row{
			Cross: layout.CrossCenter,
			Children: []core.Widget{
				basic.Expanded{
					Child: basic.Text{
						Content: fmt.Sprintf("Location %s (%d, %d)", s.snap.Room, s.cam.SelectedX, s.cam.SelectedY),
						Style:   th.Text.Body.WithColor(colTextBright),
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
			Style:   th.Text.Caption.WithColor(colTextMuted),
		},
	}

	if len(tileObjs) > 0 {
		if s.selectedStackIdx < 0 || s.selectedStackIdx >= len(tileObjs) {
			s.selectedStackIdx = 0
		}
		if len(tileObjs) > 1 {
			rows = append(rows,
				basic.Container{Color: colBorderDim, Height: 1},
				basic.Text{
					Content: "Entities on tile (Tab to cycle):",
					Style:   th.Text.Caption.WithSize(10.5).WithColor(colTextMuted),
				},
			)
			var tabs []core.Widget
			for idx, obj := range tileObjs {
				i := idx
				lbl := obj.Type
				if obj.Name != "" {
					lbl = obj.Name
				}
				activeTab := i == s.selectedStackIdx
				bg := colPillIdleBg
				bd := colPillIdleBd
				fg := colTextBright
				if activeTab {
					bg = colPillActBg
					bd = colPillActBd
					fg = geom.Hex(0xffffff)
				}
				tabChildren := make([]core.Widget, 0, 2)
				if ico := entityIconWidget(obj, 13); ico != nil {
					tabChildren = append(tabChildren, ico)
				}
				tabChildren = append(tabChildren, basic.Text{
					Content: lbl,
					Style:   th.Text.Caption.WithColor(fg),
				})
				tabs = append(tabs, interact.GestureDetector{
					OnTap: func() {
						s.SetState(func() { s.selectedStackIdx = i })
					},
					Child: basic.Container{
						Color:   bg,
						Padding: geom.Symmetric(8, 4),
						Radius:  5,
						Border:  paint.Stroke{Width: 1, Color: bd},
						Child: basic.Row{
							Size:     layout.MainMin,
							Cross:    layout.CrossCenter,
							Spacing:  5,
							Children: tabChildren,
						},
					},
				})
			}
			rows = append(rows, basic.Wrap{
				Spacing:    4,
				RunSpacing: 4,
				Children:   tabs,
			})
		}

		selObj := tileObjs[s.selectedStackIdx]
		var followToggle core.Widget
		if selObj.Type == "creep" || selObj.Type == "powerCreep" {
			following := s.followCam && s.cam.FollowID == selObj.ID
			tip := "Follow creep"
			bg := colPillIdleBg
			bd := colPillIdleBd
			fg := colTextMuted
			if following {
				tip = "Following creep (click to unfollow)"
				bg = colPillActBg
				bd = colPillActBd
				fg = geom.Hex(0xffffff)
			}
			targetID := selObj.ID
			followToggle = overlay.Tooltip{
				Message: tip,
				Child: interact.GestureDetector{
					OnTap: func() {
						s.SetState(func() {
							if s.followCam && s.cam.FollowID == targetID {
								s.followCam = false
							} else {
								s.cam.FollowID = targetID
								s.followCam = true
							}
						})
					},
					Child: basic.SizedBox{
						Width:  26,
						Height: 26,
						Child: basic.Container{
							Color:  bg,
							Radius: 5,
							Border: paint.Stroke{Width: 1, Color: bd},
							Child: basic.Align{
								Alignment: layout.AlignCenter,
								Child: basic.SizedBox{
									Width:  16,
									Height: 16,
									Child:  control.CustomPaint{Painter: strokedEventIconPainter{path: sbIconEye, color: fg}},
								},
							},
						},
					},
				},
			}
		}
		var creepMem string
		if s.localRunner != nil && (selObj.Type == "creep" || selObj.Type == "powerCreep") {
			creepMem = s.localRunner.CreepMemoryJSON(selObj.User, selObj.Name)
		}
		rows = append(rows, s.buildObjectCard(selObj, s.snap.Users, s.snap.GameTime, creepMem, followToggle, th))
	} else {
		rows = append(rows, basic.Text{
			Content: "Empty tile.",
			Style:   th.Text.Caption.WithColor(colTextMuted),
		})
	}

	return basic.SizedBox{
		Width: 312,
		Child: basic.Container{
			Color:   colPanelBg,
			Padding: geom.All(10),
			Radius:  8,
			Border:  paint.Stroke{Width: 1, Color: colBorderFocus},
			Child: basic.Column{
				Size:     layout.MainMin,
				Cross:    layout.CrossStretch,
				Spacing:  6,
				Children: rows,
			},
		},
	}
}

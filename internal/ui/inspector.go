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
	if act := formatActionLog(top); act != "" {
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
	// 1. Static Identity & Specs
	headerIcon := entityIconBadge(obj, 26, 16)
	if headerIcon == nil {
		headerIcon = basic.Container{
			Color:   objectBadgeColor(obj.Type),
			Padding: geom.Symmetric(6, 2),
			Radius:  th.Radius.Control,
			Child: basic.Text{
				Content: strings.ToUpper(obj.Type),
				Style:   th.Text.Caption.WithColor(geom.Hex(0x0f1216)),
			},
		}
	}
	headerRowChildren := []core.Widget{
		headerIcon,
		basic.Expanded{
			Child: basic.Column{
				Size:    layout.MainMin,
				Cross:   layout.CrossStart,
				Spacing: 1,
				Children: []core.Widget{
					basic.Text{
						Content: func() string {
							if obj.Name != "" {
								return obj.Name
							}
							return obj.ID
						}(),
						Style: th.Text.Body.WithWeight(600).WithColor(th.Color.Ink),
					},
					basic.Text{
						Content: obj.Type,
						Style:   th.Text.Caption.WithSize(10).WithColor(th.Color.Ink2),
					},
				},
			},
		},
	}
	if obj.User != "" {
		owner := obj.User
		if u, ok := users[obj.User]; ok {
			owner = u
		}
		headerRowChildren = append(headerRowChildren, basic.Container{
			Color:   geom.Hex(0x111c2b),
			Padding: geom.Symmetric(7, 3),
			Radius:  5,
			Border:  paint.Stroke{Width: 1, Color: geom.Hex(0x2a3f5c)},
			Child: basic.Text{
				Content: owner,
				Style:   th.Text.Caption.WithSize(10.5).WithColor(geom.Hex(0xe2e8f0)),
			},
		})
	}
	if trailing != nil {
		headerRowChildren = append(headerRowChildren, trailing)
	}
	staticRows := []core.Widget{
		basic.Row{
			Cross:    layout.CrossCenter,
			Spacing:  6,
			Children: headerRowChildren,
		},
	}
	if obj.Type == "controller" {
		staticRows = append(staticRows, basic.Text{
			Content: fmt.Sprintf("Level: RCL %d", obj.Level),
			Style:   th.Text.Caption.WithColor(th.Color.Ink2),
		})
	}
	if obj.Type == "mineral" {
		if mt, ok := obj.Raw["mineralType"].(string); ok {
			staticRows = append(staticRows, basic.Text{
				Content: "Type: " + mt,
				Style:   th.Text.Caption.WithColor(th.Color.Ink2),
			})
		}
	}

	var carryParts int
	var bodyWidget core.Widget
	if (obj.Type == "creep" || obj.Type == "powerCreep") && obj.Raw != nil {
		if body, ok := obj.Raw["body"].([]any); ok && len(body) > 0 {
			for _, item := range body {
				if m, ok := item.(map[string]any); ok {
					if t, ok := m["type"].(string); ok && t == "carry" {
						carryParts++
					}
				}
			}
			ttl := -1
			if ageAt, ok := intField(obj.Raw, "ageTime"); ok && gameTime > 0 {
				ttl = max(0, ageAt-int(gameTime))
			}
			bodyWidget = bodyPartsGraph(body, ttl, th)
		}
	}

	// 2. Dynamic Live Telemetry (uniform metric bars)
	var dynRows []core.Widget

	isCreep := obj.Type == "creep" || obj.Type == "powerCreep"
	if isCreep && obj.HitsMax > 0 {
		dynRows = append(dynRows, creepGauge("HP", fmt.Sprintf("%d / %d", obj.Hits, obj.HitsMax), obj.Hits, obj.HitsMax, geom.Hex(0x4ade80), th))
	} else if obj.HitsMax > 0 {
		dynRows = append(dynRows, metricBar(fmt.Sprintf("HP  %d / %d", obj.Hits, obj.HitsMax), obj.Hits, obj.HitsMax, geom.Hex(0x4ade80), th))
	}

	switch obj.Type {
	case "controller":
		if p, ok := intField(obj.Raw, "progress"); ok {
			if pt, ok2 := intField(obj.Raw, "progressTotal"); ok2 && pt > 0 {
				dynRows = append(dynRows, metricBar(fmt.Sprintf("Progress  %d / %d", p, pt), p, pt, geom.Hex(0x26a69a), th))
			}
		}
		if dg, ok := intField(obj.Raw, "downgradeTime"); ok && gameTime > 0 {
			rem := max(0, dg-int(gameTime))
			dynRows = append(dynRows, metricBar(fmt.Sprintf("Downgrade  %d ticks", rem), rem, 20000, geom.Hex(0x78909c), th))
		}
		if sm, ok := intField(obj.Raw, "safeMode"); ok && int64(sm) > gameTime {
			rem := sm - int(gameTime)
			dynRows = append(dynRows, metricBar(fmt.Sprintf("Safe Mode  %d ticks", rem), rem, 20000, geom.Hex(0x66bb6a), th))
		} else if smAvail, ok := intField(obj.Raw, "safeModeAvailable"); ok {
			dynRows = append(dynRows, basic.Text{
				Content: fmt.Sprintf("Safe Mode Available: %d", smAvail),
				Style:   th.Text.Caption.WithColor(th.Color.Ink2),
			})
		}
		if resUser, ok := obj.Raw["reservationUser"].(string); ok && resUser != "" {
			if resEnd, ok2 := intField(obj.Raw, "reservationEndTime"); ok2 && int64(resEnd) > gameTime {
				resOwner := resUser
				if u, ok3 := users[resUser]; ok3 && u != "" {
					resOwner = u
				}
				rem := resEnd - int(gameTime)
				dynRows = append(dynRows, metricBar(fmt.Sprintf("Reserved (%s)  %d ticks", resOwner, rem), rem, 5000, geom.Hex(0x26c6da), th))
			}
		}
		if ub, ok := intField(obj.Raw, "upgradeBlocked"); ok && int64(ub) > gameTime {
			dynRows = append(dynRows, basic.Text{
				Content: fmt.Sprintf("Upgrade Blocked: %d ticks", ub-int(gameTime)),
				Style:   th.Text.Caption.WithColor(geom.Hex(0xff5252)),
			})
		}
	case "source":
		cap, _ := intField(obj.Raw, "energyCapacity")
		if cap > 0 {
			dynRows = append(dynRows, metricBar(fmt.Sprintf("Energy  %d / %d", obj.Energy, cap), obj.Energy, cap, geom.Hex(0xffca28), th))
		}
		if regenAt, ok := intField(obj.Raw, "nextRegenerationTime"); ok && gameTime > 0 {
			rem := max(0, regenAt-int(gameTime))
			dynRows = append(dynRows, metricBar(fmt.Sprintf("Regen  %d ticks", rem), 300-min(300, rem), 300, geom.Hex(0xffa726), th))
		}
	case "mineral":
		if amt, ok := intField(obj.Raw, "mineralAmount"); ok {
			dynRows = append(dynRows, metricBar(fmt.Sprintf("Amount  %d", amt), amt, 100000, geom.Hex(0x4dd0e1), th))
		}
	case "spawn":
		if len(obj.Spawning) > 0 {
			name, _ := obj.Spawning["name"].(string)
			need, _ := intField(obj.Spawning, "needTime")
			spawnAt, _ := intField(obj.Spawning, "spawnTime")
			rem := max(0, spawnAt-int(gameTime))
			done := max(0, need-rem)
			dynRows = append(dynRows, metricBar(fmt.Sprintf("Spawning  %s (%d/%d)", name, done, need), done, max(1, need), geom.Hex(0x38bdf8), th))
		}
	case "creep", "powerCreep":
		fat, _ := intField(obj.Raw, "fatigue")
		dynRows = append(dynRows, creepGauge("Fatigue", fmt.Sprint(fat), fat, 50, geom.Hex(0xffa726), th))
	}

	cap := storeCapacity(obj, carryParts)
	if cap > 0 || len(obj.Store) > 0 {
		var used int
		var contents []string
		for k := range obj.Store {
			n, _ := intField(obj.Store, k)
			used += n
			if n > 0 {
				contents = append(contents, fmt.Sprintf("%s: %d", k, n))
			}
		}
		sort.Strings(contents)
		detail := strings.Join(contents, ", ")
		if detail == "" {
			detail = "Empty"
		}
		value := fmt.Sprint(used)
		if cap > 0 {
			value = fmt.Sprintf("%d / %d", used, cap)
		}
		if isCreep {
			dynRows = append(dynRows, creepGauge("Store", value, used, cap, geom.Hex(0xffe082), th))
		} else {
			dynRows = append(dynRows, metricBar("Store  "+value, used, cap, geom.Hex(0xffe082), th))
		}
		dynRows = append(dynRows, overlay.Tooltip{Message: detail, Child: basic.Text{Content: detail, Style: th.Text.Caption.WithColor(colTextMuted).WithMaxLines(1)}})
	}
	if bodyWidget != nil {
		dynRows = append(dynRows, inspectorSection(bodyWidget))
	}
	if isCreep {
		act := formatActionLog(obj)
		if act == "" {
			act = "No action logged"
		}
		{
			actVal := strings.TrimPrefix(act, "Action: ")
			dynRows = append(dynRows, inspectorSection(basic.Row{
				Size:    layout.MainMin,
				Cross:   layout.CrossCenter,
				Spacing: 5,
				Children: []core.Widget{
					basic.SizedBox{
						Width:  14,
						Height: 14,
						Child:  control.CustomPaint{Painter: strokedEventIconPainter{path: sbIconTarget, color: colCyan}},
					},
					basic.Text{
						Content: "Action:",
						Style:   th.Text.Caption.WithColor(colTextMuted),
					},
					basic.Expanded{
						Child: basic.Text{
							Content: actVal,
							Style:   th.Text.Caption.WithColor(colCyan).WithMaxLines(1),
						},
					},
				},
			}))
		}
		if s.localRunner != nil {
			open := s.openMemoryID == obj.ID
			dynRows = append(dynRows, inspectorSection(propertyInspector{title: "Memory", path: fmt.Sprintf("Memory.creeps[%q]", obj.Name), raw: creepMemJSON,
				first: []string{"role", "room", "targetRoom"}, open: open, th: th, toggle: func() {
					s.SetState(func() {
						if open {
							s.openMemoryID = ""
						} else {
							s.openMemoryID = obj.ID
						}
					})
				},
			}))
		}
	}

	if decayAt, ok := intField(obj.Raw, "nextDecayTime"); ok && gameTime > 0 {
		rem := max(0, decayAt-int(gameTime))
		dynRows = append(dynRows, metricBar(fmt.Sprintf("Decay  %d ticks", rem), rem, 1000, geom.Hex(0x90a4ae), th))
	}

	children := append([]core.Widget{}, staticRows...)
	if len(dynRows) > 0 {
		children = append(children, basic.Container{
			Color: th.Color.Hair,
			Child: basic.SizedBox{Height: 1},
		})
		children = append(children, dynRows...)
	}

	return basic.Container{
		Color:   th.Color.Canvas,
		Padding: geom.All(theme.Space8),
		Radius:  th.Radius.Control,
		Border:  paint.Stroke{Width: 1, Color: th.Color.Hair},
		Child: basic.Column{
			Size:     layout.MainMin,
			Cross:    layout.CrossStretch,
			Spacing:  theme.Space4,
			Children: children,
		},
	}
}

// Section boundaries get an extra 4 logical pixels beyond the normal row gap.
func inspectorSection(child core.Widget) core.Widget {
	return basic.Container{Padding: layout.Insets{Top: theme.Space4}, Child: child}
}

func bodyPartLetter(typ string) (string, geom.Color) {
	switch typ {
	case "tough":
		return "T", geom.Hex(0x111827)
	case "work":
		return "W", geom.Hex(0x111827)
	case "carry":
		return "C", geom.Hex(0xffffff)
	case "move":
		return "M", geom.Hex(0x111827)
	case "attack":
		return "A", geom.Hex(0xffffff)
	case "ranged_attack":
		return "R", geom.Hex(0xffffff)
	case "heal":
		return "H", geom.Hex(0x111827)
	case "claim":
		return "K", geom.Hex(0xffffff)
	default:
		return "?", geom.Hex(0xffffff)
	}
}

func bodyPartsGraph(body []any, ttl int, th *theme.Theme) core.Widget {
	type partInfo struct {
		typ  string
		dead bool
	}
	parts := make([]partInfo, 0, len(body))
	for _, item := range body {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := m["type"].(string)
		dead := false
		if hits, ok := intField(m, "hits"); ok && hits <= 0 {
			dead = true
		}
		parts = append(parts, partInfo{typ: typ, dead: dead})
	}
	sort.SliceStable(parts, func(i, j int) bool {
		return bodyPartOrder(parts[i].typ) < bodyPartOrder(parts[j].typ)
	})

	var cells []core.Widget
	for _, p := range parts {
		col := bodyPartColor(p.typ)
		letter, fg := bodyPartLetter(p.typ)
		if p.dead {
			col.A = 0.25
			fg.A = 0.4
		}
		letterStyle := th.Text.Caption.WithSize(9.5).WithWeight(700).WithColor(fg)
		letterStyle.LineHeight = 1.0
		cells = append(cells, basic.SizedBox{
			Width:  16,
			Height: 16,
			Child: basic.Container{
				Color:   col,
				Radius:  3,
				Padding: layout.Insets{Bottom: 1},
				Child: basic.Align{
					Alignment: layout.AlignCenter,
					Child: basic.Text{
						Content: letter,
						Style:   letterStyle,
					},
				},
			},
		})
	}

	headerRow := []core.Widget{
		basic.Expanded{
			Child: basic.Text{
				Content: fmt.Sprintf("Body (%d parts)", len(cells)),
				Style:   th.Text.Caption.WithColor(colTextMuted),
			},
		},
	}
	if ttl >= 0 {
		headerRow = append(headerRow, basic.Text{
			Content: fmt.Sprintf("TTL %d", ttl),
			Style:   th.Text.Caption.WithColor(colTextMuted),
		})
	}

	return basic.Column{
		Size:    layout.MainMin,
		Cross:   layout.CrossStretch,
		Spacing: 5,
		Children: []core.Widget{
			basic.Row{
				Cross:    layout.CrossCenter,
				Children: headerRow,
			},
			basic.Wrap{
				Spacing:    3,
				RunSpacing: 3,
				Children:   cells,
			},
		},
	}
}

func bodyPartOrder(typ string) int {
	switch typ {
	case "work":
		return 0
	case "carry":
		return 1
	case "move":
		return 2
	case "attack":
		return 3
	case "ranged_attack":
		return 4
	case "heal":
		return 5
	case "claim":
		return 6
	case "tough":
		return 7
	default:
		return 8
	}
}

func bodyPartColor(typ string) geom.Color {
	switch typ {
	case "work":
		return geom.Hex(0xffe56d)
	case "carry":
		return geom.Hex(0x90a4ae)
	case "move":
		return geom.Hex(0x4fc3f7)
	case "attack":
		return geom.Hex(0xef5350)
	case "ranged_attack":
		return geom.Hex(0x5c6bc0)
	case "heal":
		return geom.Hex(0x66bb6a)
	case "claim":
		return geom.Hex(0xab47bc)
	case "tough":
		return geom.Hex(0xeceff1)
	default:
		return geom.Hex(0xb0bec5)
	}
}

func storeCapacity(obj screeps.RoomObject, carryParts int) int {
	if obj.Raw != nil {
		if sc, ok := obj.Raw["storeCapacityResource"].(map[string]any); ok {
			if e, ok := sc["energy"].(float64); ok && e > 0 {
				return int(e)
			}
		}
		if sc, ok := intField(obj.Raw, "storeCapacity"); ok && sc > 0 {
			return sc
		}
	}
	if obj.Type == "creep" && carryParts > 0 {
		return carryParts * 50
	}
	return 0
}

// Match the three columns across gauges even when a value crosses a digit boundary.
func creepGauge(label, value string, val, capacity int, fill geom.Color, th *theme.Theme) core.Widget {
	const width = 104
	ratio := geom.Clamp32(float32(val)/float32(max(1, capacity)), 0, 1)
	ink := colTextBright
	if val == 0 {
		ink = colTextMuted
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
		basic.SizedBox{Width: 44, Child: basic.Text{Content: label, Style: th.Text.Caption.WithColor(colTextMuted)}},
		basic.SizedBox{Width: width, Height: 7, Child: basic.Container{Color: geom.Hex(0x1b2636), Radius: 3.5, Child: basic.Align{Alignment: layout.AlignCenterLeft, Child: basic.SizedBox{Width: width * ratio, Height: 7, Child: basic.Container{Color: fill, Radius: 3.5}}}}},
		basic.Expanded{Child: basic.Align{Alignment: layout.AlignCenterRight, Child: basic.Text{Content: value, Style: th.Text.Caption.WithColor(ink).WithMaxLines(1)}}},
	}}
}

func metricBar(label string, val, maxVal int, fill geom.Color, th *theme.Theme) core.Widget {
	ratio := float32(0)
	if maxVal > 0 {
		ratio = geom.Clamp32(float32(val)/float32(maxVal), 0, 1)
	}
	const barW = float32(274)
	var header core.Widget
	if left, right, ok := strings.Cut(label, "  "); ok {
		header = basic.Row{
			Cross: layout.CrossCenter,
			Children: []core.Widget{
				basic.Expanded{
					Child: basic.Text{Content: left, Style: th.Text.Caption.WithColor(colTextMuted)},
				},
				basic.Text{Content: right, Style: th.Text.Caption.WithColor(colTextBright)},
			},
		}
	} else {
		header = basic.Text{Content: label, Style: th.Text.Caption.WithColor(colTextBright)}
	}
	return basic.Column{
		Size:    layout.MainMin,
		Cross:   layout.CrossStretch,
		Spacing: 3,
		Children: []core.Widget{
			header,
			basic.Container{
				Color:  geom.Hex(0x1b2636),
				Radius: 3.5,
				Child: basic.Align{
					Alignment: layout.AlignCenterLeft,
					Child: basic.SizedBox{
						Width:  barW * ratio,
						Height: 7,
						Child:  basic.Container{Color: fill, Radius: 3.5},
					},
				},
			},
		},
	}
}

func objectBadgeColor(typ string) geom.Color {
	switch typ {
	case "spawn":
		return geom.Hex(0x66bb6a)
	case "creep", "powerCreep":
		return geom.Hex(0x42a5f5)
	case "controller":
		return geom.Hex(0x80cbc4)
	case "source":
		return geom.Hex(0xffd54f)
	case "mineral":
		return geom.Hex(0x4dd0e1)
	case "tower":
		return geom.Hex(0xef5350)
	case "extension":
		return geom.Hex(0xffee58)
	case "storage", "terminal", "factory":
		return geom.Hex(0xab47bc)
	default:
		return geom.Hex(0xb0bec5)
	}
}

func intField(raw map[string]any, key string) (int, bool) {
	if raw == nil {
		return 0, false
	}
	v, ok := raw[key].(float64)
	return int(v), ok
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

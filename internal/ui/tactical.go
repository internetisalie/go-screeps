package ui

import (
	"fmt"
	"go-screeps/internal/ui/icons"
	"math"
	"strings"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

func (s *viewerState) buildSB1(th *theme.Theme) core.Widget {
	topBar := s.buildEmpireBar(th)
	viewport := s.buildSB1Viewport(th)

	var mainColChildren []core.Widget
	if !s.zenMode {
		mainColChildren = append(mainColChildren, s.buildControlStrip(th), s.buildLayersStrip(th))
	}
	mainColChildren = append(mainColChildren, basic.Expanded{Child: viewport})
	if !s.zenMode {
		mainColChildren = append(mainColChildren, s.buildHintBar(th))
	}
	mainCol := basic.Column{
		Cross:    layout.CrossStretch,
		Children: mainColChildren,
	}

	var bodyChildren []core.Widget
	if !s.zenMode {
		bodyChildren = append(bodyChildren, s.buildLeftSidebar(th))
	}
	bodyChildren = append(bodyChildren, basic.Expanded{Child: mainCol})

	return basic.Container{
		Color: colBgDeep,
		Child: basic.Column{
			Cross: layout.CrossStretch,
			Children: []core.Widget{
				topBar,
				basic.Expanded{
					Child: basic.Row{
						Cross:    layout.CrossStretch,
						Children: bodyChildren,
					},
				},
			},
		},
	}
}

// Row 1: Empire Telemetry Bar (Room pill, Tick, live t/s, GCL progress bar, Colonies/Rooms/Creeps, Room Jump).
func (s *viewerState) buildEmpireBar(th *theme.Theme) core.Widget {
	tps := 0.0
	if s.tickPeriod > 0 {
		tps = 1.0 / s.tickPeriod.Seconds()
	}
	tpsText := fmt.Sprintf("%.0f t/s", tps)
	tpsBg := geom.Hex(0x112b20)
	tpsBd := geom.Hex(0x226646)
	tpsFg := colGreen
	if s.localRunner != nil && s.localRunner.Paused() {
		tpsText = "PAUSED"
		tpsBg = geom.Hex(0x2b2212)
		tpsBd = geom.Hex(0x7c5c1f)
		tpsFg = colAmber
	}

	children := []core.Widget{
		basic.Container{
			Color:   geom.Hex(0x14263d),
			Padding: geom.Symmetric(8, 3),
			Radius:  5,
			Border:  paint.Stroke{Width: 1, Color: colBorderFocus},
			Child: basic.Text{
				Content: s.snap.Room,
				Style:   th.Text.Caption.WithColor(colCyan),
			},
		},
		basic.Text{
			Content: fmt.Sprintf("Tick %d", s.snap.GameTime),
			Style:   th.Text.Caption.WithColor(colTextBright),
		},
		basic.Container{
			Color:   tpsBg,
			Padding: geom.Symmetric(7, 2),
			Radius:  5,
			Border:  paint.Stroke{Width: 1, Color: tpsBd},
			Child: basic.Text{
				Content: tpsText,
				Style:   th.Text.Caption.WithColor(tpsFg),
			},
		},
	}

	if s.localRunner != nil {
		emp := s.localRunner.EmpireStats()
		ratio := float32(0)
		pct := 0
		if emp.GCLTotal > 0 {
			ratio = geom.Clamp32(float32(emp.GCLProgress)/float32(emp.GCLTotal), 0, 1)
			pct = int(ratio * 100)
		}
		const gclBarW = float32(84)
		gclBar := basic.SizedBox{
			Width:  gclBarW,
			Height: 7,
			Child: basic.Container{
				Color:  geom.Hex(0x1c293b),
				Radius: 3,
				Child: basic.Align{
					Alignment: layout.AlignCenterLeft,
					Child: basic.SizedBox{
						Width:  max(float32(3), gclBarW*ratio),
						Height: 7,
						Child:  basic.Container{Color: colCyan, Radius: 3},
					},
				},
			},
		}
		children = append(children,
			basic.Text{Content: fmt.Sprintf("GCL %d", emp.GCLLevel), Style: th.Text.Caption.WithColor(colTextBright)},
			gclBar,
			basic.Text{Content: fmt.Sprintf("%d%%", pct), Style: th.Text.Caption.WithColor(colTextMuted)},
			basic.Text{
				Content: fmt.Sprintf("•  Colonies %d   Rooms %d   Creeps %d", emp.Colonies, emp.Rooms, emp.Creeps),
				Style:   th.Text.Caption.WithColor(colTextMuted),
			},
		)
	}

	children = append(children,
		basic.Expanded{Child: basic.SizedBox{}},
		basic.SizedBox{
			Width: 74,
			Child: field.Input{
				Controller:  s.roomCtrl,
				Value:       s.initRoom,
				Label:       "Room",
				HideLabel:   true,
				Placeholder: "W9N7",
				OnSubmit:    func(val string) { s.switchRoom(val) },
			},
		},
		sbPill("Go", false, func() { s.switchRoom(s.roomCtrl.Text()) }, th),
	)
	if s.zenMode {
		children = append(children, sbPill("Exit Zen", true, func() {
			s.SetState(func() { s.zenMode = false })
		}, th))
	}

	return basic.Container{
		Color:   colBarBg,
		Padding: geom.Symmetric(10, 6),
		Border:  paint.Stroke{Width: 1, Color: colBorderDim},
		Child: basic.Row{
			Cross:    layout.CrossCenter,
			Spacing:  theme.Space8,
			Children: children,
		},
	}
}

// Row 2 (right of left sidebar): Pause, Step, segmented 1x..Max speed pills, Reset, Yaw, Zoom, Reset Cam, Zen (H).
func (s *viewerState) buildControlStrip(th *theme.Theme) core.Widget {
	var children []core.Widget

	if s.localRunner != nil {
		paused := s.localRunner.Paused()
		// Unified playback icon radio group: Pause | Play | Step
		children = append(children, sbRadioGroup(
			sbRadioIconItem(sbIconPause, "Pause (Space)", paused, func() {
				s.SetState(func() { s.localRunner.SetPaused(true) })
			}),
			sbRadioIconItem(sbIconPlay, "Play (Space)", !paused, func() {
				s.SetState(func() { s.localRunner.SetPaused(false) })
			}),
			sbRadioIconItem(sbIconStep, "Step +1 tick (.)", false, func() {
				s.localRunner.StepTick()
				s.SetState(func() { s.applySnapshot(s.provider.Snapshot()) })
				s.signal.Notify()
			}),
		))

		// Unified segmented speed radio group: 1x | 2x | 5x | 10x | 25x | Max
		var speedItems []core.Widget
		for idx, spd := range localSpeeds {
			i := idx
			sp := spd
			speedItems = append(speedItems, sbRadioTextItem(sp.label, s.speedIdx == i, func() {
				s.SetState(func() {
					s.speedIdx = i
					s.localRunner.SetTickPeriod(sp.period)
					s.tickPeriod = sp.period
				})
			}, th))
		}
		children = append(children, sbRadioGroup(speedItems...))

		// Reset icon button
		children = append(children, overlay.Tooltip{
			Message: "Reset simulation",
			Child: interact.GestureDetector{
				OnTap: func() {
					s.SetState(func() { s.startLocalSim(true) })
					s.signal.Notify()
				},
				Child: basic.Container{
					Color:   colPillIdleBg,
					Padding: geom.Symmetric(8, 5),
					Radius:  5,
					Border:  paint.Stroke{Width: 1, Color: colPillIdleBd},
					Child: basic.Icon{
						Path:  sbIconReset,
						Size:  14,
						Color: colTextBright,
						Label: "Reset simulation",
					},
				},
			},
		})
	}

	yawDeg := ((int(math.Round(float64(s.cam.YawRadians())*180/math.Pi)) % 360) + 360) % 360
	children = append(children,
		basic.Expanded{Child: basic.SizedBox{}},
		sbPill(fmt.Sprintf("Yaw %d°", yawDeg), false, func() {
			s.SetState(func() { s.cam.OrbitYaw(math.Pi / 2) })
			s.signal.Notify()
		}, th),
		sbPill(fmt.Sprintf("Zoom %.1fx", s.cam.Zoom), false, nil, th),
		sbPill("Reset Cam", false, func() {
			s.SetState(func() {
				yaw := s.cam.YawRadians()
				s.cam = iso.NewCamera()
				s.cam.SetYaw(yaw)
				s.cam.FitToSize(s.painter.LastSize)
			})
			s.signal.Notify()
		}, th),
		sbPill("Zen (H)", s.zenMode, func() {
			s.SetState(func() { s.zenMode = !s.zenMode })
		}, th),
	)

	return basic.Container{
		Color:   colBarBg,
		Padding: geom.Symmetric(10, 5),
		Border:  paint.Stroke{Width: 1, Color: colBorderDim},
		Child: basic.Row{
			Cross:    layout.CrossCenter,
			Spacing:  theme.Space8,
			Children: children,
		},
	}
}

// Row 3: Layers Bar (Visuals, Beams, HP Bars, Grid, Tower DPS).
func (s *viewerState) buildLayersStrip(th *theme.Theme) core.Widget {
	children := []core.Widget{
		basic.Text{Content: "Layers:", Style: th.Text.Caption.WithColor(colTextMuted)},
		sbPill("Visuals", s.painter.ShowVisuals, func() {
			s.SetState(func() { s.painter.ShowVisuals = !s.painter.ShowVisuals })
			s.signal.Notify()
		}, th),
		sbPill("Beams", !s.painter.HideBeams, func() {
			s.SetState(func() { s.painter.HideBeams = !s.painter.HideBeams })
			s.signal.Notify()
		}, th),
		sbPill("HP Bars", !s.painter.HideHPBars, func() {
			s.SetState(func() { s.painter.HideHPBars = !s.painter.HideHPBars })
			s.signal.Notify()
		}, th),
		sbPill("Grid", s.painter.ShowGrid, func() {
			s.SetState(func() { s.painter.ShowGrid = !s.painter.ShowGrid })
			s.signal.Notify()
		}, th),
		sbPill("Tower DPS", s.painter.ShowTowerDPS, func() {
			s.SetState(func() { s.painter.ShowTowerDPS = !s.painter.ShowTowerDPS })
			s.signal.Notify()
		}, th),
	}

	return basic.Container{
		Color:   colBgDeep,
		Padding: geom.Symmetric(10, 5),
		Border:  paint.Stroke{Width: 1, Color: colBorderDim},
		Child: basic.Row{
			Cross:    layout.CrossCenter,
			Spacing:  6,
			Children: children,
		},
	}
}

// Left Sidebar (276px): Colonies, collapsible Event Feed (Live), collapsible 5x5 Empire Minimap.
func (s *viewerState) buildLeftSidebar(th *theme.Theme) core.Widget {
	var sections []core.Widget

	// 1. Colonies section
	sections = append(sections, basic.Text{
		Content: "Colonies",
		Style:   th.Text.Body.WithWeight(600).WithColor(colTextBright),
	})
	if s.localRunner != nil {
		sums := s.localRunner.BotSummaries()
		if len(sums) == 0 {
			s.localRunner.RefreshSummaries()
			sums = s.localRunner.BotSummaries()
		}
		for idx, bs := range sums {
			sections = append(sections, s.buildSB1ColonyCard(bs, idx == 0, th))
		}
	} else {
		sections = append(sections, basic.Container{
			Color:   colCardBg,
			Padding: geom.All(8),
			Radius:  6,
			Border:  paint.Stroke{Width: 1, Color: colBorderDim},
			Child: basic.Text{
				Content: fmt.Sprintf("Remote Room %s (%d objs)", s.snap.Room, len(s.snap.Objects)),
				Style:   th.Text.Caption.WithColor(colTextMuted),
			},
		})
	}

	sections = append(sections, basic.Container{Color: colBorderDim, Height: 1})

	// 2. Event Feed (Live) — collapsible
	evArrow := "▾ "
	if s.collapseEvents {
		evArrow = "▸ "
	}
	sections = append(sections, interact.GestureDetector{
		OnTap: func() { s.SetState(func() { s.collapseEvents = !s.collapseEvents }) },
		Child: basic.Container{
			Padding: geom.Symmetric(2, 2),
			Child: basic.Text{
				Content: evArrow + "Event Feed (Live)",
				Style:   th.Text.Body.WithWeight(600).WithColor(colTextBright),
			},
		},
	})
	if !s.collapseEvents && s.localRunner != nil {
		events := s.localRunner.World().RecentEvents(6)
		var evRows []core.Widget
		for _, ev := range events {
			targetRoom := ev.Room
			evCol := colTextMuted
			var evIconWidget core.Widget
			if spec, ok := icons.Event(ev.Kind); ok {
				evCol = spec.Color
				evIconWidget = basic.SizedBox{
					Width:  14,
					Height: 14,
					Child:  control.CustomPaint{Painter: strokedEventIconPainter{path: spec.Path, color: spec.Color}},
				}
			} else {
				switch ev.Kind {
				case "danger":
					evCol = colRed
				case "combat":
					evCol = colAmber
				case "raid":
					evCol = geom.Hex(0xc084fc)
				case "rcl", "spawn":
					evCol = colGreen
				case "build":
					evCol = colCyan
				}
			}
			rowChildren := make([]core.Widget, 0, 3)
			if evIconWidget != nil {
				rowChildren = append(rowChildren, evIconWidget)
			}
			rowChildren = append(rowChildren,
				basic.Expanded{
					Child: basic.Text{
						Content: fmt.Sprintf("[%d] %s", ev.Tick, ev.Message),
						Style:   th.Text.Caption.WithMaxLines(1).WithColor(evCol),
					},
				},
				basic.Text{
					Content: "#" + ev.Room,
					Style:   th.Text.Caption.WithColor(colTextMuted),
				},
			)
			evRows = append(evRows, interact.GestureDetector{
				OnTap: func() {
					if targetRoom != "" {
						s.switchRoom(targetRoom)
					}
				},
				Child: basic.Container{
					Color:   colCardBg,
					Padding: geom.Symmetric(7, 4),
					Radius:  4,
					Border:  paint.Stroke{Width: 1, Color: colBorderDim},
					Child: basic.Row{
						Cross:    layout.CrossCenter,
						Spacing:  6,
						Children: rowChildren,
					},
				},
			})
		}
		if len(evRows) == 0 {
			evRows = append(evRows, basic.Text{
				Content: "No events yet.",
				Style:   th.Text.Caption.WithColor(colTextMuted),
			})
		}
		sections = append(sections, basic.Column{
			Size:     layout.MainMin,
			Cross:    layout.CrossStretch,
			Spacing:  3,
			Children: evRows,
		})
	}

	sections = append(sections, basic.Container{Color: colBorderDim, Height: 1})

	// 3. Minimap (Empire) — collapsible graphical 5x5 sector radar centered on s.snap.Room
	mmArrow := "▾ "
	if s.collapseMinimap {
		mmArrow = "▸ "
	}
	mmLabel := s.hoverMinimapRoom
	if mmLabel == "" {
		mmLabel = s.snap.Room
	}
	sections = append(sections, interact.GestureDetector{
		OnTap: func() { s.SetState(func() { s.collapseMinimap = !s.collapseMinimap }) },
		Child: basic.Container{
			Padding: geom.Symmetric(2, 2),
			Child: basic.Row{
				Cross: layout.CrossCenter,
				Children: []core.Widget{
					basic.Expanded{
						Child: basic.Text{
							Content: mmArrow + "Minimap (Empire)",
							Style:   th.Text.Body.WithWeight(600).WithColor(colTextBright),
						},
					},
					basic.Text{
						Content: mmLabel,
						Style:   th.Text.Caption.WithColor(colCyan),
					},
				},
			},
		},
	})
	if !s.collapseMinimap {
		sections = append(sections, s.buildSB1Minimap(th))
	}

	return basic.SizedBox{
		Width: 288,
		Child: basic.Container{
			Color:   colBarBg,
			Padding: geom.All(10),
			Border:  paint.Stroke{Width: 1, Color: colBorderDim},
			Child: basic.Scroll{
				Child: basic.Column{
					Size:     layout.MainMin,
					Cross:    layout.CrossStretch,
					Spacing:  theme.Space8,
					Children: sections,
				},
			},
		},
	}
}

// Viewport with edge neighbor-room pills, top-right Tower DPS legend, bottom-left Hover card, and bottom-right floating Selection card.
func (s *viewerState) buildSB1Viewport(th *theme.Theme) core.Widget {
	layers := []core.Widget{
		interact.MouseRegion{
			OnHover: func(pos geom.Offset) {
				if s.dragging || s.orbiting || s.painter.LastSize.W <= 0 {
					return
				}
				hitRoom, gx, gy, ok := s.cam.ScreenToWorldTile(pos, s.painter.LastSize, &s.snap, s.painter.Neighbors)
				if !ok || (hitRoom != "" && hitRoom != s.snap.Room) {
					gx, gy, hitRoom = -1, -1, ""
				}
				if gx != s.cam.HoverX || gy != s.cam.HoverY || hitRoom != s.hoverRoom {
					s.SetState(func() {
						s.cam.HoverX = gx
						s.cam.HoverY = gy
						s.hoverRoom = hitRoom
					})
					s.signal.Notify()
				}
			},
			OnExit: func() {
				if s.cam.HoverX >= 0 || s.cam.HoverY >= 0 {
					s.SetState(func() {
						s.cam.HoverX = -1
						s.cam.HoverY = -1
						s.hoverRoom = ""
					})
					s.signal.Notify()
				}
			},
			Child: interact.Listener{
				OnPointer: s.handlePointer,
				Child:     control.CustomPaint{Painter: s.painter, Repaint: &s.signal},
			},
		},
	}

	// Top-left subtle room watermark
	layers = append(layers, basic.Align{
		Alignment: layout.AlignTopLeft,
		Child: basic.Container{
			Padding: geom.All(12),
			Child: basic.Text{
				Content: s.snap.Room,
				Style:   th.Text.Title.WithColor(geom.Hex(0x475a75)),
			},
		},
	})

	// Top-right floating Tower DPS gradient legend card (when Tower DPS layer is on)
	if s.painter.ShowTowerDPS {
		layers = append(layers, basic.Align{
			Alignment: layout.AlignTopRight,
			Child: basic.Container{
				Padding: geom.All(12),
				Child: basic.Container{
					Color:   geom.Hex(0x1b141a),
					Padding: geom.All(8),
					Radius:  6,
					Border:  paint.Stroke{Width: 1, Color: geom.Hex(0x8c353d)},
					Child: basic.Column{
						Size:    layout.MainMin,
						Cross:   layout.CrossStart,
						Spacing: 4,
						Children: []core.Widget{
							basic.Text{
								Content: "Tower DPS: 600 (r≤5) → 150 (r≥20)",
								Style:   th.Text.Caption.WithColor(geom.Hex(0xfca5a5)),
							},
							basic.Row{
								Size:    layout.MainMin,
								Cross:   layout.CrossCenter,
								Spacing: 2,
								Children: []core.Widget{
									basic.SizedBox{Width: 44, Height: 6, Child: basic.Container{Color: geom.Hex(0xef5350), Radius: 2}},
									basic.SizedBox{Width: 44, Height: 6, Child: basic.Container{Color: geom.Hex(0xff9800), Radius: 2}},
									basic.SizedBox{Width: 44, Height: 6, Child: basic.Container{Color: geom.Hex(0xffca28), Radius: 2}},
									basic.SizedBox{Width: 44, Height: 6, Child: basic.Container{Color: geom.Hex(0x66bb6a), Radius: 2}},
								},
							},
							basic.Text{
								Content: "600       450       300       150",
								Style:   th.Text.Caption.WithColor(colTextMuted),
							},
						},
					},
				},
			},
		})
	}

	// 4 Directional Edge Room Navigation Pills aligned to the true isometric room edges (rotates with camera yaw).
	if !s.zenMode {
		cosY, sinY := s.cam.YawCosSin()
		compassArrow := func(sx, sy float32) string {
			ang := math.Atan2(float64(sy), float64(sx)) * 180 / math.Pi
			if ang < 0 {
				ang += 360
			}
			switch {
			case ang < 22.5 || ang >= 337.5:
				return "→"
			case ang < 67.5:
				return "↘"
			case ang < 112.5:
				return "↓"
			case ang < 157.5:
				return "↙"
			case ang < 202.5:
				return "←"
			case ang < 247.5:
				return "↖"
			case ang < 292.5:
				return "↑"
			default:
				return "↗"
			}
		}
		sz := s.painter.LastSize
		for _, dir := range [][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
			dx, dy := dir[0], dir[1]
			adj, ok := engine.AdjacentRoomName(s.snap.Room, dx, dy)
			if !ok {
				continue
			}
			// Project unit neighbor direction through camera yaw + isometric basis for compass arrow.
			rx := float32(dx)*cosY - float32(dy)*sinY
			ry := float32(dx)*sinY + float32(dy)*cosY
			sx := (rx - ry) * (iso.BaseW / 2)
			sy := (rx + ry) * (iso.BaseH / 2)

			var ax, ay float32
			if sz.W > 0 && sz.H > 0 {
				// Anchor directly on the corresponding cyan room border midpoint (just outside the edge).
				edgeX := float32(24.5) + float32(dx)*25.5
				edgeY := float32(24.5) + float32(dy)*25.5
				pt := s.cam.TileToScreen(edgeX, edgeY, sz)
				ax = geom.Clamp32(pt.X/sz.W, 0.03, 0.97)
				ay = geom.Clamp32(pt.Y/sz.H, 0.04, 0.96)
			} else {
				mag := float32(math.Hypot(float64(sx), float64(sy)))
				if mag <= 0 {
					continue
				}
				ax = geom.Clamp32(0.5+(sx/mag)*0.36, 0.04, 0.96)
				ay = geom.Clamp32(0.5+(sy/mag)*0.36, 0.04, 0.96)
			}
			arr := compassArrow(sx, sy)
			label := arr + " " + adj
			if sx > 0 {
				label = adj + " " + arr
			}
			target := adj
			layers = append(layers, basic.Align{
				Alignment: layout.Alignment{X: ax, Y: ay},
				Child: basic.Container{
					Padding: geom.All(4),
					Child:   sbPill(label, false, func() { s.switchRoom(target) }, th),
				},
			})
		}
	}

	// Bottom-left Hover Quick-Inspect Card (UC-3.1)
	if hoverCard := s.buildHoverCard(th); hoverCard != nil {
		layers = append(layers, basic.Align{
			Alignment: layout.AlignBottomLeft,
			Child: basic.Container{
				Padding: geom.All(12),
				Child:   hoverCard,
			},
		})
	}

	// Bottom-right Floating Dismissible Selection / Location Detail Card (SB-1 + SB-2)
	if selCard := s.buildFloatingSelectionCard(th); selCard != nil {
		layers = append(layers, basic.Align{
			Alignment: layout.AlignBottomRight,
			Child: basic.Container{
				Padding: geom.All(12),
				Child:   selCard,
			},
		})
	}

	return basic.Stack{Children: layers}
}

// Bottom Hotkey Hint Strip matching SB-1.jpg.
func (s *viewerState) buildHintBar(th *theme.Theme) core.Widget {
	return basic.Container{
		Color:   colBarBg,
		Padding: geom.Symmetric(10, 4),
		Border:  paint.Stroke{Width: 1, Color: colBorderDim},
		Child: basic.Row{
			Cross:   layout.CrossCenter,
			Spacing: theme.Space12,
			Children: []core.Widget{
				basic.Text{
					Content: "Drag: Pan   •   Wheel: Zoom   •   Right-Drag: Orbit   •   Click: Inspect   •   Zen: H",
					Style:   th.Text.Caption.WithColor(colTextMuted),
				},
				basic.Expanded{Child: basic.SizedBox{}},
				basic.Text{
					Content: strings.TrimSpace(s.snap.Status),
					Style:   th.Text.Caption.WithColor(colTextMuted),
				},
			},
		},
	}
}

package ui

import (
	"fmt"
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
	sty := styleOf(th)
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
		Color: sty.Surface.Background,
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
	sty := styleOf(th)
	tps := 0.0
	if s.motion.tickPeriod > 0 {
		tps = 1.0 / s.motion.tickPeriod.Seconds()
	}
	tpsText := fmt.Sprintf("%.0f t/s", tps)
	tpsBg := sty.Playback.Running
	tpsBd := sty.Playback.RunningBorder
	tpsFg := sty.Status.Success
	if s.session.localRunner != nil && s.session.localRunner.Paused() {
		tpsText = "PAUSED"
		tpsBg = sty.Playback.Paused
		tpsBd = sty.Playback.PausedBorder
		tpsFg = sty.Status.Warning
	}

	children := []core.Widget{
		basic.Container{
			Color:   sty.Surface.RoomBadge,
			Padding: geom.Symmetric(8, 3),
			Radius:  5,
			Border:  paint.Stroke{Width: 1, Color: sty.Surface.Focus},
			Child: basic.Text{
				Content: s.snap.Room,
				Style:   th.Text.Caption.WithColor(sty.Status.Accent),
			},
		},
		basic.Text{
			Content: fmt.Sprintf("Tick %d", s.snap.GameTime),
			Style:   th.Text.Caption.WithColor(sty.Text.Primary),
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

	if s.session.localRunner != nil {
		emp := s.session.localRunner.EmpireStats()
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
				Color:  sty.Gauge.Track,
				Radius: 3,
				Child: basic.Align{
					Alignment: layout.AlignCenterLeft,
					Child: basic.SizedBox{
						Width:  max(float32(3), gclBarW*ratio),
						Height: 7,
						Child:  basic.Container{Color: sty.Status.Accent, Radius: 3},
					},
				},
			},
		}
		children = append(children,
			basic.Text{Content: fmt.Sprintf("GCL %d", emp.GCLLevel), Style: th.Text.Caption.WithColor(sty.Text.Primary)},
			gclBar,
			basic.Text{Content: fmt.Sprintf("%d%%", pct), Style: th.Text.Caption.WithColor(sty.Text.Secondary)},
			basic.Text{
				Content: fmt.Sprintf("•  Colonies %d   Rooms %d   Creeps %d", emp.Colonies, emp.Rooms, emp.Creeps),
				Style:   th.Text.Caption.WithColor(sty.Text.Secondary),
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
		Color:   sty.Surface.Bar,
		Padding: geom.Symmetric(10, 6),
		Border:  paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Row{
			Cross:    layout.CrossCenter,
			Spacing:  theme.Space8,
			Children: children,
		},
	}
}

// Row 2 (right of left sidebar): Pause, Step, segmented 1x..Max speed pills, Reset, Yaw, Zoom, Reset Cam, Zen (H).
func (s *viewerState) buildControlStrip(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	var children []core.Widget

	if s.session.localRunner != nil {
		paused := s.session.localRunner.Paused()
		// Unified playback icon radio group: Pause | Play | Step
		children = append(children, sbRadioGroup(th,
			sbRadioIconItem(th, sbIconPause, "Pause (Space)", paused, func() {
				s.SetState(func() { s.session.localRunner.SetPaused(true) })
			}),
			sbRadioIconItem(th, sbIconPlay, "Play (Space)", !paused, func() {
				s.SetState(func() { s.session.localRunner.SetPaused(false) })
			}),
			sbRadioIconItem(th, sbIconStep, "Step +1 tick (.)", false, func() {
				s.session.localRunner.StepTick()
				s.SetState(func() { s.applySnapshot(s.session.provider.Snapshot()) })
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
					s.session.localRunner.SetTickPeriod(sp.period)
					s.motion.tickPeriod = sp.period
				})
			}, th))
		}
		children = append(children, sbRadioGroup(th, speedItems...))

		// Reset icon button
		children = append(children, overlay.Tooltip{
			Message: "Reset simulation",
			Child: interact.GestureDetector{
				OnTap: func() {
					s.SetState(func() { s.startLocalSim(true) })
					s.signal.Notify()
				},
				Child: basic.Container{
					Color:   sty.Control.Idle,
					Padding: geom.Symmetric(8, 5),
					Radius:  5,
					Border:  paint.Stroke{Width: 1, Color: sty.Control.IdleBorder},
					Child: basic.Icon{
						Path:  sbIconReset,
						Size:  14,
						Color: sty.Text.Primary,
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
		Color:   sty.Surface.Bar,
		Padding: geom.Symmetric(10, 5),
		Border:  paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Row{
			Cross:    layout.CrossCenter,
			Spacing:  theme.Space8,
			Children: children,
		},
	}
}

// Row 3: Layers Bar (Visuals, Beams, HP Bars, Grid, Tower DPS).
func (s *viewerState) buildLayersStrip(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	children := []core.Widget{
		basic.Text{Content: "Layers:", Style: th.Text.Caption.WithColor(sty.Text.Secondary)},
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
		Color:   sty.Surface.Background,
		Padding: geom.Symmetric(10, 5),
		Border:  paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Row{
			Cross:    layout.CrossCenter,
			Spacing:  6,
			Children: children,
		},
	}
}

// Left Sidebar (276px): Colonies, collapsible Event Feed (Live), collapsible 5x5 Empire Minimap.
func (s *viewerState) buildLeftSidebar(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	var sections []core.Widget

	// 1. Colonies section
	sections = append(sections, basic.Text{
		Content: "Colonies",
		Style:   th.Text.Body.WithWeight(600).WithColor(sty.Text.Primary),
	})
	if s.session.localRunner != nil {
		sums := s.session.localRunner.BotSummaries()
		if len(sums) == 0 {
			s.session.localRunner.RefreshSummaries()
			sums = s.session.localRunner.BotSummaries()
		}
		for idx, bs := range sums {
			sections = append(sections, colonyCard{summary: bs, primary: idx == 0, active: bs.HomeRoom != "" && bs.HomeRoom == s.snap.Room, onRoom: s.switchRoom, th: th})
		}
	} else {
		sections = append(sections, basic.Container{
			Color:   sty.Surface.Card,
			Padding: geom.All(8),
			Radius:  6,
			Border:  paint.Stroke{Width: 1, Color: sty.Surface.Border},
			Child: basic.Text{
				Content: fmt.Sprintf("Remote Room %s (%d objs)", s.snap.Room, len(s.snap.Objects)),
				Style:   th.Text.Caption.WithColor(sty.Text.Secondary),
			},
		})
	}

	sections = append(sections, basic.Container{Color: sty.Surface.Border, Height: 1})

	// 2. Event Feed (Live) — collapsible
	headingStyle := th.Text.Body.WithWeight(600).WithColor(sty.Text.Primary)
	sections = append(sections, basic.Container{Padding: geom.All(2), Child: disclosureHeader{
		title: "Event Feed (Live)", style: headingStyle, expanded: !s.collapseEvents,
		toggle: func() { s.SetState(func() { s.collapseEvents = !s.collapseEvents }) },
	}})
	if !s.collapseEvents && s.session.localRunner != nil {
		sections = append(sections, eventFeed{events: s.session.localRunner.World().RecentEvents(6), th: th, onSelect: func(ev engine.WorldEvent) {
			if ev.Room != "" {
				s.switchRoom(ev.Room)
			}
		}})
	}

	sections = append(sections, basic.Container{Color: sty.Surface.Border, Height: 1})

	// 3. Minimap (Empire) — collapsible graphical 5x5 sector radar centered on s.snap.Room
	mmLabel := s.hoverMinimapRoom
	if mmLabel == "" {
		mmLabel = s.snap.Room
	}
	sections = append(sections, basic.Container{Padding: geom.All(2), Child: disclosureHeader{
		title: "Minimap (Empire)", style: headingStyle, expanded: !s.collapseMinimap,
		toggle:   func() { s.SetState(func() { s.collapseMinimap = !s.collapseMinimap }) },
		trailing: basic.Text{Content: mmLabel, Style: th.Text.Caption.WithColor(sty.Status.Accent)},
	}})
	if !s.collapseMinimap {
		sections = append(sections, s.sidebarMinimap())
	}

	return basic.SizedBox{
		Width: 288,
		Child: basic.Container{
			Color:   sty.Surface.Bar,
			Padding: geom.All(10),
			Border:  paint.Stroke{Width: 1, Color: sty.Surface.Border},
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
	sty := styleOf(th)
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
				Style:   th.Text.Title.WithColor(sty.Text.Watermark),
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
					Color:   sty.Danger.Surface,
					Padding: geom.All(8),
					Radius:  6,
					Border:  paint.Stroke{Width: 1, Color: sty.Danger.Border},
					Child: basic.Column{
						Size:    layout.MainMin,
						Cross:   layout.CrossStart,
						Spacing: 4,
						Children: []core.Widget{
							basic.Text{
								Content: "Tower DPS: 600 (r≤5) → 150 (r≥20)",
								Style:   th.Text.Caption.WithColor(sty.Danger.Text),
							},
							basic.Row{
								Size:    layout.MainMin,
								Cross:   layout.CrossCenter,
								Spacing: 2,
								Children: []core.Widget{
									basic.SizedBox{Width: 44, Height: 6, Child: basic.Container{Color: sty.Danger.High, Radius: 2}},
									basic.SizedBox{Width: 44, Height: 6, Child: basic.Container{Color: sty.Danger.Medium, Radius: 2}},
									basic.SizedBox{Width: 44, Height: 6, Child: basic.Container{Color: sty.Danger.Low, Radius: 2}},
									basic.SizedBox{Width: 44, Height: 6, Child: basic.Container{Color: sty.Danger.Safe, Radius: 2}},
								},
							},
							basic.Text{
								Content: "600       450       300       150",
								Style:   th.Text.Caption.WithColor(sty.Text.Secondary),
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
	sty := styleOf(th)
	return basic.Container{
		Color:   sty.Surface.Bar,
		Padding: geom.Symmetric(10, 4),
		Border:  paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Row{
			Cross:   layout.CrossCenter,
			Spacing: theme.Space12,
			Children: []core.Widget{
				basic.Text{
					Content: "Drag: Pan   •   Wheel: Zoom   •   Right-Drag: Orbit   •   Click: Inspect   •   Zen: H",
					Style:   th.Text.Caption.WithColor(sty.Text.Secondary),
				},
				basic.Expanded{Child: basic.SizedBox{}},
				basic.Text{
					Content: strings.TrimSpace(s.snap.Status),
					Style:   th.Text.Caption.WithColor(sty.Text.Secondary),
				},
			},
		},
	}
}

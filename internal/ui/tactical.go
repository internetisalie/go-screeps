package ui

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/iso/shaders"
	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	gicons "github.com/bankai-tensei/gowaku/icons"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

func (s *worldPaneState) buildSB1(th *theme.Theme) core.Widget {
	sty := styleOf(th)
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
		Child: basic.Row{Cross: layout.CrossStretch, Children: bodyChildren},
	}
}

// Row 1: Empire Telemetry Bar (Room pill, Tick, live t/s, GCL progress bar, Colonies/Rooms/Creeps, page toolbar).
// Minimum widths of the empire bar's changing labels: "Tick 9999999",
// "999 t/s" or "PAUSED" in its badge, and "100%".
const (
	tickLabelWidth    = 76
	rateBadgeWidth    = 62
	percentLabelWidth = 32
)

func (s *viewerState) buildEmpireBar(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	// A local simulation shows the rate it achieves; a remote one, the
	// server's tick period.
	tps := 0.0
	if s.motion.tickPeriod > 0 {
		tps = 1.0 / s.motion.tickPeriod.Seconds()
	}
	tpsTip := "Requested tick rate"
	if runner := s.session.localRunner; runner != nil {
		tps = runner.MeasuredTPS(time.Now())
		tpsTip = "Measured tick rate · requested " + localSpeeds[s.speedIdx].label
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
		widgets.RoomTag(th, s.snap.Room),
		// The tick and rate change every tick; minimum widths give them room
		// to grow so the rest of the bar holds still.
		basic.ConstrainedBox{MinWidth: tickLabelWidth, Child: basic.Text{
			Content: fmt.Sprintf("Tick %d", s.snap.GameTime),
			Style:   th.Text.Caption.WithColor(sty.Text.Primary),
		}},
		overlay.Tooltip{Message: tpsTip, Child: basic.ConstrainedBox{MinWidth: rateBadgeWidth, Child: basic.Container{
			Color:   tpsBg,
			Padding: geom.Symmetric(7, 2),
			Radius:  5,
			Border:  paint.Stroke{Width: 1, Color: tpsBd},
			Child: basic.Center{Child: basic.Text{
				Content: tpsText,
				Style:   th.Text.Caption.WithColor(tpsFg),
			}},
		}}},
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
			basic.ConstrainedBox{MinWidth: percentLabelWidth, Child: widgets.Muted(th, fmt.Sprintf("%d%%", pct))},
			widgets.Muted(th, fmt.Sprintf("•  Colonies %d   Rooms %d   Creeps %d", emp.Colonies, emp.Rooms, emp.Creeps)),
		)
		if rates := energyRates(emp, th); rates != nil {
			children = append(children, rates)
		}
	}

	children = append(children, basic.Expanded{Child: basic.SizedBox{}})
	children = append(children, s.mainToolbar(th))
	if s.world.zenMode {
		children = append(children, sbPill("Exit Zen", true, func() {
			s.SetState(func() { s.world.zenMode = false })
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
func (s *worldPaneState) buildControlStrip(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	var children []core.Widget

	if s.session.localRunner != nil {
		paused := s.session.localRunner.Paused()
		// Step advances a paused simulation; while it plays there is
		// nothing to step, so the button is disabled.
		stepTip, step := "Step +1 tick (.)", s.stepTick
		if !paused {
			stepTip, step = "Step +1 tick (pause first)", nil
		}
		// Unified playback icon radio group: Pause | Play | Step
		children = append(children, sbRadioGroup(th,
			sbRadioIconItem(th, icons.Glyph("pause"), "Pause (Space)", paused, func() {
				s.update(func() { s.session.localRunner.SetPaused(true) })
			}),
			sbRadioIconItem(th, icons.Glyph("play"), "Play (Space)", !paused, func() {
				s.update(func() { s.session.localRunner.SetPaused(false) })
			}),
			sbRadioIconItem(th, icons.Glyph("step"), stepTip, false, step),
		))

		// Unified segmented speed radio group: 1x | 2x | 5x | 10x | 25x | Max
		var speedItems []core.Widget
		for idx, spd := range localSpeeds {
			i := idx
			sp := spd
			speedItems = append(speedItems, sbRadioTextItem(sp.label, s.speedIdx == i, func() {
				s.update(func() {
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
					s.update(s.Widget().reset)
					s.signal.Notify()
				},
				Child: basic.Container{
					Color:   sty.Control.Idle,
					Padding: geom.Symmetric(8, 5),
					Radius:  5,
					Border:  paint.Stroke{Width: 1, Color: sty.Control.IdleBorder},
					Child: basic.Icon{
						Path:  icons.Glyph("reset"),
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
			s.update(func() { s.cam.OrbitYaw(math.Pi / 2) })
			s.signal.Notify()
		}, th),
		sbPill(fmt.Sprintf("Zoom %.1fx", s.cam.Zoom), false, nil, th),
		sbPill("Reset Cam", false, func() {
			s.update(func() {
				yaw := s.cam.YawRadians()
				s.cam = iso.NewCamera()
				s.cam.SetYaw(yaw)
				s.cam.FitToSize(s.painter.LastSize)
			})
			s.signal.Notify()
		}, th),
		widgets.IconButton("Zen mode", "Zen mode: hide the panels (H)", icons.Glyph("fullscreen"), s.zenMode, s.toggleZen),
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

// Row 3: Layers Bar (Visuals, Blueprints, Speech, Borders, Beams, HP Bars, Grid, Tower DPS).
func (s *worldPaneState) buildLayersStrip(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	children := []core.Widget{
		widgets.Muted(th, "Layers:"),
		sbIconPill(icons.Glyph("visuals"), "Visuals", s.painter.ShowVisuals, func() {
			s.update(func() { s.painter.ShowVisuals = !s.painter.ShowVisuals })
			s.signal.Notify()
		}, th),
		sbIconPill(icons.Glyph("blueprint"), "Blueprints", !s.painter.HideBlueprints, func() {
			s.update(func() { s.painter.HideBlueprints = !s.painter.HideBlueprints; s.refreshBlueprints(true) })
			s.signal.Notify()
		}, th),
		sbIconPill(icons.Glyph("speech"), "Speech", !s.painter.HideSpeech, func() {
			s.update(func() { s.painter.HideSpeech = !s.painter.HideSpeech })
			s.signal.Notify()
		}, th),
		sbIconPill(icons.Glyph("borders"), "Borders", !s.painter.HideBorders, func() {
			s.update(func() { s.painter.HideBorders = !s.painter.HideBorders })
			s.signal.Notify()
		}, th),
		sbIconPill(icons.Glyph("beams"), "Beams", !s.painter.HideBeams, func() {
			s.update(func() { s.painter.HideBeams = !s.painter.HideBeams })
			s.signal.Notify()
		}, th),
		sbIconPill(icons.Glyph("hpbars"), "HP Bars", !s.painter.HideHPBars, func() {
			s.update(func() { s.painter.HideHPBars = !s.painter.HideHPBars })
			s.signal.Notify()
		}, th),
		sbIconPill(icons.Glyph("grid"), "Grid", s.painter.ShowGrid, func() {
			s.update(func() { s.painter.ShowGrid = !s.painter.ShowGrid })
			s.signal.Notify()
		}, th),
		sbIconPill(icons.Glyph("towerdps"), "Tower DPS", s.painter.ShowTowerDPS, func() {
			s.update(func() { s.painter.ShowTowerDPS = !s.painter.ShowTowerDPS })
			s.signal.Notify()
		}, th),
	}

	return basic.Container{
		Color:   sty.Surface.Background,
		Padding: geom.Symmetric(10, 5),
		Border:  paint.Stroke{Width: 1, Color: sty.Surface.Border},
		// Wraps to a second line in a narrow window rather than cutting pills off.
		Child: basic.Wrap{
			Cross:      layout.CrossCenter,
			Spacing:    6,
			RunSpacing: 4,
			Children:   children,
		},
	}
}

// buildLeftSidebar is the World page's 288px sidebar: the bot cards at their
// natural height, the Events feed filling what is left and scrolling
// inside itself, and the 5x5 Empire Minimap pinned to the bottom. Either of
// the last two collapses to its header; a collapsed feed leaves its space
// empty so the minimap stays at the bottom.
func (s *worldPaneState) buildLeftSidebar(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	var sections []core.Widget

	heading := "Room"
	if s.session.localRunner != nil {
		heading = "Bots"
	}
	sections = append(sections, basic.Text{
		Content: heading,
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
		sections = append(sections, widgets.Box(th, sty.Surface.Card, sty.Surface.Border, widgets.Muted(th, fmt.Sprintf("Remote Room %s (%d objs)", s.snap.Room, len(s.snap.Objects)))))
	}

	sections = append(sections, basic.Container{Color: sty.Surface.Border, Height: 1})

	// 2. Events — collapsible
	headingStyle := th.Text.Body.WithWeight(600).WithColor(sty.Text.Primary)
	showFeed := !s.collapseEvents && s.session.localRunner != nil
	var filter core.Widget
	if showFeed {
		filter = s.eventFilterBar(th) // on the header's line, to leave the feed the height
	}
	sections = append(sections, basic.Container{Padding: geom.All(2), Child: disclosureHeader{
		title: "Events", style: headingStyle, expanded: !s.collapseEvents,
		toggle:   func() { s.SetState(func() { s.collapseEvents = !s.collapseEvents }) },
		trailing: filter,
	}})
	var feed core.Widget = basic.SizedBox{}
	if showFeed {
		var events []engine.WorldEvent
		for _, ev := range s.session.localRunner.World().RecentEvents(0) {
			if s.eventFilter == "" || ev.Kind == s.eventFilter {
				events = append(events, ev)
			}
		}
		feed = eventFeed{events: events, th: th, onSelect: s.openEvent}
	}
	// Clipped: in a short window the feed may get no height at all, and must
	// not draw over the minimap.
	sections = append(sections, basic.Expanded{Child: basic.ClipRect{Child: feed}})

	sections = append(sections, basic.Container{Color: sty.Surface.Border, Height: 1})

	// 3. Minimap — collapsible graphical 5x5 sector radar centered on s.snap.Room
	sections = append(sections, basic.Container{Padding: geom.All(2), Child: disclosureHeader{
		title: "Minimap", style: headingStyle, expanded: !s.collapseMinimap,
		toggle:   func() { s.SetState(func() { s.collapseMinimap = !s.collapseMinimap }) },
		trailing: s.roomJump(),
	}})
	if bar := s.bookmarkBar(th); bar != nil {
		sections = append(sections, bar)
	}
	if !s.collapseMinimap {
		sections = append(sections, s.sidebarMinimap())
	}

	return basic.SizedBox{
		Width: 288,
		Child: basic.Container{
			Color:   sty.Surface.Bar,
			Padding: geom.All(10),
			Border:  paint.Stroke{Width: 1, Color: sty.Surface.Border},
			Child: basic.Column{
				Cross:    layout.CrossStretch,
				Spacing:  theme.Space8,
				Children: sections,
			},
		},
	}
}

// Viewport with edge neighbor-room pills, top-right Tower DPS legend, bottom-left Hover card, and bottom-right floating Selection card.
func (s *worldPaneState) buildSB1Viewport(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	layers := []core.Widget{s.worldSurface()}
	if !iso.ModelsReady() {
		return basic.Stack{Children: append(layers, s.loadingNotice(th))}
	}

	// Top-left subtle room watermark
	watermark := basic.Text{Content: s.snap.Room, Style: th.Text.Title.WithColor(sty.Text.Watermark)}
	layers = append(layers, viewportCorner(layout.AlignTopLeft, watermark))

	// Top-right floating Tower DPS gradient legend card (when Tower DPS layer is on)
	if s.painter.ShowTowerDPS {
		layers = append(layers, viewportCorner(layout.AlignTopRight, towerLegend{}))
	}

	// 4 Directional Edge Room Navigation Pills aligned to the true isometric room edges (rotates with camera yaw).
	if !s.zenMode {
		layers = append(layers, roomNavigation{room: s.snap.Room, cam: s.cam, size: s.painter.LastSize, selectRoom: s.switchRoom})
	}

	// Bottom-left Hover Quick-Inspect Card (UC-3.1)
	if hoverCard := s.buildHoverCard(th); hoverCard != nil {
		layers = append(layers, viewportCorner(layout.AlignBottomLeft, hoverCard))
	}

	// Bottom-right Floating Dismissible Selection / Location Detail Card (SB-1 + SB-2)
	if selCard := s.buildFloatingSelectionCard(th); selCard != nil {
		layers = append(layers, viewportCorner(layout.AlignBottomRight, selCard))
	}

	return basic.Stack{Children: layers}
}

// loadingNoticeDelay is how long the loading notice stays blank: with the models in the driver's
// cache the World page draws them all in a few frames, and the notice should not flash.
const loadingNoticeDelay = 300 * time.Millisecond

// loadingNoticeWidth is the loading card's width.
const loadingNoticeWidth = 380

// loadingNotice covers the world while it compiles the object models (iso.ModelsReady): the world
// is not drawn until they are, and the simulation waits. A card shows how many are done and names
// the next.
func (s *worldPaneState) loadingNotice(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	var card core.Widget = basic.SizedBox{}
	if time.Since(s.openedAt) >= loadingNoticeDelay {
		done, total := iso.ModelsWarmed()
		next := ""
		if done < total {
			next = shaders.ObjectShaderName(done)
		}
		heading := basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{
			basic.Expanded{Child: basic.Text{Content: "Loading 3D models", Style: th.Text.Headline.WithColor(sty.Text.Primary)}},
			basic.Text{Content: fmt.Sprintf("%d / %d", done, total), Style: th.Text.Body.WithColor(sty.Text.Secondary)},
		}}
		bar := basic.SizedBox{Height: sty.Metrics.GaugeHeight, Child: control.CustomPaint{Painter: gaugeTrack{float32(done) / float32(total), sty.Status.Accent, sty.Gauge.Track}}}
		card = basic.SizedBox{Width: loadingNoticeWidth, Child: basic.Container{
			Color:   sty.Surface.Card,
			Radius:  sty.Metrics.CardRadius,
			Border:  paint.Stroke{Width: 1, Color: sty.Surface.Border},
			Padding: geom.Symmetric(theme.Space20, theme.Space16),
			Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: theme.Space12, Children: []core.Widget{
				heading, bar, widgets.Muted(th, next),
			}},
		}}
	}
	return basic.PositionedFill{Child: basic.Container{Color: sty.Surface.Background, Child: basic.Center{Child: card}}}
}

// Bottom Hotkey Hint Strip matching SB-1.jpg.
func (s *worldPaneState) buildHintBar(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	return basic.Container{
		Color:   sty.Surface.Bar,
		Padding: geom.Symmetric(10, 4),
		Border:  paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Row{
			Cross:   layout.CrossCenter,
			Spacing: theme.Space12,
			Children: []core.Widget{
				widgets.Muted(th, "Drag: Pan   •   Wheel: Zoom   •   Right-Drag: Orbit   •   Click: Inspect   •   Zen: H"),
				basic.Expanded{Child: basic.SizedBox{}},
				widgets.Muted(th, strings.TrimSpace(s.snap.Status)),
			},
		},
	}
}

func viewportCorner(at layout.Alignment, child core.Widget) core.Widget {
	return basic.Align{Alignment: at, Child: basic.Container{Padding: geom.All(theme.Space12), Child: child}}
}

// roomJump is the minimap header's room field and its jump button. The empty
// field shows the room under the pointer on the minimap, or else the room in
// view, as its placeholder; a jump clears it again.
func (s *worldPaneState) roomJump() core.Widget {
	placeholder := s.hoverMinimapRoom
	if placeholder == "" {
		placeholder = s.snap.Room
	}
	ctrl := s.roomCtrl
	jump := func(name string) {
		if strings.TrimSpace(name) == "" {
			return
		}
		ctrl.Replace(0, len(ctrl.Text()), "")
		s.switchRoom(name)
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 4, Children: []core.Widget{
		basic.SizedBox{Width: 72, Child: field.Input{
			Controller:  ctrl,
			Label:       "Room",
			HideLabel:   true,
			Placeholder: placeholder,
			OnSubmit:    jump,
		}},
		widgets.IconButton("Jump to room", "Jump to room (Enter)", icons.Glyph("jump"), false, func() { jump(ctrl.Text()) }),
	}}
}

// eventFilterBar picks the kind of event the feed shows: All, or one kind by its icon.
func (s *worldPaneState) eventFilterBar(th *theme.Theme) core.Widget {
	var items []core.Widget
	for _, k := range eventKinds {
		pick := func() { s.SetState(func() { s.eventFilter = k.kind }) }
		active := s.eventFilter == k.kind
		if spec, ok := eventIcon(th, k.kind); ok {
			items = append(items, radioIconItem(th, spec.path, "Show "+k.label+" events", active, pick, compactSegmentPadding))
		} else {
			items = append(items, radioTextItem(k.label, active, pick, th, compactSegmentPadding))
		}
	}
	return sbRadioGroup(th, items...)
}

// openEvent shows an event in World: its room, and its tile, centred and selected, when it
// has one.
func (s *worldPaneState) openEvent(ev engine.WorldEvent) {
	if ev.Room == "" {
		return
	}
	s.switchRoom(ev.Room)
	if !ev.HasTile {
		return
	}
	s.update(func() {
		s.cam.CenterOnTile(ev.X, ev.Y)
		s.cam.Fitted = true
		s.cam.SelectedX, s.cam.SelectedY = ev.X, ev.Y
		s.selectedStackIdx = 0
	})
	s.signal.Notify()
}

// bookmarkBar is a star that bookmarks the room in view, or unpins it, and a pill per
// bookmarked room that jumps there. The bookmarks are those of the Colonies page.
func (s *worldPaneState) bookmarkBar(th *theme.Theme) core.Widget {
	list := s.Widget().bookmarks
	if list == nil || s.snap.Room == "" {
		return nil
	}
	room := s.snap.Room
	pinned := slices.Contains(*list, room)
	label := "Bookmark " + room
	if pinned {
		label = "Unpin " + room
	}
	star := widgets.IconButton(label, label, gicons.Star(), pinned, func() {
		s.SetState(func() {
			toggleBookmark(list, room)
			if saved := s.Widget().saved; saved != nil {
				saved()
			}
		})
	})
	pills := []core.Widget{star}
	for _, name := range *list {
		pills = append(pills, sbPill(name, name == room, func() { s.switchRoom(name) }, th))
	}
	if len(*list) == 0 {
		pills = append(pills, widgets.Muted(th, "Star a room to bookmark it."))
	}
	return basic.Wrap{Spacing: 4, RunSpacing: 4, Children: pills}
}

// energyRates is the primary bot's energy income and spend per tick, and the net, with a
// tooltip saying what they count. Nothing before two ticks have run.
func energyRates(emp lua.EmpireStats, th *theme.Theme) core.Widget {
	if emp.EnergyTicks <= 0 {
		return nil
	}
	sty := styleOf(th)
	net := emp.EnergyIn - emp.EnergyOut
	netCol := sty.Status.Success
	if net < 0 {
		netCol = sty.Status.Danger
	}
	tip := fmt.Sprintf("Energy per tick over the last %d ticks: harvested from sources, and spent on spawning, renewing, building, repairing, upgrading and towers", emp.EnergyTicks)
	return overlay.Tooltip{Message: tip, Child: basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
		widgets.Muted(th, fmt.Sprintf("•  Energy +%.1f  −%.1f", emp.EnergyIn, emp.EnergyOut)),
		basic.Text{Content: fmt.Sprintf("net %+.1f/t", net), Style: th.Text.Caption.WithColor(netCol)},
	}}}
}

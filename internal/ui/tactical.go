package ui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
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
		mainColChildren = append(mainColChildren, s.buildControlStrip(th))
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

// Row 1: Empire Telemetry Bar (playback and speed, Tick, live t/s, GCL progress bar, GPL
// progress bar once the bot has processed power,
// Colonies/Rooms/Creeps, page toolbar). The room is the World page's (buildControlStrip).
// Minimum widths of the empire bar's changing labels: "Tick 9999999", and "999 t/s" in its
// badge.
const (
	tickLabelWidth = 76
	rateBadgeWidth = 62
	// gclGaugeWidth is the top bar's GCL gauge: its label and an 84 px bar,
	// with the figures in its tooltip.
	gclGaugeWidth = 44 + 6 + 84
	// narrowGaugeWidth is its width, and the GPL gauge's, on a window narrower than
	// wideBarWindow.
	narrowGaugeWidth = 44 + 6 + 40
	// wideBarWindow is the narrowest window whose top bar has room for the energy figures
	// beside the counts.
	wideBarWindow = 1500
)

func (s *viewerState) buildEmpireBar(th *theme.Theme, window float32) core.Widget {
	sty := styleOf(th)
	// The controls lead, the clock they run beside them. The tick and rate change every tick;
	// minimum widths give them room to grow so the rest of the bar holds still.
	children := s.playbackControls(th)
	children = append(children,
		basic.ConstrainedBox{MinWidth: tickLabelWidth, Child: basic.Text{
			Content: fmt.Sprintf("Tick %d", s.snap.GameTime),
			Style:   th.Text.Caption.WithColor(sty.Text.Primary),
		}},
		basic.SizedBox{Width: rateBadgeWidth, Child: s.rateBadge(th)},
	)

	if s.session.localRunner != nil {
		children = append(children, s.docTitleBar(th))
		emp := s.session.localRunner.EmpireStats()
		gauge := float32(gclGaugeWidth)
		if window < wideBarWindow {
			gauge = narrowGaugeWidth
		}
		gcl := compact.gauge(fmt.Sprintf("GCL %d", emp.GCLLevel), "", emp.GCLProgress, emp.GCLTotal, sty.Status.Accent, th)
		gclTip := fmt.Sprintf("%d / %d control points to GCL %d", emp.GCLProgress, emp.GCLTotal, emp.GCLLevel+1)
		children = append(children, overlay.Tooltip{Message: gclTip, Child: basic.SizedBox{Width: gauge, Child: gcl}})
		if gpl := gplGauge(emp, gauge, th); gpl != nil {
			children = append(children, gpl)
		}
		// The counts give way, cut short, when the window is narrow. One too narrow for the
		// energy figures beside them has those in the counts' tooltip.
		var counts core.Widget = basic.Text{
			Content: fmt.Sprintf("•  Colonies %d  Rooms %d  Creeps %d", emp.Colonies, emp.Rooms, emp.Creeps),
			Style:   widgets.MutedStyle(th).WithMaxLines(1),
		}
		rates := energyRates(emp, th)
		if rates != nil && window < wideBarWindow {
			counts = overlay.Tooltip{Message: fmt.Sprintf("Energy per tick over the last %d ticks: +%.1f  −%.1f  net %+.1f", emp.EnergyTicks, emp.EnergyIn, emp.EnergyOut, emp.EnergyIn-emp.EnergyOut), Child: counts}
			rates = nil
		}
		children = append(children, basic.Flexible{Child: counts})
		if rates != nil {
			// The rates take most of what is left, so the net figure keeps its width.
			children = append(children, basic.Flexible{Flex: 3, Child: rates})
		}
		children = append(children, creditsBadge(emp, th))
	}

	// The status takes all the room the toolbar leaves, so the counts in it are cut only
	// when the window is too narrow for them.
	status := basic.Row{Cross: layout.CrossCenter, Spacing: theme.Space8, Children: children}
	children = []core.Widget{basic.Expanded{Child: status}, s.mainToolbar(th)}
	if s.world.zenMode {
		children = append(children, widgets.Pill(

			th, nil, "Exit Zen", true, func() {
				s.SetState(func() { s.world.zenMode = false })
			}))
	}

	return widgets.Bar(th, children...)
}

// Row 2 (right of left sidebar): the layer toggles, then Yaw, Zoom, Reset (the camera) and Zen (H). The
// room is the view's watermark and the Minimap header's picker.
func (s *worldPaneState) buildControlStrip(th *theme.Theme) core.Widget {
	return basic.LayoutBuilder{Content: func(_ core.BuildContext, cs layout.Constraints) core.Widget {
		return s.controlStrip(th, cs.MaxW < layerStripFullWidth)
	}}
}

// layerStripFullWidth is the least width of the control strip at which the layer pills show
// their labels; narrower, they show their icons alone.
const layerStripFullWidth = 780

func (s *worldPaneState) controlStrip(th *theme.Theme, compact bool) core.Widget {
	children := s.layerPills(th, compact)

	yawDeg := ((int(math.Round(float64(s.cam.YawRadians())*180/math.Pi)) % 360) + 360) % 360
	children = append(children,
		basic.Expanded{Child: basic.SizedBox{}},
		widgets.Pill(

			th, nil, fmt.Sprintf("Yaw %d°", yawDeg), false, func() {
				s.update(func() { s.cam.OrbitYaw(math.Pi / 2) })
				s.signal.Notify()
			}),

		widgets.Pill(th, nil, fmt.Sprintf("Zoom %.1fx", s.cam.Zoom), false, nil),
		overlay.Tooltip{Message: "Reset the camera: fit the room, keep the yaw", Child: widgets.Pill(

			th, nil, "Reset", false, func() {
				s.update(func() {
					yaw := s.cam.YawRadians()
					s.cam = iso.NewCamera()
					s.cam.SetYaw(yaw)
					s.cam.FitToSize(s.painter.LastSize)
				})
				s.signal.Notify()
			})},

		widgets.IconButton("Zen mode", "Zen mode: hide the panels (H)", icons.Glyph("fullscreen"), s.zenMode, s.toggleZen),
	)

	return widgets.Bar(th, children...)
}

// setSpeed requests localSpeeds[i] of the local simulation.
func (s *worldScene) setSpeed(i int) {
	sp := localSpeeds[i]
	s.update(func() {
		s.speedIdx = i
		s.session.localRunner.SetTickPeriod(sp.period)
		s.motion.tickPeriod = sp.period
	})
}

// speedMenu is the requested speed, 1x..Max, as a pill that opens a menu of them.
func (s *worldScene) speedMenu(th *theme.Theme) core.Widget {
	return basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
		items := make([]overlay.MenuItem, 0, len(localSpeeds))
		for i, sp := range localSpeeds {
			items = append(items, overlay.MenuItem{Action: interact.Action{Label: sp.label, Shortcut: speedShortcut(i), Checked: s.speedIdx == i, OnInvoke: func() { s.setSpeed(i) }}})
		}
		open := func() { overlay.ShowMenuBelow(ctx, ctx.RenderObject(), items, false) }
		return overlay.Tooltip{Message: "Game speed (" + speedShortcut(0).String() + "–" + speedShortcut(len(localSpeeds)-1).String() + ")", Child: widgets.Pill(th, nil, localSpeeds[s.speedIdx].label+" ▾", false, open)}
	}}
}

// rateBadge is the ticks per second the game runs at: measured locally, the server's tick
// period remotely. A paused local game has none; its Pause button says so, and the debugger's
// banner says when a bot holds the tick.
func (s *viewerState) rateBadge(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	tps := 0.0
	if s.motion.tickPeriod > 0 {
		tps = 1.0 / s.motion.tickPeriod.Seconds()
	}
	tip := "Requested tick rate"
	if runner := s.session.localRunner; runner != nil {
		if runner.Paused() || runner.DebugStatus().Stop != nil {
			return basic.SizedBox{}
		}
		tps = runner.MeasuredTPS(time.Now())
		tip = "Measured tick rate · requested " + localSpeeds[s.speedIdx].label
	}
	return overlay.Tooltip{Message: tip, Child: basic.Container{
		Color:   sty.Playback.Running,
		Padding: geom.Symmetric(7, 2),
		Radius:  5,
		Border:  paint.Stroke{Width: 1, Color: sty.Playback.RunningBorder},
		Child: basic.Center{Child: basic.Text{
			Content: fmt.Sprintf("%.0f t/s", tps),
			Style:   th.Text.Caption.WithColor(sty.Status.Success),
		}},
	}}
}

// playbackControls are the top bar's Pause, Play and Step, and the 1x..Max speeds: they run
// the game on every page. Space and . work on the World page.
func (s *worldScene) playbackControls(th *theme.Theme) []core.Widget {
	var children []core.Widget
	if s.session.localRunner != nil {
		paused := s.session.localRunner.Paused()
		// Step advances a paused simulation; while it plays there is
		// nothing to step, so the button is disabled.
		stepTip, step := "Step +1 tick (.)", s.stepTick
		switch {
		case s.session.localRunner.DebugStatus().Stop != nil:
			stepTip, step = "Step +1 tick (a bot is stopped in the debugger)", nil
		case !paused:
			stepTip, step = "Step +1 tick (pause first)", nil
		}
		// Unified playback icon radio group: Pause | Play | Step
		children = append(children, widgets.SegmentGroup(th,
			widgets.IconSegment(th, icons.Glyph("pause"), "Pause (Space)", paused, func() {
				s.update(func() { s.session.localRunner.SetPaused(true) })
			}, geom.Insets{}),

			widgets.IconSegment(th, icons.Glyph("play"), "Play (Space)", !paused, func() {
				s.update(func() { s.session.localRunner.SetPaused(false) })
			}, geom.Insets{}),

			widgets.IconSegment(th, icons.Glyph("step"), stepTip, false, step, geom.Insets{}),
		))

		children = append(children, s.speedMenu(th))
	}
	return children
}

// layerPills are the layers that answer a question: Tower DPS, Reach, and locally Traffic,
// Event Pings, Energy and Labs; compact, their icons alone. The display settings (Visuals, Grid and the like) are in the View
// menu on the World button (viewMenu). Shipments draw on the minimap and the Colonies sector
// map, so their toggle is in each map's header (minimapTrailing, shipmentsToggle).
func (s *worldPaneState) layerPills(th *theme.Theme, compact bool) []core.Widget {
	pill := widgets.Pill
	if compact {
		pill = widgets.IconPill
	}
	children := []core.Widget{
		pill(th, icons.Glyph("towerdps"), "Tower DPS", s.painter.ShowTowerDPS, func() {
			s.update(func() { s.painter.ShowTowerDPS = s.toggleLayer(s.painter.ShowTowerDPS, cardTowerDPS) })
			s.signal.Notify()
		}),
		pill(th, icons.Glyph("reach"), "Reach", s.reach.on, func() {
			s.update(func() { s.reach.on = s.toggleLayer(s.reach.on, cardReach) })
			s.persist()
		}),
	}
	// Traffic, Event Pings and Energy read the local runner.
	if s.session.localRunner != nil {
		children = append(children,
			pill(th, icons.Glyph("traffic"), "Traffic", s.layers.traffic, func() {
				s.update(func() { s.layers.traffic = s.toggleLayer(s.layers.traffic, cardTraffic); s.refreshLayers(time.Now()) })
				s.persist()
			}),
			pill(th, icons.Glyph("pulse"), "Event Pings", s.layers.pings, func() {
				s.update(func() { s.layers.pings = !s.layers.pings; s.layers.fresh = nil })
				s.persist()
			}),
			pill(th, icons.Glyph("resources"), "Resources", s.layers.energy, func() {
				s.update(func() { s.layers.energy = s.toggleLayer(s.layers.energy, cardEnergy); s.refreshLayers(time.Now()) })
				s.persist()
			}),
			pill(th, icons.Glyph("flask"), "Labs", s.layers.labs, func() {
				s.update(func() { s.layers.labs = s.toggleLayer(s.layers.labs, cardLabs) })
				s.persist()
			}),
			pill(th, icons.Glyph("factory"), "Factory", s.layers.factory, func() {
				s.update(func() { s.layers.factory = s.toggleLayer(s.layers.factory, cardFactory) })
				s.persist()
			}),
		)
	}
	return children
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
			sections = append(sections, colonyCard{summary: bs, primary: idx == 0, active: bs.HomeRoom != "" && bs.HomeRoom == s.snap.Room, onRoom: func(room string) { s.switchRoom(room) }, th: th})
		}
	} else {
		sections = append(sections, widgets.Box(th, sty.Surface.Card, sty.Surface.Border, widgets.Muted(th, fmt.Sprintf("Remote Room %s (%d objs)", s.snap.Room, len(s.snap.Objects)))))
	}

	sections = append(sections, widgets.Divider(th))

	// 2. Events — collapsible
	headingStyle := th.Text.Body.WithWeight(600).WithColor(sty.Text.Primary)
	showFeed := !s.collapseEvents && s.session.localRunner != nil
	sections = append(sections, disclosureHeader{
		title: "Events", style: headingStyle, expanded: !s.collapseEvents,
		toggle: func() { s.SetState(func() { s.collapseEvents = !s.collapseEvents }) },
	})
	if showFeed {
		// Under the header: with a filter per kind it no longer fits beside the title.
		sections = append(sections, basic.Row{Children: []core.Widget{s.eventFilterBar(th)}})
	}
	var feed core.Widget = basic.SizedBox{}
	if showFeed {
		var events []engine.WorldEvent
		for _, ev := range s.session.localRunner.World().RecentEvents(0) {
			if eventShown(s.eventFilter, ev.Kind) {
				events = append(events, ev)
			}
		}
		feed = eventFeed{events: events, th: th, onSelect: s.openEvent}
	}
	// Clipped: in a short window the feed may get no height at all, and must
	// not draw over the minimap.
	sections = append(sections, basic.Expanded{Child: basic.ClipRect{Child: feed}})

	sections = append(sections, widgets.Divider(th))

	// 3. Minimap — collapsible graphical 5x5 sector radar centered on s.snap.Room
	sections = append(sections, disclosureHeader{
		title: "Minimap", style: headingStyle, expanded: !s.collapseMinimap,
		toggle:   func() { s.SetState(func() { s.collapseMinimap = !s.collapseMinimap }) },
		trailing: s.minimapTrailing(),
	})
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

// viewportCardWidth is the width of every card over the world view: the layer legends at the
// top right and the Location card at the bottom right, so their edges line up.
const viewportCardWidth = 312

// Viewport with top-right Tower DPS and Traffic legends, bottom-left Hover card, and bottom-right floating Selection card.
func (s *worldPaneState) buildSB1Viewport(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	layers := []core.Widget{s.worldSurface()}
	if !iso.ModelsReady() {
		return basic.Stack{Children: append(layers, s.loadingNotice(th))}
	}

	// Top-left subtle room watermark
	watermark := basic.Text{Content: s.snap.Room, Style: th.Text.Title.WithColor(sty.Text.Watermark)}
	layers = append(layers, viewportCorner(layout.AlignTopLeft, watermark))

	// The Reach layer's exits and basins, then the selection's path, ranges
	// and ruler, labelled.
	reach := s.roomReach(sty)
	if reach != nil {
		if l := mapLabelLayer(th, s.painter.LastSize, s.reachLabels(sty, reach)); l != nil {
			layers = append(layers, l)
		}
	}
	if tags := s.markSelection(th); tags != nil {
		layers = append(layers, tags)
	}

	// The right column: the lit layers' cards, then the selection card
	// (SB-1 + SB-2).
	cards := s.layerCards(th, reach)

	// Bottom-left Hover Quick-Inspect Card (UC-3.1)
	if hoverCard := s.buildHoverCard(th); hoverCard != nil {
		layers = append(layers, viewportCorner(layout.AlignBottomLeft, hoverCard))
	}

	if right := s.rightColumn(th, cards, s.buildFloatingSelectionCard(th)); right != nil {
		layers = append(layers, right)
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
	return widgets.Bar(th,
		// The help gives way to the status on a narrow window, cut at the end of its line.
		basic.Expanded{Child: basic.Text{
			Content: "Drag: Pan  •  Wheel: Zoom  •  Right-Drag: Orbit  •  Click: Inspect  •  Right-Click: Menu  •  Shift+Click: Measure  •  Zen: H",
			Style:   widgets.MutedStyle(th).WithMaxLines(1),
		}},
		widgets.Muted(th, strings.TrimSpace(s.snap.Status)),
	)
}

func viewportCorner(at layout.Alignment, child core.Widget) core.Widget {
	return basic.Align{Alignment: at, Child: basic.Container{Padding: geom.All(theme.Space12), Child: child}}
}

// roomJump is the minimap header's controls: a star that bookmarks the room
// in view or unpins it, the room field, and the jump button. The field
// suggests bookmarks as a room is typed, and its caret lists them all; taking
// one jumps there. The empty field shows the room under the pointer on the
// minimap, or else the room in view, as its placeholder; a jump clears it.
func (s *worldPaneState) roomJump() core.Widget {
	placeholder := s.hoverMinimapRoom
	if placeholder == "" {
		placeholder = s.snap.Room
	}
	jump := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if s.switchRoom(name) {
			s.SetState(func() { s.roomText = "" })
		}
	}
	var bookmarks []string
	list := s.Widget().bookmarks
	if list != nil {
		bookmarks = *list
	}
	input := field.Autocomplete[string]{
		Value:       s.roomText,
		Label:       "Room",
		HideLabel:   true,
		Placeholder: placeholder,
		Options:     bookmarks,
		OnChange:    func(v string) { s.roomText = v },
		OnSelect:    jump,
		OnSubmit:    jump,
	}
	roomField := basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
		showAll := func() { overlay.ShowMenuBelow(ctx, ctx.RenderObject(), s.bookmarkMenu(jump), false) }
		caret := widgets.IconButton("Bookmarks", "", gicons.ChevronDown(), false, showAll)
		return basic.SizedBox{Width: roomFieldWidth, Child: basic.Stack{Children: []core.Widget{
			input,
			// Centred in the 30 px field: the small button is 24 px.
			basic.Positioned{AnchorRight: true, Right: 3, Top: 3, Child: caret},
		}}}
	}}
	children := []core.Widget{roomField, widgets.IconButton("Jump to room", "Jump to room (Enter)", icons.Glyph("jump"), false, func() { jump(s.roomText) })}
	if list != nil && s.snap.Room != "" {
		children = append([]core.Widget{s.bookmarkToggle(list)}, children...)
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 4, Children: children}
}

// roomFieldWidth is the minimap header's room field, with room for a room
// name and its caret.
const roomFieldWidth = 92

// bookmarkToggle is the star that bookmarks the room in view, or unpins it,
// lit while the room is bookmarked.
func (s *worldPaneState) bookmarkToggle(list *[]string) core.Widget {
	room := s.snap.Room
	pinned := slices.Contains(*list, room)
	label := "Bookmark " + room
	if pinned {
		label = "Unpin " + room
	}
	return widgets.IconButton(label, label, gicons.Star(), pinned, func() {
		s.SetState(func() {
			toggleBookmark(list, room)
			if saved := s.Widget().saved; saved != nil {
				saved()
			}
		})
	})
}

// bookmarkMenu lists the bookmarks, the room in view checked; taking one
// jumps there.
func (s *worldPaneState) bookmarkMenu(jump func(string)) []overlay.MenuItem {
	var items []overlay.MenuItem
	if list := s.Widget().bookmarks; list != nil {
		for _, name := range *list {
			items = append(items, overlay.MenuItem{Action: interact.Action{
				Label: name, OnInvoke: func() { jump(name) }, Checkable: true, Checked: name == s.snap.Room,
			}})
		}
	}
	if len(items) == 0 {
		items = append(items, overlay.MenuItem{Action: interact.Action{Label: "No bookmarks: star a room"}})
	}
	return items
}

// eventFilterBar picks the kind of event the feed shows: All, or one kind by its icon.
func (s *worldPaneState) eventFilterBar(th *theme.Theme) core.Widget {
	return eventFilterBar(th, s.eventFilter, func(kind string) { s.SetState(func() { s.eventFilter = kind }) })
}

// eventFilterBar is an event feed's filter, current the kind it keeps; pick picks another.
func eventFilterBar(th *theme.Theme, current string, pick func(kind string)) core.Widget {
	var items []core.Widget
	for _, k := range eventKinds {
		pick := func() { pick(k.kind) }
		active := current == k.kind
		if spec, ok := eventIcon(th, k.kind); ok {
			items = append(items, widgets.IconSegment(th, spec.path, "Show "+k.label+" events", active, pick, widgets.CompactSegment))
		} else {
			items = append(items, widgets.TextSegment(th, k.label, active, pick, widgets.CompactSegment))
		}
	}
	return widgets.SegmentGroup(th, items...)
}

// openEvent shows an event in World: its room, and its tile, centred, selected and
// pinged again, when it has one.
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
		s.pingEvent(ev, time.Now())
	})
	s.signal.Notify()
}

// energyRates is the primary bot's energy income and spend per tick, and the net, with a
// tooltip saying what they count. Nothing before two ticks have run.
// creditsBadge is the primary bot's credits and how they changed per tick (UC-10.2).
func creditsBadge(emp lua.EmpireStats, th *theme.Theme) core.Widget {
	sty := styleOf(th)
	tip := "Credits"
	children := []core.Widget{widgets.Muted(th, "•  Credits "+formatCredits(emp.Credits))}
	if emp.CreditTicks > 0 {
		ink := sty.Status.Success
		if emp.CreditRate < 0 {
			ink = sty.Status.Danger
		}
		tip = fmt.Sprintf("Credits, and their change per tick over the last %d ticks", emp.CreditTicks)
		children = append(children, basic.Text{Content: fmt.Sprintf("%+.2f/t", emp.CreditRate/100000), Style: th.Text.Caption.WithColor(ink)})
	}
	return overlay.Tooltip{Message: tip, Child: basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 6, Children: children}}
}

// formatCredits is millicredits as credits with digit groups and no more than one decimal.
func formatCredits(milli int64) string {
	if milli%1000 == 0 || milli >= 100000 {
		return groupDigits(float64(milli / 1000))
	}
	return strconv.FormatFloat(float64(milli)/1000, 'f', 1, 64)
}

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
	// The in and out figures give way, after the counts, when the window is narrow.
	return overlay.Tooltip{Message: tip, Child: basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
		basic.Flexible{Child: basic.Text{Content: fmt.Sprintf("•  Energy +%.1f  −%.1f", emp.EnergyIn, emp.EnergyOut), Style: widgets.MutedStyle(th).WithMaxLines(1)}},
		basic.Flexible{Child: basic.Text{Content: fmt.Sprintf("net %+.1f/t", net), Style: th.Text.Caption.WithColor(netCol).WithMaxLines(1)}},
	}}}
}

// minimapTrailing is the Minimap header's right side: locally the Shipments toggle, as the
// minimap is one of the maps shipments draw on, then the room jump.
func (s *worldPaneState) minimapTrailing() core.Widget {
	jump := s.roomJump()
	if s.session.localRunner == nil {
		return jump
	}
	toggle := widgets.IconButton("Shipments", "Shipments: terminal sends and deals of the last 300 ticks",
		icons.Glyph("shipments"), s.layers.shipments, func() {
			s.update(func() { s.layers.shipments = !s.layers.shipments })
			s.persist()
		})
	return basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 4, Children: []core.Widget{toggle, jump}}
}

// gplGauge is the top bar's GPL gauge, with the figures in its tooltip, or nil before the bot
// has processed any power.
func gplGauge(emp lua.EmpireStats, width float32, th *theme.Theme) core.Widget {
	if emp.GPLLevel == 0 && emp.GPLProgress == 0 {
		return nil
	}
	gpl := compact.gauge(fmt.Sprintf("GPL %d", emp.GPLLevel), "", emp.GPLProgress, emp.GPLTotal, resourceInk(th, engine.ResourcePower), th)
	tip := fmt.Sprintf("%s / %s power processed to GPL %d", groupThousands(emp.GPLProgress), groupThousands(emp.GPLTotal), emp.GPLLevel+1)
	return overlay.Tooltip{Message: tip, Child: basic.SizedBox{Width: width, Child: gpl}}
}

// Package style holds the viewer's semantic colour and metric roles, the one
// place widgets get colour from. Widgets read it with Of(th).
package style

import (
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/theme"
)

// Style holds the application-specific semantic roles used alongside Gowaku typography and spacing.
type Style struct {
	Metrics       Metrics
	BadgeFallback BadgeFallback
	Chart         Chart
	Control       Control
	Danger        Danger
	Emblem        Emblem
	Gauge         Gauge
	Icon          Icon
	Map           Map
	Owner         Owner
	Playback      Playback
	Status        Status
	Surface       Surface
	Syntax        Syntax
	Text          Text
	Traffic       Traffic
	Energy        Energy
	PathCost      PathCost
	Reach         Reach
	Market        Market
}

type (
	BadgeFallback struct{ Ink geom.Color }
	// Chart colors the bot workbench: series, reference lines, and the
	// phases of a simulation tick.
	Chart    struct{ CPU, Bucket, Memory, Limit, Interrupt, Grid, Bots, World, Monitor, Summaries, Autosave, Between geom.Color }
	Control  struct{ Idle, IdleBorder, Selected, SelectedBorder, SelectedInk, Track geom.Color }
	Danger   struct{ Border, High, Low, Medium, Safe, Surface, Text geom.Color }
	Emblem   struct{ Highlight, HomeAccent, HomeBg, HomeBorder, HomeLeft, HomeRight, HomeTop, RivalAccent, RivalBg, RivalBorder, RivalLeft, RivalRight, RivalTop geom.Color }
	Gauge    struct{ Cooldown, Decay, Downgrade, Energy, Fatigue, Health, Mineral, Operated, Progress, Regen, Reservation, SafeMode, Spawn, Store, Track geom.Color }
	Icon     struct{ Event, Entity map[string]geom.Color }
	Map      struct{ Background, CenterTick, CenterWash, ClosedRoom, Deposit, Highway, HomeBuilding, HomeStructure, HomeUnit, HomeWash, Hover, Keeper, NeutralBuilding, NeutralStructure, OpenRoom, Plain, PowerBank, RivalBuilding, RivalStructure, RivalUnit, RivalWash, RoomGrid, Source, SubGrid, Swamp, SwampDense, Void, Wall, WorldEdge geom.Color }
	Owner    struct{ Border, Surface, Text geom.Color }
	Playback struct{ Running, RunningBorder geom.Color }
	Status   struct{ Accent, Combat, Danger, Info, Raid, Success, Warning geom.Color }
	Surface  struct{ Background, Bar, Border, Card, Focus, Hover, HoverBorder, Panel, Properties, RoomBadge, Selected geom.Color }
	// Syntax colors data shown as code, such as the Memory tree. It keeps
	// the roles of GitHub Primer's dark syntax colors, adjusted for the
	// viewer's bluer, lighter panels: punctuation and comments take the
	// viewer's own text colors, and strings (toward cyan) and literals (toward
	// periwinkle) move off the panels' hue and apart from each other. Primer
	// dark has #7ee787 keys, #a5d6ff strings, #79c0ff literals, #f0f6fc and
	// #9198a1.
	Syntax struct{ PropertyKey, String, Number, Boolean, Null, Punctuation, Comment geom.Color }
	Text   struct{ Primary, Secondary, Watermark geom.Color }
	// Traffic is the Traffic layer's scale, from a tile walked once to the
	// busiest; it stays off the hues of beams, Tower DPS and status colours.
	Traffic struct{ Low, Mid, High geom.Color }
	// PathCost is the path search view's: tiles a search found cheaper than
	// their terrain (Cheaper), dearer (Dearer) or blocked (Blocked), Plain
	// for the rest in the full matrix, Callback outlining what a costCallback
	// changed, and Dim over the room's ground.
	PathCost struct{ Cheaper, Dearer, Blocked, Plain, Callback, Dim geom.Color }
	// Reach is the Reach layer's: each walkable basin tinted in turn from
	// Basins, the largest first; Exit for a run of exit tiles a basin reaches
	// and Blocked for one structures close off.
	Reach struct {
		Basins        []geom.Color
		Exit, Blocked geom.Color
	}
	// Energy is the Energy layer's: arrows from a source (Harvest), from a
	// container or the ground (Haul) and from other stores (Deliver), into
	// upgrading (Upgrade), building and repairing (Work); the ledger's Spawn
	// and Tower; and the fill rings' Full, Empty and Track.
	Energy struct{ Harvest, Haul, Deliver, Upgrade, Work, Spawn, Tower, Full, Empty, Track geom.Color }
	// Market is the Market page's and the Finances page's: a candle that closed above its open
	// (Rise) or below (Fall), the day's average (Average), the volume bars (Volume), buy and
	// sell orders, and each resource's own colour, Other for one not listed.
	Market struct {
		Rise, Fall, Average, Volume, Buy, Sell, Other geom.Color
		Resource                                      map[string]geom.Color
	}
)

// ResourceColor is res's colour on the Market page and wherever a resource is shown as a chip.
func (s *Style) ResourceColor(res string) geom.Color {
	if c, ok := s.Market.Resource[res]; ok {
		return c
	}
	return s.Market.Other
}

var Default = &Style{
	Metrics: Metrics{
		PillRadius: 5, SegmentRadius: 4, PillPadding: geom.Symmetric(9, 4), IconPadding: geom.Symmetric(8, 4), GaugeHeight: 7, GaugeLabelWidth: 44,
		CardRadius: 6, RowRadius: 4, TagRadius: 4, PanelPadding: geom.All(9), BoxPadding: geom.All(8), TagPadding: geom.Symmetric(6, 2),
	},
	BadgeFallback: BadgeFallback{
		Ink: geom.Hex(0x0f1216),
	},
	Chart: Chart{
		CPU:       geom.Hex(0x38bdf8),
		Bucket:    geom.Hex(0xc084fc),
		Memory:    geom.Hex(0x2dd4bf),
		Limit:     geom.Hex(0xfbbf24),
		Interrupt: geom.Hex(0xf87171),
		Grid:      geom.Hex(0x1e2a3c),
		Bots:      geom.Hex(0x38bdf8),
		World:     geom.Hex(0x4ade80),
		Monitor:   geom.Hex(0x2dd4bf),
		Summaries: geom.Hex(0xfbbf24),
		Autosave:  geom.Hex(0xc084fc),
		Between:   geom.Hex(0x475a75),
	},
	Control: Control{
		Idle:           geom.Hex(0x172233),
		IdleBorder:     geom.Hex(0x273852),
		Selected:       geom.Hex(0x1f6feb),
		SelectedBorder: geom.Hex(0x58a6ff),
		SelectedInk:    geom.Hex(0xffffff),
		Track:          geom.Hex(0x0d1520),
	},
	Danger: Danger{
		Border:  geom.Hex(0x8c353d),
		High:    geom.Hex(0xef5350),
		Low:     geom.Hex(0xffca28),
		Medium:  geom.Hex(0xff9800),
		Safe:    geom.Hex(0x66bb6a),
		Surface: geom.Hex(0x1b141a),
		Text:    geom.Hex(0xfca5a5),
	},
	Emblem: Emblem{
		Highlight:   geom.Hex(0xe0f2fe),
		HomeAccent:  geom.Hex(0x38bdf8),
		HomeBg:      geom.RGBA(0.22, 0.74, 0.97, 0.16),
		HomeBorder:  geom.RGBA(0.22, 0.74, 0.97, 0.45),
		HomeLeft:    geom.Hex(0x2563eb),
		HomeRight:   geom.Hex(0x1e3a8a),
		HomeTop:     geom.Hex(0x7dd3fc),
		RivalAccent: geom.Hex(0xf472b6),
		RivalBg:     geom.RGBA(0.66, 0.33, 0.97, 0.16),
		RivalBorder: geom.RGBA(0.66, 0.33, 0.97, 0.45),
		RivalLeft:   geom.Hex(0x9333ea),
		RivalRight:  geom.Hex(0x581c87),
		RivalTop:    geom.Hex(0xd8b4fe),
	},
	Gauge: Gauge{
		Cooldown:    geom.Hex(0xff8a65),
		Decay:       geom.Hex(0x90a4ae),
		Downgrade:   geom.Hex(0x78909c),
		Energy:      geom.Hex(0xffca28),
		Fatigue:     geom.Hex(0xffa726),
		Health:      geom.Hex(0x4ade80),
		Mineral:     geom.Hex(0x4dd0e1),
		Operated:    geom.Hex(0xffc94a),
		Progress:    geom.Hex(0x26a69a),
		Regen:       geom.Hex(0xffa726),
		Reservation: geom.Hex(0x26c6da),
		SafeMode:    geom.Hex(0x66bb6a),
		Spawn:       geom.Hex(0x38bdf8),
		Store:       geom.Hex(0xffe082),
		Track:       geom.Hex(0x1b2636),
	},
	Icon: Icon{
		Event: map[string]geom.Color{
			"spawn":   geom.Hex(0x4ade80),
			"build":   geom.Hex(0x38bdf8),
			"rcl":     geom.Hex(0x38bdf8),
			"combat":  geom.Hex(0xfbbf24),
			"raid":    geom.Hex(0xc084fc),
			"danger":  geom.Hex(0xf87171),
			"plan":    geom.Hex(0xa855f7),
			"economy": geom.Hex(0x94a3b8),
			"trade":   geom.Hex(0xfacc15),
			"extract": geom.Hex(0x2dd4bf),
			"lab":     geom.Hex(0x9370ff),
			"factory": geom.Hex(0xab47bc),
		},
		Entity: map[string]geom.Color{
			"spawn":            geom.Hex(0x4ade80),
			"controller":       geom.Hex(0x38bdf8),
			"extension":        geom.Hex(0xfbbf24),
			"tower":            geom.Hex(0xf87171),
			"storage":          geom.Hex(0xf59e0b),
			"container":        geom.Hex(0x94a3b8),
			"road":             geom.Hex(0x64748b),
			"constructedWall":  geom.Hex(0x64748b),
			"rampart":          geom.Hex(0x4ade80),
			"link":             geom.Hex(0x38bdf8),
			"extractor":        geom.Hex(0xc084fc),
			"terminal":         geom.Hex(0x818cf8),
			"constructionSite": geom.Hex(0x38bdf8),
			"keeperLair":       geom.Hex(0xef4444),
			"invaderCore":      geom.Hex(0xef4444),
			"creep":            geom.Hex(0x38bdf8),
			"harvester":        geom.Hex(0xfbbf24),
			"hauler":           geom.Hex(0xf59e0b),
			"upgrader":         geom.Hex(0x38bdf8),
			"builder":          geom.Hex(0x60a5fa),
			"defender":         geom.Hex(0xf87171),
			"skirmisher":       geom.Hex(0xfb923c),
			"dismantler":       geom.Hex(0xef4444),
			"healer":           geom.Hex(0x4ade80),
			"claimer":          geom.Hex(0xc084fc),
			"mineralHarvester": geom.Hex(0xa855f7),
			"pioneer":          geom.Hex(0x2dd4bf),
			"source":           geom.Hex(0xfbbf24),
			"mineral":          geom.Hex(0xc084fc),
			"tombstone":        geom.Hex(0x94a3b8),
			"ruin":             geom.Hex(0x94a3b8),
			"resource":         geom.Hex(0xfde047),
			"factory":          geom.Hex(0xab47bc),
			"lab":              geom.Hex(0x9370ff),
			"deposit":          geom.Hex(0x7dd3fc),
			"powerBank":        geom.Hex(0xf43f5e),
			"powerSpawn":       geom.Hex(0xf43f5e),
			"observer":         geom.Hex(0x22d3ee),
			"powerCreep":       geom.Hex(0x60a5fa),
		},
	},
	Map: Map{
		Background:       geom.Hex(0x09111a),
		CenterTick:       geom.Hex(0x7dd3fc),
		CenterWash:       geom.RGBA(0.22, 0.74, 0.97, 0.14),
		HomeBuilding:     geom.Hex(0x2b82c9),
		HomeStructure:    geom.Hex(0x1f6f99),
		HomeUnit:         geom.Hex(0x7efca0),
		HomeWash:         geom.RGBA(0.22, 0.74, 0.97, 0.12),
		Hover:            geom.RGBA(0.58, 0.80, 0.99, 0.65),
		NeutralBuilding:  geom.Hex(0x475569),
		NeutralStructure: geom.Hex(0x3b4d63),
		Plain:            geom.Hex(0x0d1520),
		RivalBuilding:    geom.Hex(0x8e44c9),
		RivalStructure:   geom.Hex(0x7332a8),
		RivalUnit:        geom.Hex(0xff6b7a),
		RivalWash:        geom.RGBA(0.66, 0.33, 0.97, 0.16),
		RoomGrid:         geom.RGBA(0.22, 0.36, 0.52, 0.50),
		Source:           geom.Hex(0x9a7820),
		SubGrid:          geom.RGBA(0.18, 0.30, 0.44, 0.22),
		Swamp:            geom.Hex(0x0f201b),
		SwampDense:       geom.Hex(0x132b22),
		Void:             geom.Hex(0x03060a),
		ClosedRoom:       geom.Hex(0x10241b),
		OpenRoom:         geom.Hex(0x2f7a45),
		Highway:          geom.Hex(0x7d93ab),
		Keeper:           geom.Hex(0xf0b43c),
		Deposit:          geom.Hex(0xd98cf0),
		PowerBank:        geom.Hex(0xf05a5a),
		Wall:             geom.Hex(0x070b11),
		WorldEdge:        geom.RGBA(0.98, 0.75, 0.30, 0.85),
	},
	Owner: Owner{
		Border:  geom.Hex(0x2a3f5c),
		Surface: geom.Hex(0x111c2b),
		Text:    geom.Hex(0xe2e8f0),
	},
	Playback: Playback{
		Running:       geom.Hex(0x112b20),
		RunningBorder: geom.Hex(0x226646),
	},
	Status: Status{
		Accent:  geom.Hex(0x38bdf8),
		Combat:  geom.Hex(0xff8a65),
		Danger:  geom.Hex(0xf87171),
		Info:    geom.Hex(0x4fc3f7),
		Raid:    geom.Hex(0xc084fc),
		Success: geom.Hex(0x4ade80),
		Warning: geom.Hex(0xfbbf24),
	},
	Surface: Surface{
		Background:  geom.Hex(0x0b1017),
		Bar:         geom.Hex(0x101722),
		Border:      geom.Hex(0x233249),
		Card:        geom.Hex(0x162131),
		Focus:       geom.Hex(0x2f81f7),
		Hover:       geom.Hex(0x131b26),
		HoverBorder: geom.Hex(0x4fc3f7),
		Panel:       geom.Hex(0x131c29),
		Properties:  geom.Hex(0x0b111b),
		RoomBadge:   geom.Hex(0x14263d),
		// Selected fills a selected card or row: Card with 15% of Focus.
		Selected: geom.Hex(0x1a2f4f),
	},
	Syntax: Syntax{
		PropertyKey: geom.Hex(0x7ee787),
		String:      geom.Hex(0xa3edff),
		Number:      geom.Hex(0x85a9ff),
		Boolean:     geom.Hex(0x85a9ff),
		Null:        geom.Hex(0x85a9ff),
		Punctuation: geom.Hex(0xe6edf3),
		Comment:     geom.Hex(0x8b9bb4),
	},
	Text: Text{
		Primary:   geom.Hex(0xe6edf3),
		Secondary: geom.Hex(0x8b9bb4),
		Watermark: geom.Hex(0x475a75),
	},
	Traffic: Traffic{
		Low:  geom.Hex(0x3b82f6),
		Mid:  geom.Hex(0xa855f7),
		High: geom.Hex(0xff3ad8),
	},
	PathCost: PathCost{
		Cheaper:  geom.Hex(0x2dd4bf),
		Dearer:   geom.Hex(0xfbbf24),
		Blocked:  geom.Hex(0xf43f5e),
		Plain:    geom.Hex(0x94a3b8),
		Callback: geom.Hex(0xf8fafc),
		Dim:      geom.Hex(0x05070b).WithAlpha(.55),
	},
	Reach: Reach{
		Basins:  []geom.Color{geom.Hex(0x3b82f6), geom.Hex(0xa855f7), geom.Hex(0xf59e0b), geom.Hex(0xec4899), geom.Hex(0x14b8a6), geom.Hex(0xef4444)},
		Exit:    geom.Hex(0x4ade80),
		Blocked: geom.Hex(0x94a3b8),
	},
	Energy: Energy{
		Harvest: geom.Hex(0xffe14d),
		Haul:    geom.Hex(0xffb300),
		Deliver: geom.Hex(0xff7a1a),
		Upgrade: geom.Hex(0x4ade80),
		Work:    geom.Hex(0x60a5fa),
		Spawn:   geom.Hex(0xff7a1a),
		Tower:   geom.Hex(0xef5350),
		Full:    geom.Hex(0xffca28),
		Empty:   geom.Hex(0xef5350),
		Track:   geom.RGBA(0.55, 0.6, 0.68, 0.55),
	},
	Market: Market{
		Rise: geom.Hex(0x34d399), Fall: geom.Hex(0xf87171), Average: geom.Hex(0xf8fafc), Volume: geom.Hex(0x8b7cf6),
		Buy: geom.Hex(0x4ade80), Sell: geom.Hex(0xf87171), Other: geom.Hex(0x9ca3af),
		// Screeps' resource hues, H and O apart from each other.
		Resource: map[string]geom.Color{
			"energy": geom.Hex(0xffca28), "H": geom.Hex(0xd1d5db), "O": geom.Hex(0x60a5fa), "U": geom.Hex(0x50d7f9),
			"L": geom.Hex(0x00f4a2), "K": geom.Hex(0x9370ff), "Z": geom.Hex(0xf2d28b), "X": geom.Hex(0xff7b7b),
			"G":       geom.Hex(0xf5f5f5),
			"silicon": geom.Hex(0x4d8fd1), "metal": geom.Hex(0x956f5c), "biomass": geom.Hex(0x84b012), "mist": geom.Hex(0xda6bf5),
			"power": geom.Hex(0xf43f5e), "ops": geom.Hex(0xc084fc),
		},
	},
}

// Of is the style th carries, or Default.
func Of(th *theme.Theme) *Style { return theme.ExtensionOr(th, Default) }

type Metrics struct {
	PillRadius, SegmentRadius, GaugeHeight, GaugeLabelWidth float32
	PillPadding, IconPadding                                geom.Insets
	// CardRadius rounds panels, boxes and cards; RowRadius a list row;
	// TagRadius a tag.
	CardRadius, RowRadius, TagRadius     float32
	PanelPadding, BoxPadding, TagPadding geom.Insets
}

// Paint colours one control: its fill, outline and text.
type Paint struct{ Surface, Border, Ink geom.Color }

// Pill paints a pill or chip, selected or idle with idleInk text.
func (s *Style) Pill(selected bool, idleInk geom.Color) Paint {
	if selected {
		return Paint{s.Control.Selected, s.Control.SelectedBorder, s.Control.SelectedInk}
	}
	return Paint{s.Control.Idle, s.Control.IdleBorder, idleInk}
}

// Card paints a card or row that can be selected: a selected one takes the
// Selected fill and a Focus outline.
func (s *Style) Card(selected bool) Paint {
	if selected {
		return Paint{Surface: s.Surface.Selected, Border: s.Surface.Focus, Ink: s.Text.Primary}
	}
	return Paint{Surface: s.Surface.Card, Border: s.Surface.Border, Ink: s.Text.Primary}
}

// Segment paints one item of a segmented control: an idle item has no fill.
func (s *Style) Segment(selected bool) Paint {
	p := s.Pill(selected, s.Text.Secondary)
	if !selected {
		p.Surface = geom.Color{}
	}
	return p
}

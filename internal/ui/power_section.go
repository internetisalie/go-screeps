package ui

import (
	"fmt"
	"slices"
	"strings"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

// describeIndustryObject puts a factory's, deposit's, power spawn's, power bank's, power creep's
// or observer's details in d: their own sections stand for the general rows they leave out.
func describeIndustryObject(d *entityDetails, obj screeps.RoomObject, tick int64) {
	switch obj.Type {
	case "factory": // its hero row's dial stands for the cooldown
		d.factory = describeFactory(obj, tick)
	case "deposit": // its hero row and table show the cooldown and decay
		d.deposit, d.decay = describeDeposit(obj, tick), nil
	case "powerSpawn": // its gauges stand for its store
		d.powerSpawn, d.store = describePowerSpawn(obj), nil
	case "powerBank": // its hero row's dial stands for the decay
		d.powerBank, d.store, d.decay = describePowerBank(obj), nil, nil
	case "powerCreep": // its hero row and Ops gauge stand for its life and store
		d.powerCreep, d.creep, d.store = describePowerCreep(obj, tick), nil, nil
	case "observer":
		d.observer = describeObserver(obj)
	}
}

// powerSpawnDetails is a power spawn's store, whether it processed power this tick, what it has
// processed, and its owner's power total for the GPL.
type powerSpawnDetails struct {
	energy, power         int
	processing            bool
	processed, ownerPower int
}

func describePowerSpawn(obj screeps.RoomObject) *powerSpawnDetails {
	d := &powerSpawnDetails{}
	d.energy, _ = intField(obj.Store, engine.ResourceEnergy)
	d.power, _ = intField(obj.Store, engine.ResourcePower)
	d.processed, _ = intField(obj.Raw, "processed")
	d.ownerPower, _ = intField(obj.Raw, "ownerPower")
	d.processing = loggedAction(obj, "processPower")
	return d
}

// loggedAction reports whether obj logged action this tick.
func loggedAction(obj screeps.RoomObject, action string) bool {
	al, _ := obj.Raw["actionLog"].(map[string]any)
	_, ok := al[action]
	return ok
}

// powerSpawnSection is a power spawn's card body: whether it is processing, its energy and
// power, its owner's GPL and what it has processed.
type powerSpawnSection struct {
	d  *powerSpawnDetails
	th *theme.Theme
}

func (s powerSpawnSection) rows() []core.Widget {
	d, th := s.d, s.th
	sty := styleOf(th)
	power := resourceInk(th, engine.ResourcePower)
	title := "Idle"
	if d.processing {
		title = "Processing"
	}
	sub := fmt.Sprintf("1 power + %d energy a tick", engine.PowerSpawnEnergyRatio)
	icon, _ := resourceIcon(engine.ResourcePower)
	level, progress, total := engine.GPLInfo(d.ownerPower)
	return []core.Widget{
		heroRowDial(th, power, icon, title, sub, nil),
		stacked.gauge("Energy", fmt.Sprintf("%s / %s", groupThousands(d.energy), groupThousands(engine.PowerSpawnEnergyCapacity)),
			d.energy, engine.PowerSpawnEnergyCapacity, sty.Gauge.Energy, th),
		stacked.gauge("Power", fmt.Sprintf("%d / %d", d.power, engine.PowerSpawnPowerCapacity), d.power, engine.PowerSpawnPowerCapacity, power, th),
		stacked.gauge(fmt.Sprintf("GPL %d", level), fmt.Sprintf("%s / %s power to GPL %d", groupThousands(progress), groupThousands(total), level+1),
			progress, total, power, th),
		labelledLine(th, "Processed here", groupThousands(d.processed), sty.Text.Primary),
	}
}

// powerBankDetails is a power bank's power and decay, and the players whose creeps beside it
// attack it.
type powerBankDetails struct {
	power, decay, hits int
	attackers          []bankAttacker
}

// bankAttacker is a player whose creeps beside a bank attack it, and the damage their ATTACK
// parts deal it a tick.
type bankAttacker struct {
	user   string
	damage int
}

func describePowerBank(obj screeps.RoomObject) *powerBankDetails {
	d := &powerBankDetails{hits: obj.Hits}
	d.power, _ = intField(obj.Store, engine.ResourcePower)
	d.decay, _ = intField(obj.Raw, "ticksToDecay")
	return d
}

// bankAttackersOf is each player with creeps beside bank that have ATTACK parts, and the damage
// those parts deal it a tick, by name.
func bankAttackersOf(bank screeps.RoomObject, objects []screeps.RoomObject) []bankAttacker {
	damage := map[string]int{}
	for _, o := range objects {
		if o.Type != "creep" || o.User == "" || max(abs(o.X-bank.X), abs(o.Y-bank.Y)) > 1 {
			continue
		}
		for _, p := range describeCreep(o, 0).body {
			if p.typ == "attack" && !p.dead {
				damage[o.User] += engine.AttackPower
			}
		}
	}
	var out []bankAttacker
	for u, n := range damage {
		out = append(out, bankAttacker{user: u, damage: n})
	}
	slices.SortFunc(out, func(a, b bankAttacker) int { return strings.Compare(a.user, b.user) })
	return out
}

// powerBankSection is a power bank's card body: its power and decay, who attacks it and when it
// breaks at that rate.
type powerBankSection struct {
	d     *powerBankDetails
	users map[string]string
	th    *theme.Theme
}

func (s powerBankSection) rows() []core.Widget {
	d, th := s.d, s.th
	sty := styleOf(th)
	power := resourceInk(th, engine.ResourcePower)
	icon, _ := resourceIcon(engine.ResourcePower)
	dial := heroDial(th, power, groupThousands(d.decay), "decay", float32(d.decay)/engine.PowerBankDecay)
	rows := []core.Widget{heroRowDial(th, power, icon, groupThousands(d.power)+" power", "Power Bank", dial)}
	total := 0
	for _, a := range d.attackers {
		name := a.user
		if n := s.users[a.user]; n != "" {
			name = n
		}
		rows = append(rows, labelledLine(th, "Attacked by "+name, fmt.Sprintf("%s hits a tick", groupThousands(a.damage)), sty.Text.Primary))
		total += a.damage
	}
	if total > 0 {
		rows = append(rows, labelledLine(th, "Breaks in", "~"+plural((d.hits+total-1)/total, "tick"), sty.Text.Primary))
	} else {
		rows = append(rows, widgets.Muted(th, "No creeps attacking it"))
	}
	return append(rows, widgets.Muted(th, "Returns half its damage to attackers"))
}

// powerCreepDetails is a power creep's class, level, life, ops and powers, and whether powers
// are enabled in its room.
type powerCreepDetails struct {
	class        string
	level, ttl   int
	ops, opsCap  int
	powers       []powerDetail
	roomsEnabled bool
}

// powerDetail is one of a power creep's powers: its level, cooldown left of its full, and its
// effect at its level.
type powerDetail struct {
	name           string
	level          int
	cooldown, full int
	effect         float64
}

func describePowerCreep(obj screeps.RoomObject, tick int64) *powerCreepDetails {
	d := &powerCreepDetails{}
	d.class, _ = obj.Raw["className"].(string)
	d.level, _ = intField(obj.Raw, "level")
	if age, ok := intField(obj.Raw, "ageTime"); ok && tick > 0 {
		d.ttl = max(age-int(tick), 0)
	}
	d.ops, _ = intField(obj.Store, engine.ResourceOps)
	d.opsCap, _ = intField(obj.Raw, "storeCapacity")
	powers, _ := obj.Raw["powers"].(map[string]any)
	for name, v := range powers {
		m, _ := v.(map[string]any)
		p := powerDetail{name: name}
		p.level, _ = intField(m, "level")
		p.cooldown, _ = intField(m, "cooldown")
		p.full, _ = intField(m, "cooldownMax")
		p.effect, _ = m["effect"].(float64)
		d.powers = append(d.powers, p)
	}
	slices.SortFunc(d.powers, func(a, b powerDetail) int { return strings.Compare(a.name, b.name) })
	return d
}

// powersEnabledIn reports whether the controller among objects has powers enabled.
func powersEnabledIn(objects []screeps.RoomObject) bool {
	for _, o := range objects {
		if o.Type == "controller" {
			on, _ := o.Raw["isPowerEnabled"].(bool)
			return on
		}
	}
	return false
}

// powerCreepSection is a power creep's card body: its level and life, its ops, and each power
// with its cooldown.
type powerCreepSection struct {
	d  *powerCreepDetails
	th *theme.Theme
}

func (s powerCreepSection) rows() []core.Widget {
	d, th := s.d, s.th
	sty := styleOf(th)
	ink := sty.Icon.Entity["powerCreep"]
	icon, _ := icons.Entity("powerCreep")
	class := "Operator"
	if d.class != "" {
		class = strings.ToUpper(d.class[:1]) + d.class[1:]
	}
	dial := heroDial(th, ink, groupThousands(d.ttl), "TTL", float32(d.ttl)/engine.PowerCreepLifeTime)
	ops := resourceInk(th, engine.ResourceOps)
	rows := []core.Widget{
		heroRowDial(th, ink, icon, fmt.Sprintf("Level %d", d.level), class, dial),
		stacked.gauge("Ops", fmt.Sprintf("%d / %d", d.ops, d.opsCap), d.ops, max(d.opsCap, 1), ops, th),
	}
	if len(d.powers) > 0 {
		rows = append(rows, widgets.Muted(th, "Powers"))
		for _, p := range d.powers {
			rows = append(rows, powerRow(th, p, ops))
		}
	}
	enabled, col := "Room powers not enabled", sty.Text.Secondary
	if d.roomsEnabled {
		enabled, col = "Room powers enabled ✓", sty.Gauge.Health
	}
	return append(rows, basic.Text{Content: enabled, Style: th.Text.Caption.WithWeight(600).WithColor(col)})
}

// powerRowDial is the side in pixels of a power's cooldown dial.
const powerRowDial = 38

// powerRow is one power: its name, level and effect, and a dial of its cooldown.
func powerRow(th *theme.Theme, p powerDetail, ink geom.Color) core.Widget {
	sty := styleOf(th)
	sub := fmt.Sprintf("level %d", p.level)
	if p.name == "GENERATE_OPS" && p.effect > 0 {
		sub += fmt.Sprintf("  +%g ops", p.effect)
	}
	fraction := float32(0)
	if p.full > 0 {
		fraction = float32(p.cooldown) / float32(p.full)
	}
	count := "Ready"
	if p.cooldown > 0 {
		count = fmt.Sprintf("%d", p.cooldown)
	}
	dial := basic.SizedBox{Width: powerRowDial, Height: powerRowDial, Child: basic.Stack{
		Alignment: layout.AlignCenter, Fit: layout.StackExpand,
		Children: []core.Widget{
			control.CustomPaint{Painter: ringGauge{fraction: fraction, track: theme.Over(sty.Surface.Card, sty.Text.Secondary, .15), fill: ink}},
			basic.Center{Child: basic.Text{Content: count, Style: th.Text.Caption.WithSize(9.5).WithWeight(700)}},
		},
	}}
	return basic.Container{
		Radius: 6, Padding: geom.Symmetric(8, 4),
		Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
			basic.Expanded{Child: basic.Column{Size: layout.MainMin, Spacing: 1, Children: []core.Widget{
				basic.Text{Content: powerName(p.name), Style: th.Text.Caption.WithWeight(700).WithColor(ink).WithMaxLines(1)},
				basic.Text{Content: sub, Style: widgets.MutedStyle(th).WithMaxLines(1)},
			}}},
			dial,
		}},
	}
}

// observerDetails is the room an observer observes this tick, and the room it last observed
// and how many ticks ago.
type observerDetails struct {
	room, last string
	ago        int
}

func describeObserver(obj screeps.RoomObject) *observerDetails {
	d := &observerDetails{}
	d.room, _ = obj.Raw["observeRoom"].(string)
	d.last, _ = obj.Raw["lastObserved"].(string)
	d.ago, _ = intField(obj.Raw, "lastObservedAgo")
	return d
}

// observerSection is an observer's card body: the room it observes this tick, or the room it
// last observed and when, and its range.
type observerSection struct {
	d  *observerDetails
	th *theme.Theme
}

func (s observerSection) rows() []core.Widget {
	d, th := s.d, s.th
	ink := styleOf(th).Icon.Entity["observer"]
	icon := icons.Glyph("eye")
	title, sub := "Idle", fmt.Sprintf("Range %d rooms", engine.ObserverRange)
	switch {
	case d.room != "":
		title = "Observing " + d.room
	case d.last != "":
		title = "Observed " + d.last
		sub = plural(d.ago, "tick") + " ago · " + sub
	}
	return []core.Widget{heroRowDial(th, ink, icon, title, sub, nil)}
}

// powerCreepLine is one of a bot's power creeps in its card: its icon, name and level, and its
// ticks to live and ops when it is in the world.
func powerCreepLine(th *theme.Theme, pc engine.PowerCreepStatus) core.Widget {
	sty := styleOf(th)
	ink := sty.Icon.Entity["powerCreep"]
	muted := widgets.MutedStyle(th).WithMaxLines(1)
	icon, _ := icons.Entity("powerCreep")
	children := []core.Widget{
		basic.Icon{Path: icon, Size: 14, Color: ink},
		basic.Flexible{Child: basic.Text{Content: pc.Name, Style: th.Text.Caption.WithColor(th.Color.Ink).WithMaxLines(1)}},
		basic.Container{
			Radius: 4, Padding: geom.Symmetric(5, 1), Color: theme.Over(sty.Surface.Card, ink, .18),
			Child: basic.Text{Content: fmt.Sprintf("Op %d", pc.Level), Style: th.Text.Caption.WithSize(10).WithWeight(700).WithColor(ink)},
		},
	}
	if pc.Spawned {
		children = append(children,
			basic.Text{Content: "TTL " + groupThousands(pc.TTL), Style: muted},
			basic.Text{Content: plural(pc.Ops, "op"), Style: muted.WithColor(resourceInk(th, engine.ResourceOps))})
	} else {
		children = append(children, basic.Text{Content: "not spawned", Style: muted})
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: children}
}

// powerName is a power's constant name as words: GENERATE_OPS is "Generate ops".
func powerName(name string) string {
	words := strings.ToLower(strings.ReplaceAll(name, "_", " "))
	if words == "" {
		return ""
	}
	return strings.ToUpper(words[:1]) + words[1:]
}

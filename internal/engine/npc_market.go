package engine

import (
	"fmt"
	"math"
	"sort"
)

// The NPC market maker. NPCs buy the base minerals and every commodity, and sell the base
// minerals, from the highway crossroads nearest the world's rooms, so a colony always has a
// price to trade at. Prices drift deterministically by resource and tick, and orders refill on a
// schedule; neither responds to what players supply. The base prices are this simulation's
// own: the reference engine has no NPC market (the MMO's NPC orders come from its backend).
const (
	// NPCBuyMargin and NPCSellMargin scale a resource's base price into what NPCs pay and ask,
	// so buying from NPCs and selling back always loses.
	NPCBuyMargin  = 0.8
	NPCSellMargin = 1.25
	// NPCPriceDrift is how far a price strays from its base, either way, as a fraction.
	NPCPriceDrift = 0.25
	// NPCRefillTicks is how often NPC orders refill to their full amount.
	NPCRefillTicks = 100
	// npcAmountBudget is the credits' worth of an NPC order at base price; npcMinAmount and
	// npcMaxAmount bound its amount.
	npcAmountBudget = 20000
	npcMinAmount    = 10
	npcMaxAmount    = 20000
)

// npcBasePrice is each resource's base price in credits. Ghodium and the lab compounds are
// priced from their reagents (withCompoundPrices), and the bars and the commodities a factory
// makes with no level from their components (withCommodityPrices); above those, each commodity
// level is worth about five of the one below. NPCs buy power but do not sell it, so GPL is had
// only by cracking banks. Ops, which a power creep makes from nothing, buy cheap.
var npcBasePrice = withCommodityPrices(withCompoundPrices(map[string]float64{
	ResourceHydrogen: 1, ResourceOxygen: 1,
	ResourceUtrium: 1.5, ResourceLemergium: 1.5, ResourceKeanium: 1.5, ResourceZynthium: 1.5,
	ResourceCatalyst: 3,

	ResourceSilicon: 5, ResourceMetal: 5, ResourceBiomass: 5, ResourceMist: 5,

	ResourcePower: 10, ResourceOps: 2,

	ResourceBattery:   8,
	ResourceComposite: 50, ResourceCrystal: 50, ResourceLiquid: 50,

	ResourceSwitch: 400, ResourcePhlegm: 400, ResourceTube: 400, ResourceConcentrate: 400,
	ResourceTransistor: 2000, ResourceTissue: 2000, ResourceFixtures: 2000, ResourceExtract: 2000,
	ResourceMicrochip: 10000, ResourceMuscle: 10000, ResourceFrame: 10000, ResourceSpirit: 10000,
	ResourceCircuit: 40000, ResourceOrganoid: 40000, ResourceHydraulics: 40000, ResourceEmanation: 40000,
	ResourceDevice: 150000, ResourceOrganism: 150000, ResourceMachine: 150000, ResourceEssence: 150000,
}))

// compoundMarkup is what a reaction adds to its reagents' worth: one unit of each makes one of
// the product, so a colony that reacts its own minerals sells for a fifth more than raw, while
// reacting minerals bought from the NPCs (at 1.25) to sell them back (at 0.8) still loses.
const compoundMarkup = 1.2

// withCompoundPrices adds to prices every product of REACTIONS, priced at its two reagents'
// prices times compoundMarkup, reagents first.
func withCompoundPrices(prices map[string]float64) map[string]float64 {
	var price func(res string) float64
	price = func(res string) float64 {
		if p, ok := prices[res]; ok {
			return p
		}
		a, b, ok := ReactionReagents(res)
		if !ok {
			return 0
		}
		p := (price(a) + price(b)) * compoundMarkup
		prices[res] = p
		return p
	}
	for product := range ReactionTime {
		price(product)
	}
	return prices
}

// withCommodityPrices adds to prices every product of a COMMODITIES recipe with no level not
// priced already: its components' worth for one unit, times compoundMarkup, components first.
// Energy counts for nothing, as NPCs do not trade it; the battery, made of energy alone, keeps
// its own price.
func withCommodityPrices(prices map[string]float64) map[string]float64 {
	var price func(res string) float64
	price = func(res string) float64 {
		if p, ok := prices[res]; ok || res == ResourceEnergy {
			return p
		}
		recipe, ok := Commodities[res]
		if !ok || recipe.Level != 0 {
			return 0
		}
		worth := 0.0
		for c, n := range recipe.Components {
			worth += price(c) * float64(n)
		}
		p := worth / float64(recipe.Amount) * compoundMarkup
		prices[res] = p
		return p
	}
	for product, recipe := range Commodities {
		if recipe.Level == 0 {
			price(product)
		}
	}
	return prices
}

// npcSells is what NPCs sell as well as buy: the base minerals.
var npcSells = map[string]bool{
	ResourceHydrogen: true, ResourceOxygen: true, ResourceUtrium: true, ResourceLemergium: true,
	ResourceKeanium: true, ResourceZynthium: true, ResourceCatalyst: true,
}

// NPCPriceFactor is the drift on res's base price at tick: a hashed draw in
// [1-NPCPriceDrift, 1+NPCPriceDrift] each market day, interpolated linearly between days.
func NPCPriceFactor(res string, tick int64) float64 {
	day := tick / MarketDayTicks
	frac := float64(tick%MarketDayTicks) / MarketDayTicks
	draw := func(d int64) float64 {
		return 1 - NPCPriceDrift + 2*NPCPriceDrift*mineralRandom("npc-market:"+res, d, 0)
	}
	return draw(day) + (draw(day+1)-draw(day))*frac
}

// npcPrice is what NPCs pay (buy) or ask (sell) for res at tick, in millicredits.
func npcPrice(res, typ string, tick int64) int64 {
	margin := NPCBuyMargin
	if typ == OrderSell {
		margin = NPCSellMargin
	}
	return max(1, ToMillicredits(npcBasePrice[res]*margin*NPCPriceFactor(res, tick)))
}

// npcAmount is an NPC order's full amount of res.
func npcAmount(res string) int {
	return min(npcMaxAmount, max(npcMinAmount, int(math.Round(npcAmountBudget/npcBasePrice[res]))))
}

// npcMarketRooms are the highway crossroads nearest the world's rooms, sorted: each room's
// coordinates rounded to the nearest multiple of 10, on its own side of the 0 line.
func npcMarketRooms(w *World) []string {
	names := w.sortedRoomNamesLocked()
	if w.npcMarket != nil {
		return w.npcMarket
	}
	seen := map[string]bool{}
	out := []string{}
	for _, name := range names {
		var ew, ns byte
		var x, y int
		if _, err := fmt.Sscanf(name, "%c%d%c%d", &ew, &x, &ns, &y); err != nil {
			continue
		}
		c := fmt.Sprintf("%c%d%c%d", ew, (x+5)/10*10, ns, (y+5)/10*10)
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	sort.Strings(out)
	w.npcMarket = out
	return out
}

// npcOrderID is the ID of the NPC's typ order for res.
func npcOrderID(typ, res string) string { return "npc-" + typ + "-" + res }

// npcUpkeep places any missing NPC order, reprices every one for this tick, places it in its
// resource's crossroads room, and refills them every NPCRefillTicks.
func (m *marketTick) npcUpkeep() {
	rooms := npcMarketRooms(m.w)
	if len(rooms) == 0 {
		return
	}
	resources := make([]string, 0, len(npcBasePrice))
	for res := range npcBasePrice {
		resources = append(resources, res)
	}
	sort.Strings(resources)
	refill := m.botTime%NPCRefillTicks == 0
	for _, res := range resources {
		room := rooms[int(mineralRandom("npc-room:"+res, 0, 0)*float64(len(rooms)))]
		for _, typ := range []string{OrderBuy, OrderSell} {
			if typ == OrderSell && !npcSells[res] {
				continue
			}
			o := m.w.orders[npcOrderID(typ, res)]
			full := refill || o == nil
			if o == nil {
				o = &Order{ID: npcOrderID(typ, res), Created: m.botTime, Type: typ, ResourceType: res}
				m.w.orders[o.ID] = o
			}
			if full {
				o.TotalAmount = npcAmount(res)
				o.RemainingAmount = o.TotalAmount
			}
			o.Price = m.w.shockedPrice(res, npcPrice(res, typ, m.botTime))
			o.RoomName = room
			o.Amount = o.RemainingAmount
			o.Active = o.Amount > 0
		}
	}
}

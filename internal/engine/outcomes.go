package engine

// ColonyOutput counts work committed by the engine, including neutral roads
// built by the colony. Enabled only for replay diagnostics, never persisted.
//
// The market counts are the colony's deals, whichever side made them: MineralsSold and
// MineralsBought are units of resources other than energy, and MarketVolume is the credits
// those deals moved, energy included, in millicredits. CompoundsReacted is the units its labs'
// runReaction made, PartsBoosted the creep parts its labs' boostCreep boosted, and
// CommoditiesProduced the units its factories made. DepositsHarvested is the units its creeps
// harvested from deposits, and CommoditiesSold the units of deposit commodities (IsDepositCommodity)
// its deals sold, also counted in MineralsSold. PowerHarvested is the power its creeps took from
// power banks' ruins or picked up in highway rooms, and PowerProcessed the units its power spawns
// processed. LevelledProduced and LevelledSold count, within CommoditiesProduced and
// CommoditiesSold, the commodities of a factory level.
type ColonyOutput struct {
	EnergyDelivered, BuildProgress, StructuresCompleted, UpgradeProgress, CreepsSpawned int64
	MineralsExtracted, MineralsSold, MineralsBought, MarketVolume                       int64
	CompoundsReacted, PartsBoosted, CommoditiesProduced                                 int64
	DepositsHarvested, CommoditiesSold                                                  int64
	PowerHarvested, PowerProcessed                                                      int64
	LevelledProduced, LevelledSold                                                      int64
}

// depositCommodities are the factory products made, at some step, from a deposit resource.
var depositCommodities = func() map[string]bool {
	from := map[string]bool{}
	for _, d := range DepositTypes {
		from[d] = true
	}
	out := map[string]bool{}
	for grew := true; grew; {
		grew = false
		for product, recipe := range Commodities {
			if out[product] {
				continue
			}
			for c := range recipe.Components {
				if from[c] || out[c] {
					out[product], grew = true, true
					break
				}
			}
		}
	}
	return out
}()

// IsDepositCommodity is whether res is a factory product made, at some step, from a deposit
// resource: wire, cell, alloy and condensate and everything made from them.
func IsDepositCommodity(res string) bool { return depositCommodities[res] }

func (w *World) TrackOutput() {
	w.Lock()
	defer w.Unlock()
	w.output = make(map[string]*ColonyOutput)
	for id := range w.Users {
		w.output[id] = new(ColonyOutput)
	}
}

func (w *World) ColonyOutput(id string) ColonyOutput {
	w.RLock()
	defer w.RUnlock()
	if o := w.output[id]; o != nil {
		return *o
	}
	return ColonyOutput{}
}

// noteTrade counts one deal of amount res at cost millicredits for user, a player.
// Caller holds the write lock.
func (w *World) noteTrade(user, res string, amount int, cost int64, sold bool) {
	o := w.output[user]
	if o == nil {
		return
	}
	o.MarketVolume += cost
	switch {
	case res == ResourceEnergy:
	case sold:
		o.MineralsSold += int64(amount)
		if IsDepositCommodity(res) {
			o.CommoditiesSold += int64(amount)
			if Commodities[res].Level > 0 {
				o.LevelledSold += int64(amount)
			}
		}
	default:
		o.MineralsBought += int64(amount)
	}
}

// notePowerTaken counts power actor took from target, a ruin or a dropped resource: a power
// bank's ruin, or power on the ground in a highway room. Caller holds the write lock.
func (w *World) notePowerTaken(actor, target *Entity, res string, n int) {
	o := w.output[actor.User]
	if o == nil || res != ResourcePower || n <= 0 {
		return
	}
	bankRuin := target.Type == TypeRuin && target.Ruin != nil && target.Ruin.Type == StructurePowerBank
	if bankRuin || target.Type == TypeResource && IsHighwayRoom(target.Room) {
		o.PowerHarvested += int64(n)
	}
}

// noteLabs counts compound units user's labs reacted and creep parts they boosted. Caller
// holds the write lock.
func (w *World) noteLabs(user string, reacted, boosted int) {
	if o := w.output[user]; o != nil {
		o.CompoundsReacted += int64(reacted)
		o.PartsBoosted += int64(boosted)
	}
}

// EnergyLedger counts a player's energy since the world was made or loaded: Harvested from
// sources, and Spent on spawning and renewing creeps, building, repairing, upgrading and tower
// actions. It is not saved.
type EnergyLedger struct{ Harvested, Spent int64 }

// EnergyLedger returns user's energy counts.
func (w *World) EnergyLedger(user string) EnergyLedger {
	w.RLock()
	defer w.RUnlock()
	if l := w.energy[user]; l != nil {
		return *l
	}
	return EnergyLedger{}
}

// ledgerLocked is user's ledger, made on first use. Caller holds the write lock.
func (w *World) ledgerLocked(user string) *EnergyLedger {
	if w.energy == nil {
		w.energy = map[string]*EnergyLedger{}
	}
	l := w.energy[user]
	if l == nil {
		l = new(EnergyLedger)
		w.energy[user] = l
	}
	return l
}

func (w *World) noteHarvested(user string, n int) {
	if user != "" && n > 0 {
		w.ledgerLocked(user).Harvested += int64(n)
	}
}

func (w *World) noteSpent(user string, n int) {
	if user != "" && n > 0 {
		w.ledgerLocked(user).Spent += int64(n)
	}
}

// UserStock is every resource user holds in its structures and creeps, across all rooms.
func (w *World) UserStock(user string) map[string]int {
	w.RLock()
	defer w.RUnlock()
	stock := map[string]int{}
	for _, room := range w.Rooms {
		for _, e := range room.Entities {
			if e.User != user {
				continue
			}
			for res, n := range e.Store {
				if n > 0 {
					stock[res] += n
				}
			}
		}
	}
	return stock
}

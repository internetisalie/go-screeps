package engine

import "fmt"

// ProduceRequest is StructureFactory.produce(resourceType).
type ProduceRequest struct {
	FactoryID, ResourceType string
}

// QueueProduce validates produce as game/structures.js does and queues it. A second call on a
// factory this tick replaces the first, as intents.set does.
func (w *World) QueueProduce(user string, r ProduceRequest) int {
	return w.queueActor(user, r.FactoryID, false, r.validate, func(p *pendingRequests) {
		for i, q := range p.produces {
			if q.FactoryID == r.FactoryID {
				p.produces[i] = r
				return
			}
		}
		p.produces = append(p.produces, r)
	})
}

func (r ProduceRequest) validate(v actorContext) int {
	f := v.actor
	if f.Type != StructureFactory {
		return ErrInvalidTarget
	}
	if f.CooldownTime > v.w.GameTime {
		return ErrTired
	}
	recipe, ok := Commodities[r.ResourceType]
	if !ok {
		return ErrInvalidArgs
	}
	if recipe.Level != 0 && recipe.Level != f.Level {
		return ErrInvalidTarget
	}
	if !structureActive(v.room, f) {
		return ErrRCLNotEnough
	}
	return produceStoreCode(f, recipe, v.w.GameTime)
}

// produceStoreCode is produce's last checks at time (Game.time in the API, gameTime when it runs):
// a recipe with a level needs the factory operated at that level until at least then, and the
// store must hold the components and room for the product.
func produceStoreCode(f *Entity, recipe Commodity, time int64) int {
	if recipe.Level != 0 && f.Level > 0 {
		if eff := f.powerEffect(PwrOperateFactory); eff == nil || eff.Level != recipe.Level || eff.EndTime < time {
			return ErrBusy
		}
	}
	used := 0
	for res, n := range recipe.Components {
		if f.Store[res] < n {
			return ErrNotEnoughResources
		}
		used += n
	}
	// structures.js also refuses no storeCapacity, which this already does: a store holds its
	// components, and a recipe makes at least 1.
	if f.UsedCapacity("")-used+recipe.Amount > f.StoreCapacity {
		return ErrFull
	}
	return OK
}

// processProduces runs factories/produce.js for each queued produce, checking again against the
// tick the bots saw.
func processProduces(w *World, requests []ProduceRequest) {
	now := w.GameTime - 1
	for _, r := range requests {
		f := w.getEntityLocked(r.FactoryID)
		if f == nil || f.Type != StructureFactory {
			continue
		}
		room := w.Rooms[f.Room]
		recipe, ok := Commodities[r.ResourceType]
		if !ok || room == nil || recipe.Level != 0 && recipe.Level != f.Level || f.CooldownTime > now ||
			!structureActive(room, f) || produceStoreCode(f, recipe, now) != OK {
			continue
		}
		for res, n := range recipe.Components {
			f.Store[res] -= n
			if f.Store[res] == 0 {
				delete(f.Store, res)
			}
			addCount(&f.Used, res, n)
		}
		f.Store[r.ResourceType] += recipe.Amount
		f.CooldownTime = now + int64(recipe.Cooldown)
		f.SetAction("produce", f.X, f.Y)
		w.noteProduced(room, f, r.ResourceType, recipe.Amount)
	}
}

// EventFactory is the world event kind of a factory starting a new product.
const EventFactory = "factory"

// noteProduced counts what a factory made, toward its player's output and its own, and records
// an event when it makes something other than the last thing it made.
func (w *World) noteProduced(room *Room, f *Entity, product string, amount int) {
	if o := w.output[f.User]; o != nil {
		o.CommoditiesProduced += int64(amount)
		if Commodities[product].Level > 0 {
			o.LevelledProduced += int64(amount)
		}
	}
	addCount(&f.Made, product, amount)
	if product == f.LabProduct {
		return
	}
	f.LabProduct = product
	w.recordEventLocked(room.Name, EventFactory, fmt.Sprintf("%s's factory began %s", w.userNameLocked(f.User), product), f)
}

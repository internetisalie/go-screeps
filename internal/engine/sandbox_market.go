package engine

import (
	"errors"
	"fmt"
	"math"
)

// shockedPrice is price scaled by res's sandbox price shock, if it has one (caller holds w.mu).
func (w *World) shockedPrice(res string, price int64) int64 {
	if f, ok := w.priceShock[res]; ok {
		return max(1, int64(math.Round(float64(price)*f)))
	}
	return price
}

// SandboxPriceShock scales res's NPC prices by factor from the next tick on, until cleared
// with a factor of 1. Player orders keep their prices.
func (w *World) SandboxPriceShock(res string, factor float64) error {
	if _, ok := npcBasePrice[res]; !ok {
		return fmt.Errorf("NPCs do not trade %s", res)
	}
	if factor <= 0 {
		return errors.New("a price shock must be above 0")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if factor == 1 {
		delete(w.priceShock, res)
		return nil
	}
	if w.priceShock == nil {
		w.priceShock = map[string]float64{}
	}
	w.priceShock[res] = factor
	return nil
}

// SandboxNPCOrder places an NPC order of typ for amount of res at the NPCs' price now, in
// res's NPC room. Unlike the NPCs' own orders it is never refilled or repriced.
func (w *World) SandboxNPCOrder(typ, res string, amount int) error {
	if typ != OrderBuy && typ != OrderSell {
		return fmt.Errorf("no order type %q", typ)
	}
	if _, ok := npcBasePrice[res]; !ok || amount <= 0 {
		return fmt.Errorf("NPCs do not trade %d %s", amount, res)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	rooms := npcMarketRooms(w)
	if len(rooms) == 0 {
		return errors.New("no room for an NPC order")
	}
	o := &Order{
		ID: w.nextEntityID("npc-sandbox"), Created: w.GameTime, Type: typ, ResourceType: res,
		Price: w.shockedPrice(res, npcPrice(res, typ, w.GameTime)), TotalAmount: amount, RemainingAmount: amount, Amount: amount,
		RoomName: rooms[int(mineralRandom("npc-room:"+res, 0, 0)*float64(len(rooms)))], Active: true,
	}
	if w.orders == nil {
		w.orders = map[string]*Order{}
	}
	w.orders[o.ID] = o
	return nil
}

// SandboxStock adds amount of res to the room owner's storage, or its terminal when it has no
// storage, up to what the store holds. It returns what went in.
func (w *World) SandboxStock(room, res string, amount int) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	r := w.Rooms[room]
	if r == nil {
		return 0, fmt.Errorf("no room %s", room)
	}
	ctrl := r.FindController()
	if ctrl == nil || ctrl.User == "" {
		return 0, fmt.Errorf("nobody owns %s", room)
	}
	var store *Entity
	for _, e := range r.Entities {
		if e.User != ctrl.User {
			continue
		}
		if e.Type == StructureStorage || e.Type == StructureTerminal && store == nil {
			store = e
		}
	}
	if store == nil {
		return 0, fmt.Errorf("%s has no storage or terminal", room)
	}
	n := min(amount, store.FreeCapacity(res))
	if n > 0 {
		store.AddStore(res, n)
	}
	return n, nil
}

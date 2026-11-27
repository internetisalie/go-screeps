package engine

import "math"

const (
	LINK_CAPACITY   = 800
	LINK_COOLDOWN   = 1
	LINK_LOSS_RATIO = 0.03
)

func processLinks(w *World, roomNames []string, intents []Intent) {
	transferred := make(map[string]bool)
	for _, in := range intents {
		link := w.getEntityLocked(in.ActorID)
		if link == nil || link.Type != STRUCTURE_LINK || link.Cooldown > 0 || link.Hits <= 0 {
			continue
		}
		room := w.Rooms[link.Room]
		if room == nil {
			continue
		}
		target := room.Entities[in.TargetID]
		if target == nil || target.Type != STRUCTURE_LINK || target.User != link.User || target.ID == link.ID {
			continue
		}
		amt := in.Amount
		if amt <= 0 {
			amt = link.UsedCapacity(RESOURCE_ENERGY)
		}
		if free := target.FreeCapacity(RESOURCE_ENERGY); amt > free {
			amt = free
		}
		sent := link.SubStore(RESOURCE_ENERGY, amt)
		if sent <= 0 {
			continue
		}
		loss := int(math.Ceil(float64(sent) * LINK_LOSS_RATIO))
		received := sent - loss
		if received > 0 {
			target.AddStore(RESOURCE_ENERGY, received)
		}
		link.Cooldown = ChebyshevDist(link.X, link.Y, target.X, target.Y) * LINK_COOLDOWN
		transferred[link.ID] = true
	}

	// Decrement cooldown on links that did not transfer this tick.
	for _, rName := range roomNames {
		room := w.Rooms[rName]
		for _, e := range room.Entities {
			if e.Type == STRUCTURE_LINK && e.Cooldown > 0 && !transferred[e.ID] {
				e.Cooldown--
			}
		}
	}
}

package engine

import "math"

const (
	LinkCapacity  = 800
	LinkCooldown  = 1
	LinkLossRatio = 0.03
)

func processLinks(w *World, roomNames []string, intents []LinkTransferRequest) {
	transferLinkEnergy(intents, w)

	// links/tick.js runs after the transfer intents and counts down every link, including one
	// that sent this tick: a send over distance d shows cooldown d-1 on the next turn.
	for _, rName := range roomNames {
		room := w.Rooms[rName]
		for _, e := range room.Entities {
			if e.Type == StructureLink && e.Cooldown > 0 {
				e.Cooldown--
			}
		}
	}
}

func transferLinkEnergy(intents []LinkTransferRequest, w *World) {
	for _, in := range intents {
		link, target := linkTransferPair(in, w)
		if link == nil {
			continue
		}
		amt := in.Amount
		if amt <= 0 {
			amt = link.UsedCapacity(ResourceEnergy)
		}
		if free := target.FreeCapacity(ResourceEnergy); amt > free {
			amt = free
		}
		sent := link.SubStore(ResourceEnergy, amt)
		if sent <= 0 {
			continue
		}
		loss := int(math.Ceil(float64(sent) * LinkLossRatio))
		received := sent - loss
		if received > 0 {
			target.AddStore(ResourceEnergy, received)
		}
		if room := w.Rooms[link.Room]; room != nil {
			room.logTransfer(link, target, ResourceEnergy, sent)
			w.noteFlow(room.Name, FlowMove, endOf(link), endOf(target), received)
		}
		link.Cooldown = ChebyshevDist(link.X, link.Y, target.X, target.Y) * LinkCooldown
	}
}

// linkTransferPair returns the sending and receiving links of a transfer, or
// nils when the transfer cannot happen this tick.
func linkTransferPair(in LinkTransferRequest, w *World) (link, target *Entity) {
	link = w.getEntityLocked(in.ActorID)
	if link == nil || link.Type != StructureLink || link.Cooldown > 0 || link.Hits <= 0 {
		return nil, nil
	}
	room := w.Rooms[link.Room]
	if room == nil || !structureActive(room, link) {
		return nil, nil
	}
	target = room.Entities[in.TargetID]
	if target == nil || target.Type != StructureLink || target.User != link.User || target.ID == link.ID {
		return nil, nil
	}
	return link, target
}

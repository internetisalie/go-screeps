package engine

import "math"

const (
	LinkCapacity  = 800
	LinkCooldown  = 1
	LinkLossRatio = 0.03
)

// tickLinks is links/tick.js: it runs after the transfer intents and counts down every link,
// including one that sent this tick, so a send over distance d shows cooldown d-1 on the next
// turn.
func tickLinks(w *World, roomNames []string) {
	for _, rName := range roomNames {
		room := w.Rooms[rName]
		for _, e := range room.Entities {
			if e.Type == StructureLink && e.Cooldown > 0 {
				e.Cooldown--
			}
		}
	}
}

// linkTransfer is a queued transferEnergy. It runs among the creep intents, in the order the
// bot first gave each object an intent (processor.js), so a creep can withdraw energy a link
// received earlier in the tick, and a link can send energy a creep put in earlier.
type linkTransfer LinkTransferRequest

func (l linkTransfer) key() creepActionKey { return creepActionKey{l.ActorID, kindLinkTransfer} }

func (l linkTransfer) validate(v actorContext) int {
	code, _ := LinkTransferRequest(l).validate(v)
	return code
}

// apply is processor/intents/links/transfer.js: the transfer is dropped if the link has less
// energy than the call asked for (a creep withdrew some earlier in the tick), and an amount
// past the target's free space is cut to fit.
func (l linkTransfer) apply(ctx creepContext) {
	link, target := linkTransferPair(LinkTransferRequest(l), ctx.w)
	if link == nil || link.UsedCapacity(ResourceEnergy) < l.Amount {
		return
	}
	amt := min(l.Amount, target.FreeCapacity(ResourceEnergy))
	if amt <= 0 {
		return
	}
	link.SubStore(ResourceEnergy, amt)
	loss := int(math.Ceil(float64(amt) * LinkLossRatio))
	received := amt - loss
	if received > 0 {
		target.AddStore(ResourceEnergy, received)
	}
	ctx.room.logTransfer(link, target, ResourceEnergy, amt)
	ctx.w.noteFlow(ctx.room.Name, FlowMove, ResourceEnergy, endOf(link), endOf(target), received)
	link.Cooldown = ChebyshevDist(link.X, link.Y, target.X, target.Y) * LinkCooldown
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

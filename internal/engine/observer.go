package engine

// Observers (game/structures.js observeRoom, processor.js, driver/lib/runtime/data.js): an
// observer gives its owner vision of one room within OBSERVER_RANGE on the tick after it is
// told to.

const StructureObserver = "observer"

const (
	ObserverHits  = 500
	ObserverRange = 10
)

// ObserveRoomRequest is StructureObserver.observeRoom(roomName).
type ObserveRoomRequest struct{ ObserverID, RoomName string }

// QueueObserveRoom validates observeRoom as game/structures.js does and queues it. A later call
// on the same observer this tick replaces an earlier one, as intents.set does.
func (w *World) QueueObserveRoom(user string, r ObserveRoomRequest) int {
	return w.queueActor(user, r.ObserverID, false, r.validate, func(p *pendingRequests) {
		for i, q := range p.observes {
			if q.ObserverID == r.ObserverID {
				p.observes[i] = r
				return
			}
		}
		p.observes = append(p.observes, r)
	})
}

func (r ObserveRoomRequest) validate(v actorContext) int {
	if v.actor.Type != StructureObserver {
		return ErrInvalidTarget
	}
	if !terminalRoomName.MatchString(r.RoomName) {
		return ErrInvalidArgs
	}
	if !structureActive(v.room, v.actor) {
		return ErrRCLNotEnough
	}
	if !withinObserverRange(v.actor.Room, r.RoomName) {
		return ErrNotInRange
	}
	return OK
}

// withinObserverRange reports whether target is at most OBSERVER_RANGE rooms from from along
// each axis. PWR_OPERATE_OBSERVER, which lifts the limit, is not modelled yet.
func withinObserverRange(from, target string) bool {
	fx, fy, ok1 := ParseRoomCoords(from)
	tx, ty, ok2 := ParseRoomCoords(target)
	return ok1 && ok2 && abs(tx-fx) <= ObserverRange && abs(ty-fy) <= ObserverRange
}

// applyObserves is processor.js's observer intent: the observer records the room, which its
// owner sees on the next turn. The tick's start has cleared every observer's last room, so one
// not told again sees nothing more. The observer keeps the room and tick as its last
// observation, which the viewer shows until the next.
func applyObserves(w *World, requests []ObserveRoomRequest) {
	for _, r := range requests {
		if o := w.getEntityLocked(r.ObserverID); o != nil && o.Type == StructureObserver {
			o.ObserveRoom = r.RoomName
			o.LastObserved, o.LastObservedTime = r.RoomName, w.GameTime
		}
	}
}

// ObservedRoomsLocked is the rooms userID's observers are watching this turn.
func (w *World) ObservedRoomsLocked(userID string) []string {
	var out []string
	for _, room := range w.Rooms {
		for _, e := range room.Entities {
			if e.Type == StructureObserver && e.User == userID && e.ObserveRoom != "" {
				out = append(out, e.ObserveRoom)
			}
		}
	}
	return out
}

package engine

// Room event log (Room.getEventLog, constants.js EVENT_*): what happened in each room during
// the last tick. Step clears the log and the tick's actions append to it, so between steps a
// bot reads the events of the tick just processed, as the reference serves the previous tick's.
const (
	EventAttack            = 1
	EventObjectDestroyed   = 2
	EventAttackController  = 3
	EventBuild             = 4
	EventHarvest           = 5
	EventHeal              = 6
	EventRepair            = 7
	EventReserveController = 8
	EventUpgradeController = 9
	EventExit              = 10
	EventPower             = 11
	EventTransfer          = 12
)

// EVENT_ATTACK_TYPE_* and EVENT_HEAL_TYPE_*.
const (
	EventAttackTypeMelee      = 1
	EventAttackTypeRanged     = 2
	EventAttackTypeRangedMass = 3
	EventAttackTypeDismantle  = 4
	EventAttackTypeHitBack    = 5
	EventAttackTypeNuke       = 6

	EventHealTypeMelee  = 1
	EventHealTypeRanged = 2
)

// RoomEvent is one entry of a room's event log, shaped as the reference's JSON.
type RoomEvent struct {
	Event    int            `json:"event"`
	ObjectID string         `json:"objectId"`
	Data     map[string]any `json:"data,omitempty"`
}

func (r *Room) logEvent(event int, objectID string, data map[string]any) {
	r.events = append(r.events, RoomEvent{Event: event, ObjectID: objectID, Data: data})
}

// logAttack records damage dealt by actor to target (_damage.js).
func (r *Room) logAttack(actor, target *Entity, damage, attackType int) {
	r.logEvent(EventAttack, actor.ID, map[string]any{"targetId": target.ID, "damage": damage, "attackType": attackType})
}

// logTransfer records amount of res moving from one object to another (transfer.js,
// withdraw.js, links/transfer.js).
func (r *Room) logTransfer(from, to *Entity, res string, amount int) {
	r.logEvent(EventTransfer, from.ID, map[string]any{"targetId": to.ID, "resourceType": res, "amount": amount})
}

// logDestroyed records an object's destruction; typ is "creep" or the structure type.
func (r *Room) logDestroyed(e *Entity, typ string) {
	r.logEvent(EventObjectDestroyed, e.ID, map[string]any{"type": typ})
}

// RoomEventLog returns the room's events from the last tick.
func (w *World) RoomEventLog(room string) []RoomEvent {
	w.mu.RLock()
	defer w.mu.RUnlock()
	r := w.Rooms[room]
	if r == nil {
		return nil
	}
	return append([]RoomEvent(nil), r.events...)
}

package engine

import (
	"math"
	"regexp"
	"sort"
	"strings"
)

// TransactionHistoryMax is how many terminal transactions the world keeps, newest last.
// Game.market shows each player its last 100 incoming and 100 outgoing; the world keeps
// enough for that across several players without growing forever.
const TransactionHistoryMax = 1000

// TerminalDescriptionMax is the longest description a send may carry.
const TerminalDescriptionMax = 100

// Transaction is one terminal send that landed, as the transactions collection holds it.
type Transaction struct {
	ID           string `json:"id"`
	Time         int64  `json:"time"`
	Sender       string `json:"sender,omitempty"`    // user ID
	Recipient    string `json:"recipient,omitempty"` // user ID
	ResourceType string `json:"resourceType"`
	Amount       int    `json:"amount"`
	From         string `json:"from"`
	To           string `json:"to"`
	Description  string `json:"description,omitempty"`
}

// TerminalSendRequest is StructureTerminal.send.
type TerminalSendRequest struct {
	ActorID, ResourceType, TargetRoom, Description string
	Amount                                         int
}

// terminalRoomName is the pattern game/structures.js and send.js check a target room against.
var terminalRoomName = regexp.MustCompile(`^(W|E)\d+(N|S)\d+$`)

// TerminalEnergyCost is utils.js calcTerminalEnergyCost: the energy a send of amount over
// range rooms costs.
func TerminalEnergyCost(amount, rangeRooms int) int {
	return int(math.Ceil(float64(amount) * (1 - math.Exp(-float64(rangeRooms)/30))))
}

// RoomLinearDistance is utils.js calcRoomsDistance: the most of the column and row steps
// between two rooms. The world does not wrap, so the continuous form is the same. ok is
// false when either name is not a room's.
func RoomLinearDistance(a, b string) (int, bool) {
	x1, y1, ok1 := ParseRoomCoords(a)
	x2, y2, ok2 := ParseRoomCoords(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	return max(absInt(x1-x2), absInt(y1-y2)), true
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// QueueTerminalSend validates a send as game/structures.js does and queues it. A later call
// on the same terminal this tick replaces the earlier one (intents.set), and both return OK.
func (w *World) QueueTerminalSend(user string, r TerminalSendRequest) int {
	return w.queueActor(user, r.ActorID, false, r.validate, func(p *pendingRequests) {
		for i := range p.sends {
			if p.sends[i].ActorID == r.ActorID {
				p.sends[i] = r
				return
			}
		}
		p.sends = append(p.sends, r)
	})
}

// validate is StructureTerminal.send's checks, in its order; ownership is checked by
// queueActor. The bot sees the world at GameTime, so the cooldown is against that.
func (r TerminalSendRequest) validate(v actorContext) int {
	t := v.actor
	if t.Type != StructureTerminal {
		return ErrInvalidTarget
	}
	if !structureActive(v.room, t) {
		return ErrRCLNotEnough
	}
	if !terminalRoomName.MatchString(r.TargetRoom) || !IsResource(r.ResourceType) {
		return ErrInvalidArgs
	}
	if held := t.Store[r.ResourceType]; held <= 0 || held < r.Amount {
		return ErrNotEnoughResources
	}
	if t.CooldownTime > v.w.GameTime {
		return ErrTired
	}
	if !terminalAffords(t, r.ResourceType, r.Amount, r.TargetRoom) {
		return ErrNotEnoughResources
	}
	if len(r.Description) > TerminalDescriptionMax {
		return ErrInvalidArgs
	}
	return OK
}

// terminalAffords is whether t holds the energy a send costs: the cost alone for another
// resource, the amount and the cost for energy.
func terminalAffords(t *Entity, res string, amount int, to string) bool {
	dist, _ := RoomLinearDistance(t.Room, to)
	cost := TerminalEnergyCost(amount, dist)
	if res == ResourceEnergy {
		return t.Store[ResourceEnergy] >= amount+cost
	}
	return t.Store[ResourceEnergy] >= cost
}

// stageTerminalSends is terminal/send.js, run with the other intents of the tick: a send the
// terminal can still make is kept on it for the global phase; others are dropped.
func stageTerminalSends(w *World, sends []TerminalSendRequest) {
	for _, r := range sends {
		t := w.getEntityLocked(r.ActorID)
		if t == nil || t.Type != StructureTerminal || !terminalRoomName.MatchString(r.TargetRoom) || !IsResource(r.ResourceType) {
			continue
		}
		if r.Amount <= 0 || t.Store[r.ResourceType] < r.Amount || !terminalAffords(t, r.ResourceType, r.Amount, r.TargetRoom) {
			continue
		}
		staged := r
		t.send = &staged
	}
}

// processTerminalSends is the send part of global-intents/market.js, run after every room's
// tick: each terminal with a staged send, in room then ID order, sends to the terminal of the
// target room if one exists and is owned, up to the room it has, paying the energy cost, and
// cools down. A send lands the same tick wherever the two rooms fall in that order.
func processTerminalSends(w *World, roomNames []string) {
	byRoom := map[string]*Entity{}
	var senders []*Entity
	for _, name := range roomNames {
		room := w.Rooms[name]
		ids := make([]string, 0, 1)
		for id, e := range room.Entities {
			if e.Type == StructureTerminal {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			t := room.Entities[id]
			if byRoom[name] == nil {
				byRoom[name] = t
			}
			if t.send != nil {
				senders = append(senders, t)
			}
		}
	}
	botTime := w.GameTime - 1 // the tick the bots sent in
	for _, t := range senders {
		r := *t.send
		t.send = nil
		if t.CooldownTime > botTime {
			continue
		}
		to := byRoom[r.TargetRoom]
		if to == nil || to.User == "" {
			continue
		}
		if w.executeTerminalTransfer(t, to, r, botTime) {
			t.CooldownTime = botTime + TerminalCooldown
		}
	}
}

// executeTransfer from global-intents/market.js for a send: the sender pays the cost.
func (w *World) executeTerminalTransfer(from, to *Entity, r TerminalSendRequest, botTime int64) bool {
	res, amount := r.ResourceType, r.Amount
	if from.Store[res] < amount {
		return false
	}
	used := to.UsedCapacity("")
	amount = min(amount, max(0, to.StoreCapacity-used))
	if amount <= 0 {
		return false
	}
	dist, _ := RoomLinearDistance(from.Room, to.Room)
	cost := TerminalEnergyCost(amount, dist)
	if res == ResourceEnergy && from.Store[ResourceEnergy] < amount+cost || res != ResourceEnergy && from.Store[ResourceEnergy] < cost {
		return false
	}
	to.AddStore(res, amount)
	from.SubStore(res, amount)
	from.SubStore(ResourceEnergy, cost)
	w.Transactions = append(w.Transactions, Transaction{
		ID: w.nextEntityID("transaction"), Time: botTime, Sender: from.User, Recipient: to.User,
		ResourceType: res, Amount: amount, From: from.Room, To: to.Room,
		Description: strings.ReplaceAll(r.Description, "<", "&lt;"),
	})
	if n := len(w.Transactions) - TransactionHistoryMax; n > 0 {
		w.Transactions = append(w.Transactions[:0], w.Transactions[n:]...)
	}
	return true
}

// UserTransactions returns user's last limit transactions, newest first: those it sent when
// outgoing, else those it received. The slice is a copy.
func (w *World) UserTransactions(user string, outgoing bool, limit int) []Transaction {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var out []Transaction
	for i := len(w.Transactions) - 1; i >= 0 && len(out) < limit; i-- {
		tr := w.Transactions[i]
		if outgoing && tr.Sender == user || !outgoing && tr.Recipient == user {
			out = append(out, tr)
		}
	}
	return out
}

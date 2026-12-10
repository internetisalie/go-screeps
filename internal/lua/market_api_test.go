package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// marketLuaWorld is W1N1 (Alice) and W3N1 (Bob), each at RCL 6 with a terminal of 10,000
// energy; Alice's also holds 5,000 H. Alice has 1,000 credits and Bob 2,000.
func marketLuaWorld(t *testing.T) *engine.World {
	t.Helper()
	w := engine.NewWorld()
	terms := map[string]*engine.Entity{}
	for i, name := range []string{"W1N1", "W3N1"} {
		ctrlAt := [2]int{40, 40}
		room, err := w.AddFixtureRoom(name, engine.FixtureRoom{Controller: &ctrlAt})
		if err != nil {
			t.Fatal(err)
		}
		player := []string{"Alice", "Bob"}[i]
		user := w.EnsureUser(player)
		ctrl := room.FindController()
		ctrl.User, ctrl.Level = user, 6
		term := &engine.Entity{
			ID: "term" + player, Type: engine.StructureTerminal, Room: name, X: 20, Y: 20, User: user,
			Hits: engine.TerminalHits, HitsMax: engine.TerminalHits, StoreCapacity: engine.TerminalCapacity,
			Store: map[string]int{engine.ResourceEnergy: 10000},
		}
		room.Entities[term.ID] = term
		terms[player] = term
		w.AddCredits(user, int64(1000_000*(i+1)))
	}
	terms["Alice"].Store[engine.ResourceHydrogen] = 5000
	return w
}

// runTurn runs src, a Lua function of Game, as player's turn.
func runTurn(t *testing.T, w *engine.World, player, src string) {
	t.Helper()
	vm := NewBotVM(player, w.EnsureUser(player))
	t.Cleanup(vm.Close)
	code := `
local screeps <const> = require("screeps")
local OK, ERR, RES, ORDER, K = screeps.OK, screeps.ERR, screeps.RESOURCE, screeps.ORDER, screeps.CONST
local function is(got, want, msg) if got ~= want then error(msg .. ": got " .. tostring(got) .. ", want " .. tostring(want), 2) end end
local function mine(o) return o.roomName == "W1N1" end
return function(Game)
` + src + `
end
`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(code)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("%s's turn: %v", player, err)
	}
}

// Game.market from Lua: an order is listed, found by filter, dealt, and shows up in both
// players' credits, orders, transactions and the history.
func TestGameMarket(t *testing.T) {
	w := marketLuaWorld(t)
	runTurn(t, w, "Alice", `
    is(Game.market.credits, 1000, "credits")
    is(K.MARKET_FEE, 0.05, "MARKET_FEE")
    is(K.MARKET_MAX_ORDERS, 300, "MARKET_MAX_ORDERS")
    is(ORDER.SELL, "sell", "ORDER.SELL")
    is(Game.market.calcTransactionCost(1000, "W1N1", "W3N1"), 65, "calcTransactionCost")
    is(Game.market.createOrder(ORDER.SELL, RES.HYDROGEN, 1.5, 1000), ERR.NOT_OWNER, "an order with no room")
    is(Game.market.createOrder({type = ORDER.SELL, resourceType = RES.HYDROGEN, price = 1.5,
        totalAmount = 1000, roomName = "W1N1"}), OK, "an order from a table")
    is(next(Game.market.orders), nil, "no orders until the tick ends")`)
	w.Step()
	w.Step()
	runTurn(t, w, "Bob", `
    is(#Game.market.getAllOrders(mine), 1, "Alice's orders")
    is(#Game.market.getAllOrders({roomName = "W1N1", resourceType = RES.OXYGEN}), 0, "filtered out by a table")
    is(#Game.market.getAllOrders({roomName = "W1N1", type = ORDER.BUY}), 0, "filtered out by type")
    is(#Game.market.getAllOrders(function(o) return mine(o) and o.price < 1 end), 0, "filtered out by a function")
    local o = Game.market.getAllOrders({roomName = "W1N1", resourceType = RES.HYDROGEN, type = ORDER.SELL})[1]
    is(o.price, 1.5, "price in credits")
    is(o.amount, 1000, "amount")
    is(o.roomName, "W1N1", "roomName")
    is(Game.market.getOrderById(o.id).remainingAmount, 1000, "getOrderById")
    is(Game.market.getOrderById("nope"), nil, "getOrderById of nothing")
    is(Game.market.deal(o.id, 300, "W3N1"), OK, "deal")`)
	w.Step()
	runTurn(t, w, "Alice", `
    is(Game.market.credits, 1000 - 75 + 450, "credits after the fee and the sale")
    local id, o = next(Game.market.orders)
    is(o.remainingAmount, 700, "remaining")
    is(o.price, 1.5, "my order's price")
    local tr = Game.market.outgoingTransactions[1]
    is(tr.amount, 300, "outgoing amount")
    is(tr.recipient.username, "Bob", "recipient")
    is(tr.sender.username, "Alice", "sender")
    is(tr.order.id, id, "the transaction's order")
    is(tr.order.price, 1.5, "the transaction's price")
    is(#Game.market.incomingTransactions, 0, "incoming")
    local h = Game.market.getHistory(RES.HYDROGEN)
    is(#h, 1, "history days")
    is(h[1].volume, 300, "history volume")
    is(h[1].avgPrice, 1.5, "history price")
    is(#Game.market.getHistory("nonsense"), 0, "history of nothing")
    is(Game.market.changeOrderPrice(id, 0), ERR.INVALID_ARGS, "changeOrderPrice to nothing")
    is(Game.market.extendOrder(id, 100), OK, "extendOrder")
    is(Game.market.cancelOrder("nope"), ERR.INVALID_ARGS, "cancelOrder of nothing")`)
	runTurn(t, w, "Bob", `
    is(Game.market.credits, 2000 - 450, "Bob's credits")
    is(Game.market.incomingTransactions[1].order.type, ORDER.SELL, "Bob's incoming")
    is(Game.market.deal("nope", 1, "W3N1"), ERR.INVALID_ARGS, "deal on nothing")`)
}

// getAllOrders charges CPU for each order it reads, so a resourceType filter is cheaper.
func TestGetAllOrdersCPU(t *testing.T) {
	w := marketLuaWorld(t)
	alice := w.EnsureUser("Alice")
	for range 5 {
		w.QueueCreateOrder(alice, engine.OrderSell, engine.ResourceHydrogen, 1000, 100, "W1N1")
	}
	w.Step()
	w.Step()
	runTurn(t, w, "Bob", `
    local t0 = Game.cpu.getUsed()
    is(#Game.market.getAllOrders({resourceType = RES.OXYGEN, roomName = "W1N1"}), 0, "oxygen")
    local t1 = Game.cpu.getUsed()
    is(#Game.market.getAllOrders(mine), 5, "Alice's")
    local t2 = Game.cpu.getUsed()
    if t2 - t1 <= (t1 - t0) * 3 then error("reading 5 orders cost " .. (t2 - t1) .. ", reading none " .. (t1 - t0)) end`)
}

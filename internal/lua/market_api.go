package lua

import (
	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// marketTransactionLimit is how many incoming and outgoing transactions Game.market shows
// (the driver's limit of 100 each).
const marketTransactionLimit = 100

// initMarketMT builds Game.market's metatable (game/market.js): the methods, called with a
// dot as in JavaScript, and credits, orders, incomingTransactions and outgoingTransactions,
// read from the world on first use in a turn.
func (vm *BotVM) initMarketMT() {
	methods := rt.NewTable()
	for name, spec := range vm.marketMethods() {
		tblSet(methods, name, rt.FunctionValue(vm.newGoFunc("Game.market."+name, spec.fn, spec.nArgs, false)))
	}
	vm.marketMT = rt.NewTable()
	tblSet(vm.marketMT, "__index", rt.FunctionValue(vm.newGoFunc("Game.market", func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		tbl, _ := argAt(c, 0).TryTable()
		key, _ := argAt(c, 1).TryString()
		if m := tblGet(methods, key); !m.IsNil() || tbl == nil {
			return c.PushingNext1(t.Runtime, m), nil
		}
		v := vm.marketField(key)
		if !v.IsNil() {
			tbl.Set(rt.StringValue(key), v)
		}
		return c.PushingNext1(t.Runtime, v), nil
	}, 2, false)))
}

// marketMethods are Game.market's methods, by name.
func (vm *BotVM) marketMethods() map[string]methodSpec {
	return map[string]methodSpec{
		"calcTransactionCost": {vm.marketCalcTransactionCost, 3},
		"getAllOrders":        {vm.marketGetAllOrders, 1},
		"getHistory":          {vm.marketGetHistory, 1},
		"getOrderById":        {vm.marketGetOrderByID, 1},
		"createOrder":         {vm.marketCreateOrder, 5},
		"cancelOrder":         {vm.marketCancelOrder, 1},
		"deal":                {vm.marketDeal, 3},
		"changeOrderPrice":    {vm.marketChangeOrderPrice, 2},
		"extendOrder":         {vm.marketExtendOrder, 2},
	}
}

// newMarket is this turn's Game.market.
func (vm *BotVM) newMarket() rt.Value {
	m := rt.NewTable()
	m.SetMetatable(vm.marketMT)
	return rt.TableValue(m)
}

func (vm *BotVM) marketField(key string) rt.Value {
	if vm.world == nil {
		return rt.NilValue
	}
	switch key {
	case "credits":
		return rt.FloatValue(float64(vm.world.Credits(vm.UserID)) / 1000)
	case "orders":
		out := rt.NewTable()
		for _, o := range vm.world.UserOrders(vm.UserID) {
			tblSet(out, o.ID, rt.TableValue(orderTable(o)))
		}
		return rt.TableValue(out)
	case "incomingTransactions", "outgoingTransactions":
		return rt.TableValue(vm.transactionList(vm.world.UserTransactions(vm.UserID, key == "outgoingTransactions", marketTransactionLimit)))
	}
	return rt.NilValue
}

// orderTable is an order as game/market.js shows it, the price in credits.
func orderTable(o engine.Order) *rt.Table {
	t := rt.NewTableWithCapacity(0, 10)
	tblSet(t, "id", rt.StringValue(o.ID))
	tblSet(t, "created", rt.IntValue(o.Created))
	tblSet(t, "active", rt.BoolValue(o.Active))
	tblSet(t, "type", rt.StringValue(o.Type))
	tblSet(t, "resourceType", rt.StringValue(o.ResourceType))
	tblSet(t, "roomName", rt.StringValue(o.RoomName))
	tblSet(t, "amount", rt.IntValue(int64(o.Amount)))
	tblSet(t, "remainingAmount", rt.IntValue(int64(o.RemainingAmount)))
	tblSet(t, "totalAmount", rt.IntValue(int64(o.TotalAmount)))
	tblSet(t, "price", rt.FloatValue(float64(o.Price)/1000))
	return t
}

// transactionList is transactions as game/market.js shows them: sender and recipient as
// {username = ...}, nil for an NPC side.
func (vm *BotVM) transactionList(trs []engine.Transaction) *rt.Table {
	out := rt.NewTableWithCapacity(len(trs), 0)
	vm.rlockWorld()
	defer vm.runlockWorld()
	party := func(id string) rt.Value {
		if id == "" {
			return rt.NilValue
		}
		p := rt.NewTable()
		tblSet(p, "username", rt.StringValue(vm.world.Users[id]))
		return rt.TableValue(p)
	}
	for i, tr := range trs {
		t := rt.NewTableWithCapacity(0, 10)
		tblSet(t, "transactionId", rt.StringValue(tr.ID))
		tblSet(t, "time", rt.IntValue(tr.Time))
		tblSet(t, "sender", party(tr.Sender))
		tblSet(t, "recipient", party(tr.Recipient))
		tblSet(t, "resourceType", rt.StringValue(tr.ResourceType))
		tblSet(t, "amount", rt.IntValue(int64(tr.Amount)))
		tblSet(t, "from", rt.StringValue(tr.From))
		tblSet(t, "to", rt.StringValue(tr.To))
		if tr.Description != "" {
			tblSet(t, "description", rt.StringValue(tr.Description))
		}
		if tr.Order != nil {
			o := rt.NewTable()
			tblSet(o, "id", rt.StringValue(tr.Order.ID))
			tblSet(o, "type", rt.StringValue(tr.Order.Type))
			tblSet(o, "price", rt.FloatValue(float64(tr.Order.Price)/1000))
			tblSet(t, "order", rt.TableValue(o))
		}
		tblSetInt(out, i+1, rt.TableValue(t))
	}
	return out
}

func pushInt(t *rt.Thread, c *rt.GoCont, v int) (rt.Cont, error) {
	return c.PushingNext1(t.Runtime, rt.IntValue(int64(v))), nil
}

func (vm *BotVM) marketCalcTransactionCost(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	d, ok := engine.RoomLinearDistance(optString(c, 1), optString(c, 2))
	if !ok {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	return pushInt(t, c, engine.TerminalEnergyCost(optInt(c, 0), d))
}

// marketGetAllOrders is getAllOrders(filter): the active orders, kept where a filter table's
// fields all match (lodash _.filter) or a filter function returns true. A filter table's
// resourceType narrows the orders read first, and an unknown one gives none.
func (vm *BotVM) marketGetAllOrders(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	out := rt.NewTable()
	if vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
	}
	filter := argAt(c, 0)
	ftbl, isTbl := filter.TryTable()
	res := ""
	if isTbl {
		res, _ = tblGet(ftbl, "resourceType").TryString()
		if res != "" && !engine.IsResource(res) {
			return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
		}
	}
	n := 0
	for _, o := range vm.world.MarketOrders(res) {
		vm.charge(chargeMarketOrder)
		ot := orderTable(o)
		keep := true
		switch {
		case isTbl:
			keep = matchesFields(ot, ftbl)
		case filter.Type() == rt.FunctionType:
			v, err := rt.Call1(t, filter, rt.TableValue(ot))
			if err != nil {
				return nil, err
			}
			keep = rt.Truth(v)
		}
		if keep {
			n++
			tblSetInt(out, n, rt.TableValue(ot))
		}
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

// matchesFields is lodash's _.matches for flat values: every field of want equals obj's.
func matchesFields(obj, want *rt.Table) bool {
	for k, v, _ := want.Next(rt.NilValue); !k.IsNil(); k, v, _ = want.Next(k) {
		if eq, _ := rt.RawEqual(obj.Get(k), v); !eq {
			return false
		}
	}
	return true
}

func (vm *BotVM) marketGetHistory(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	out := rt.NewTable()
	res := optString(c, 0)
	if vm.world == nil || res != "" && !engine.IsResource(res) {
		return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
	}
	for i, s := range vm.world.MarketHistory(res) {
		e := rt.NewTableWithCapacity(0, 6)
		tblSet(e, "resourceType", rt.StringValue(s.ResourceType))
		tblSet(e, "date", rt.StringValue(s.Date))
		tblSet(e, "transactions", rt.IntValue(int64(s.Transactions)))
		tblSet(e, "volume", rt.IntValue(int64(s.Volume)))
		tblSet(e, "avgPrice", rt.FloatValue(s.AvgPrice))
		tblSet(e, "stddevPrice", rt.FloatValue(s.StddevPrice))
		tblSetInt(out, i+1, rt.TableValue(e))
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(out)), nil
}

func (vm *BotVM) marketGetOrderByID(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	o, ok := vm.world.OrderByID(vm.UserID, optString(c, 0))
	if !ok {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(orderTable(o))), nil
}

// marketCreateOrder takes (type, resourceType, price, totalAmount, roomName) or one table
// with those fields.
func (vm *BotVM) marketCreateOrder(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if vm.world == nil {
		return pushInt(t, c, engine.ErrInvalidArgs)
	}
	typ, res, room := optString(c, 0), optString(c, 1), optString(c, 4)
	price, _ := rt.ToFloat(argAt(c, 2))
	total := optInt(c, 3)
	if tbl, ok := argAt(c, 0).TryTable(); ok {
		typ, _ = tblGet(tbl, "type").TryString()
		res, _ = tblGet(tbl, "resourceType").TryString()
		room, _ = tblGet(tbl, "roomName").TryString()
		price, _ = rt.ToFloat(tblGet(tbl, "price"))
		f, _ := rt.ToFloat(tblGet(tbl, "totalAmount"))
		total = int(f)
	}
	vm.charge(chargeIntent)
	return pushInt(t, c, vm.world.QueueCreateOrder(vm.UserID, typ, res, engine.ToMillicredits(price), total, room))
}

func (vm *BotVM) marketCancelOrder(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if vm.world == nil {
		return pushInt(t, c, engine.ErrInvalidArgs)
	}
	vm.charge(chargeIntent)
	return pushInt(t, c, vm.world.QueueCancelOrder(vm.UserID, optString(c, 0)))
}

func (vm *BotVM) marketDeal(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if vm.world == nil {
		return pushInt(t, c, engine.ErrInvalidArgs)
	}
	vm.charge(chargeIntent)
	return pushInt(t, c, vm.world.QueueDeal(vm.UserID, optString(c, 0), optInt(c, 1), optString(c, 2)))
}

func (vm *BotVM) marketChangeOrderPrice(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if vm.world == nil {
		return pushInt(t, c, engine.ErrInvalidArgs)
	}
	price, _ := rt.ToFloat(argAt(c, 1))
	vm.charge(chargeIntent)
	return pushInt(t, c, vm.world.QueueChangeOrderPrice(vm.UserID, optString(c, 0), engine.ToMillicredits(price)))
}

func (vm *BotVM) marketExtendOrder(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if vm.world == nil {
		return pushInt(t, c, engine.ErrInvalidArgs)
	}
	vm.charge(chargeIntent)
	return pushInt(t, c, vm.world.QueueExtendOrder(vm.UserID, optString(c, 0), optInt(c, 1)))
}

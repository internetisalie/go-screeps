package engine

import (
	"strings"
	"testing"
)

// marketWorld is sendWorld with credits: Alice (W1N1, 5,000 H) has 1,000 and Bob (W3N1)
// 2,000.
func marketWorld(t *testing.T) (w *World, a, b *Entity) {
	t.Helper()
	w, a, b = sendWorld(t)
	w.AddCredits(a.User, 1000_000)
	w.AddCredits(b.User, 2000_000)
	return w, a, b
}

// onlyOrder is user's one order.
func onlyOrder(t *testing.T, w *World, user string) Order {
	t.Helper()
	orders := w.UserOrders(user)
	if len(orders) != 1 {
		t.Fatalf("%d orders, want 1: %+v", len(orders), orders)
	}
	return orders[0]
}

// createOrder charges MARKET_FEE on price × amount; the order deals from the tick after.
func TestMarketCreateOrder(t *testing.T) {
	w, a, _ := marketWorld(t)
	for _, c := range []struct {
		name string
		code int
		want int
	}{
		{"an unknown resource", w.QueueCreateOrder(a.User, OrderSell, "nonsense", 1000, 100, "W1N1"), ErrInvalidArgs},
		{"an unknown type", w.QueueCreateOrder(a.User, "swap", ResourceHydrogen, 1000, 100, "W1N1"), ErrInvalidArgs},
		{"no price", w.QueueCreateOrder(a.User, OrderSell, ResourceHydrogen, 0, 100, "W1N1"), ErrInvalidArgs},
		{"a fee above the credits", w.QueueCreateOrder(a.User, OrderSell, ResourceHydrogen, 1000, 20001, "W1N1"), ErrNotEnoughResources},
		{"a room without its terminal", w.QueueCreateOrder(a.User, OrderSell, ResourceHydrogen, 1000, 100, "W3N1"), ErrNotOwner},
		{"a valid order", w.QueueCreateOrder(a.User, OrderSell, ResourceHydrogen, 1500, 1000, "W1N1"), OK},
	} {
		if c.code != c.want {
			t.Errorf("%s: %d, want %d", c.name, c.code, c.want)
		}
	}
	w.Step()
	if got := w.Credits(a.User); got != 1000_000-75_000 {
		t.Errorf("credits after the fee: %d, want %d", got, 1000_000-75_000)
	}
	o := onlyOrder(t, w, a.User)
	if o.Active || o.RemainingAmount != 1000 || o.Price != 1500 || o.Created != w.GameTime-1 {
		t.Errorf("new order: %+v", o)
	}
	if len(playerOrders(w, "")) != 0 {
		t.Error("a new order is listed before its first upkeep")
	}
	w.Step()
	if o = onlyOrder(t, w, a.User); !o.Active || o.Amount != 1000 {
		t.Errorf("after a tick: active %v, amount %d; want true, 1000", o.Active, o.Amount)
	}
	a.Store[ResourceHydrogen] = 400
	w.Step()
	if o = onlyOrder(t, w, a.User); o.Amount != 400 {
		t.Errorf("with 400 H in stock: amount %d, want 400", o.Amount)
	}
	a.Store[ResourceHydrogen] = 0
	w.Step()
	if o = onlyOrder(t, w, a.User); o.Active || o.Amount != 0 {
		t.Errorf("with none in stock: active %v, amount %d; want false, 0", o.Active, o.Amount)
	}
	if code := w.QueueDeal(w.EnsureUser("Bob"), o.ID, 10, "W3N1"); code != ErrInvalidArgs {
		t.Errorf("a deal on an inactive order: %d, want ERR_INVALID_ARGS", code)
	}
}

// listedSell has Alice list 1,000 H at 1.5 credits from W1N1, active and dealable.
func listedSell(t *testing.T, w *World, a *Entity) Order {
	t.Helper()
	if code := w.QueueCreateOrder(a.User, OrderSell, ResourceHydrogen, 1500, 1000, "W1N1"); code != OK {
		t.Fatalf("createOrder: %d", code)
	}
	w.Step()
	w.Step()
	return onlyOrder(t, w, a.User)
}

// A deal on a sell order moves the resource and the credits in the global phase; the dealer's
// terminal pays the energy and cools down; a transaction names the order.
func TestMarketDealSell(t *testing.T) {
	w, a, b := marketWorld(t)
	o := listedSell(t, w, a)
	aCredits, bCredits := w.Credits(a.User), w.Credits(b.User)
	bot := w.GameTime
	if code := w.QueueDeal(b.User, o.ID, 300, "W3N1"); code != OK {
		t.Fatalf("deal: %d", code)
	}
	w.Step()
	if a.Store[ResourceHydrogen] != 4700 || b.Store[ResourceHydrogen] != 300 {
		t.Errorf("H: Alice %d, Bob %d; want 4700, 300", a.Store[ResourceHydrogen], b.Store[ResourceHydrogen])
	}
	if got, want := b.Store[ResourceEnergy], 10000-TerminalEnergyCost(300, 2); got != want || a.Store[ResourceEnergy] != 10000 {
		t.Errorf("energy: Bob %d, want %d; Alice %d, want 10000", got, want, a.Store[ResourceEnergy])
	}
	checkCredits(t, w, a.User, aCredits+450_000, b.User, bCredits-450_000)
	if b.CooldownTime != bot+TerminalCooldown || a.CooldownTime != 0 {
		t.Errorf("cooldownTime: Bob %d, want %d; Alice %d, want 0", b.CooldownTime, bot+TerminalCooldown, a.CooldownTime)
	}
	if o = onlyOrder(t, w, a.User); o.RemainingAmount != 700 {
		t.Errorf("order remaining %d, want 700", o.RemainingAmount)
	}
	in := w.UserTransactions(b.User, false, 100)
	if len(in) != 1 || in[0].Order == nil || *in[0].Order != (TransactionOrder{ID: o.ID, Type: OrderSell, Price: 1500}) || in[0].Amount != 300 || in[0].Sender != a.User {
		t.Errorf("Bob's incoming: %+v", in)
	}
}

// A deal checks the dealer's terminal and credits, and is capped at MarketMaxDeals a tick.
func TestMarketDealCodes(t *testing.T) {
	w, a, b := marketWorld(t)
	o := listedSell(t, w, a)
	for _, c := range []struct {
		name string
		code int
		want int
	}{
		{"an unknown order", w.QueueDeal(b.User, "nope", 10, "W3N1"), ErrInvalidArgs},
		{"no amount", w.QueueDeal(b.User, o.ID, 0, "W3N1"), ErrInvalidArgs},
		{"no room", w.QueueDeal(b.User, o.ID, 10, ""), ErrInvalidArgs},
		{"a room without the dealer's terminal", w.QueueDeal(b.User, o.ID, 10, "W1N1"), ErrNotOwner},
		{"more than the credits pay for", w.QueueDeal(b.User, o.ID, 1334, "W3N1"), ErrNotEnoughResources},
	} {
		if c.code != c.want {
			t.Errorf("%s: %d, want %d", c.name, c.code, c.want)
		}
	}
	b.Store[ResourceEnergy] = 1
	if code := w.QueueDeal(b.User, o.ID, 100, "W3N1"); code != ErrNotEnoughResources {
		t.Errorf("too little energy for the cost: %d, want ERR_NOT_ENOUGH_RESOURCES", code)
	}
	b.Store[ResourceEnergy] = 10000
	b.CooldownTime = w.GameTime + 1
	if code := w.QueueDeal(b.User, o.ID, 10, "W3N1"); code != ErrTired {
		t.Errorf("cooling down: %d, want ERR_TIRED", code)
	}
	b.CooldownTime = 0
	for i := range MarketMaxDeals {
		if code := w.QueueDeal(b.User, o.ID, 1, "W3N1"); code != OK {
			t.Fatalf("deal %d: %d", i, code)
		}
	}
	if code := w.QueueDeal(b.User, o.ID, 1, "W3N1"); code != ErrFull {
		t.Errorf("deal %d in a tick: %d, want ERR_FULL", MarketMaxDeals+1, code)
	}
}

// A buy order deals what its owner can pay for and its terminal has room for; the dealer sells
// from its own terminal and pays the energy.
func TestMarketDealBuy(t *testing.T) {
	w, a, b := marketWorld(t)
	b.AddStore(ResourceOxygen, 3000)
	// 2 credits × 2,000 × 5% = 200 credits of fee, leaving Alice 800: enough for 400 O.
	if code := w.QueueCreateOrder(a.User, OrderBuy, ResourceOxygen, 2000, 2000, "W1N1"); code != OK {
		t.Fatalf("createOrder: %d", code)
	}
	w.Step()
	w.Step()
	o := onlyOrder(t, w, a.User)
	if !o.Active || o.Amount != 400 || w.Credits(a.User) != 800_000 {
		t.Fatalf("buy order: active %v, amount %d, Alice's credits %d; want true, 400, 800000", o.Active, o.Amount, w.Credits(a.User))
	}
	if code := w.QueueDeal(b.User, o.ID, 1000, "W3N1"); code != OK {
		t.Fatalf("deal: %d", code)
	}
	w.Step()
	if a.Store[ResourceOxygen] != 400 || b.Store[ResourceOxygen] != 2600 {
		t.Errorf("O: Alice %d, Bob %d; want 400, 2600", a.Store[ResourceOxygen], b.Store[ResourceOxygen])
	}
	if w.Credits(a.User) != 0 || w.Credits(b.User) != 2000_000+800_000 {
		t.Errorf("credits: Alice %d, Bob %d; want 0, 2800000", w.Credits(a.User), w.Credits(b.User))
	}
	if got, want := b.Store[ResourceEnergy], 10000-TerminalEnergyCost(400, 2); got != want {
		t.Errorf("Bob's energy %d, want %d", got, want)
	}
	if o = onlyOrder(t, w, a.User); o.RemainingAmount != 1600 || o.Active {
		t.Errorf("after the deal: remaining %d, active %v; want 1600, false (no credits left)", o.RemainingAmount, o.Active)
	}
}

// changeOrderPrice charges the fee on a rise and stops deals on the order that tick;
// extendOrder charges the fee on what it adds; cancelOrder removes the order.
func TestMarketChangeExtendCancel(t *testing.T) {
	w, a, b := marketWorld(t)
	o := listedSell(t, w, a)
	credits := w.Credits(a.User)
	w.QueueChangeOrderPrice(a.User, o.ID, 2500)
	w.QueueDeal(b.User, o.ID, 100, "W3N1")
	w.Step()
	if got, want := w.Credits(a.User), credits-marketFee(1000, 1000); got != want {
		t.Errorf("after a rise of 1 credit on 1,000: %d, want %d", got, want)
	}
	if b.Store[ResourceHydrogen] != 0 {
		t.Errorf("a deal went through on an order whose price moved: Bob has %d H", b.Store[ResourceHydrogen])
	}
	if o = onlyOrder(t, w, a.User); o.Price != 2500 {
		t.Errorf("price %d, want 2500", o.Price)
	}
	credits = w.Credits(a.User)
	w.QueueChangeOrderPrice(a.User, o.ID, 2000)
	w.QueueExtendOrder(a.User, o.ID, 500)
	w.Step()
	if got, want := w.Credits(a.User), credits-marketFee(2000, 500); got != want {
		t.Errorf("after a cut and an extension of 500: %d, want %d", got, want)
	}
	if o = onlyOrder(t, w, a.User); o.RemainingAmount != 1500 || o.TotalAmount != 1500 {
		t.Errorf("extended: remaining %d, total %d; want 1500, 1500", o.RemainingAmount, o.TotalAmount)
	}
	for _, c := range []struct {
		name string
		code int
	}{
		{"cancel someone else's", w.QueueCancelOrder(b.User, o.ID)},
		{"extend by nothing", w.QueueExtendOrder(a.User, o.ID, 0)},
		{"reprice to nothing", w.QueueChangeOrderPrice(a.User, o.ID, 0)},
	} {
		if c.code != ErrInvalidArgs {
			t.Errorf("%s: %d, want ERR_INVALID_ARGS", c.name, c.code)
		}
	}
	if code := w.QueueCancelOrder(a.User, o.ID); code != OK {
		t.Fatalf("cancel: %d", code)
	}
	w.Step()
	if n := len(w.UserOrders(a.User)); n != 0 {
		t.Errorf("%d orders after cancelling, want 0", n)
	}
}

// An order older than MARKET_ORDER_LIFE_TIME goes, refunding the fee on what was left.
func TestMarketOrderExpires(t *testing.T) {
	w, a, _ := marketWorld(t)
	o := listedSell(t, w, a)
	credits := w.Credits(a.User)
	w.GameTime = o.Created + MarketOrderLifeTime
	w.Step()
	if len(w.UserOrders(a.User)) != 1 {
		t.Fatal("expired a tick early")
	}
	w.Step()
	if len(w.UserOrders(a.User)) != 0 || w.Credits(a.User) != credits+75_000 {
		t.Errorf("after its lifetime: %d orders, credits %d; want 0, %d", len(w.UserOrders(a.User)), w.Credits(a.User), credits+75_000)
	}
}

// getHistory averages player sales by market day, weighted by amount, and drops days older
// than MarketHistoryDays.
func TestMarketHistory(t *testing.T) {
	w, a, b := marketWorld(t)
	o := listedSell(t, w, a)
	w.QueueDeal(b.User, o.ID, 100, "W3N1")
	w.Step()
	w.QueueChangeOrderPrice(a.User, o.ID, 3000)
	w.Step()
	b.CooldownTime = 0
	w.QueueDeal(b.User, o.ID, 300, "W3N1")
	w.Step()
	h := w.MarketHistory(ResourceHydrogen)
	// 100 at 1.5 and 300 at 3: average 2.625, deviation sqrt((100×1.125² + 300×0.375²)/400).
	if len(h) != 1 || h[0].Transactions != 2 || h[0].Volume != 400 || h[0].AvgPrice != 2.625 || h[0].StddevPrice != 0.65 || h[0].Date != "2020-01-01" {
		t.Errorf("history: %+v", h)
	}
	if len(w.MarketHistory(ResourceOxygen)) != 0 || len(w.MarketHistory("")) != 1 {
		t.Error("history by resource")
	}
	w.GameTime = (MarketHistoryDays-1)*MarketDayTicks + MarketDayTicks - 1
	if len(w.MarketHistory("")) != 1 {
		t.Error("dropped within its last day")
	}
	w.GameTime++
	if len(w.MarketHistory("")) != 0 {
		t.Error("kept past MarketHistoryDays")
	}
}

// Credits, orders and market days survive a save and load.
func TestMarketPersists(t *testing.T) {
	w, a, b := marketWorld(t)
	o := listedSell(t, w, a)
	w.QueueDeal(b.User, o.ID, 100, "W3N1")
	w.Step()
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	if w2.Credits(a.User) != w.Credits(a.User) || w2.Credits(b.User) != w.Credits(b.User) {
		t.Error("credits lost")
	}
	if got := onlyOrder(t, w2, a.User); got != onlyOrder(t, w, a.User) {
		t.Errorf("order: %+v, want %+v", got, onlyOrder(t, w, a.User))
	}
	if len(w2.MarketHistory("")) != 1 {
		t.Error("market days lost")
	}
}

func checkCredits(t *testing.T, w *World, u1 string, want1 int64, u2 string, want2 int64) {
	t.Helper()
	if w.Credits(u1) != want1 || w.Credits(u2) != want2 {
		t.Errorf("credits: %d, %d; want %d, %d", w.Credits(u1), w.Credits(u2), want1, want2)
	}
}

// playerOrders is the active orders of res that players placed.
func playerOrders(w *World, res string) []Order {
	var out []Order
	for _, o := range w.MarketOrders(res) {
		if o.User != "" {
			out = append(out, o)
		}
	}
	return out
}

// Each market day keeps its first, highest, lowest and last sale price for the viewer's
// candles, and MarketDeals lists the deals, not plain sends, newest first.
func TestMarketCandlesAndDeals(t *testing.T) {
	w, a, b := marketWorld(t)
	o := listedSell(t, w, a)
	for _, price := range []int64{1500, 1800, 1200} {
		b.CooldownTime = 0
		if code := w.QueueChangeOrderPrice(a.User, o.ID, price); code != OK {
			t.Fatalf("changeOrderPrice: %d", code)
		}
		w.Step()
		if code := w.QueueDeal(b.User, o.ID, 100, "W3N1"); code != OK {
			t.Fatalf("deal: %d", code)
		}
		w.Step()
	}
	b.CooldownTime = 0
	if code := w.QueueTerminalSend(b.User, TerminalSendRequest{ActorID: b.ID, ResourceType: ResourceEnergy, Amount: 100, TargetRoom: "W1N1"}); code != OK {
		t.Fatalf("send: %d", code)
	}
	w.Step()
	c := w.MarketCandles(ResourceHydrogen)
	want := MarketCandle{Day: c[0].Day, Open: 1.5, High: 1.8, Low: 1.2, Close: 1.2, Avg: 1.5, Volume: 300, Transactions: 3}
	if len(c) != 1 || c[0] != want {
		t.Errorf("candles: %+v", c)
	}
	if len(w.MarketCandles(ResourceOxygen)) != 0 {
		t.Error("candles for a resource nobody sold")
	}
	var trades []string
	for _, ev := range w.RecentEvents(0) {
		if ev.Kind == "trade" {
			trades = append(trades, ev.Message)
		}
	}
	if len(trades) != 3 || !strings.HasSuffix(trades[0], " bought 100 H from "+w.Users[a.User]+" @ 1.2 cr") {
		t.Errorf("trade events %q", trades)
	}
	deals := w.MarketDeals(2)
	if len(deals) != 2 || deals[0].Order.Price != 1200 || deals[1].Order.Price != 1800 {
		t.Errorf("deals: %+v", deals)
	}
}

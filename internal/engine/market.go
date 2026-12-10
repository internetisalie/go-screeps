package engine

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"time"
)

// Market constants. Credits and prices are held in millicredits, as the reference holds
// money, and shown to bots divided by 1,000.
const (
	OrderSell       = "sell"
	OrderBuy        = "buy"
	MarketFee       = 0.05
	MarketMaxOrders = 300
	// MarketMaxDeals is how many deals a player can make in one tick (the reference's
	// intents.pushByName limit of 10).
	MarketMaxDeals = 10
	// MarketDayTicks is a market day: one creep lifetime. The reference's market days and
	// order lifetime are wall-clock (30 days of milliseconds); here they are ticks, so a
	// simulation sees orders expire and prices roll over within a run.
	MarketDayTicks = CreepLifeTime
	// MarketOrderLifeTime is MARKET_ORDER_LIFE_TIME, 30 market days, in ticks.
	MarketOrderLifeTime = 30 * MarketDayTicks
	// MarketHistoryDays is how many market days getHistory reports, today included.
	MarketHistoryDays = 14
)

// marketEpoch is the calendar date of market day 0, for getHistory's date strings.
var marketEpoch = time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)

// Order is a market order, as market.orders holds it. Price is in millicredits.
type Order struct {
	ID              string `json:"id"`
	Created         int64  `json:"created"`
	User            string `json:"user,omitempty"` // "" for an NPC order
	Type            string `json:"type"`
	ResourceType    string `json:"resourceType"`
	Price           int64  `json:"price"`
	TotalAmount     int    `json:"totalAmount"`
	RemainingAmount int    `json:"remainingAmount"`
	// Amount is what can be dealt now: the stock a sell order's terminal holds, or what a buy
	// order's owner can pay for and its terminal has room for.
	Amount   int    `json:"amount"`
	RoomName string `json:"roomName"`
	Active   bool   `json:"active"`
}

// MarketDay is one resource's player sales on one market day, from which getHistory's
// averages come (cronjobs.js calcMarketStats over users.money market.sell entries).
type MarketDay struct {
	ResourceType string  `json:"resourceType"`
	Day          int64   `json:"day"`
	Transactions int     `json:"transactions"`
	Volume       int     `json:"volume"`
	SumCost      int64   `json:"sumCost"`    // millicredits
	SumPriceSq   float64 `json:"sumPriceSq"` // Σ amount × price², price in credits
	// The day's first, highest, lowest and last sale price, in millicredits, for the viewer's
	// candles; getHistory does not report them.
	Open  int64 `json:"open,omitempty"`
	High  int64 `json:"high,omitempty"`
	Low   int64 `json:"low,omitempty"`
	Close int64 `json:"close,omitempty"`
}

// MarketCandle is one resource's player sales on one market day, prices in credits.
type MarketCandle struct {
	Day                         int64
	Open, High, Low, Close, Avg float64
	Volume, Transactions        int
}

// MarketStat is one entry of Game.market.getHistory.
type MarketStat struct {
	ResourceType string
	Date         string
	Transactions int
	Volume       int
	AvgPrice     float64
	StddevPrice  float64
}

// MarketIntent kinds.
const (
	marketCreate = iota
	marketChangePrice
	marketExtend
	marketCancel
	marketDeal
)

// MarketIntent is one Game.market call that changes something, queued for the global phase.
type MarketIntent struct {
	kind         int
	OrderID      string
	Type         string
	ResourceType string
	Price        int64 // millicredits
	Amount       int   // totalAmount, addAmount or the deal's amount
	RoomName     string
}

// ToMillicredits is a price in credits as millicredits, rounded.
func ToMillicredits(credits float64) int64 { return int64(math.Round(credits * 1000)) }

// marketFee is ceil(price × amount × MARKET_FEE), in millicredits.
func marketFee(price int64, amount int) int64 {
	return int64(math.Ceil(float64(price) * float64(amount) * MarketFee))
}

// Credits is user's credits, in millicredits.
func (w *World) Credits(user string) int64 {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.credits[user]
}

// AddCredits gives user delta millicredits (negative takes them), for presets and the sandbox.
func (w *World) AddCredits(user string, delta int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.credits == nil {
		w.credits = map[string]int64{}
	}
	w.credits[user] += delta
}

// queueMarket validates a market call under the queue's locks and queues it.
func (w *World) queueMarket(user string, in MarketIntent, validate func(p *pendingRequests) int) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	w.pendingMu.Lock()
	defer w.pendingMu.Unlock()
	p := w.pendingForLocked(user)
	if code := validate(p); code != OK {
		return code
	}
	p.market = append(p.market, authorized[MarketIntent]{user, in})
	return OK
}

func (p *pendingRequests) countMarket(kind int) int {
	n := 0
	for _, in := range p.market {
		if in.request.kind == kind {
			n++
		}
	}
	return n
}

// ownTerminalLocked is user's terminal in room, or nil.
func (w *World) ownTerminalLocked(user, room string) *Entity {
	r := w.Rooms[room]
	if r == nil {
		return nil
	}
	for _, e := range r.Entities {
		if e.Type == StructureTerminal && e.User == user {
			return e
		}
	}
	return nil
}

// QueueCreateOrder is Game.market.createOrder (game/market.js), price in millicredits.
func (w *World) QueueCreateOrder(user, typ, res string, price int64, total int, room string) int {
	in := MarketIntent{kind: marketCreate, Type: typ, ResourceType: res, Price: price, Amount: total, RoomName: room}
	return w.queueMarket(user, in, func(p *pendingRequests) int {
		if !IsResource(res) || typ != OrderBuy && typ != OrderSell || price <= 0 || total == 0 {
			return ErrInvalidArgs
		}
		if float64(price)*float64(total)*MarketFee > float64(w.credits[user]) {
			return ErrNotEnoughResources
		}
		if room == "" || w.ownTerminalLocked(user, room) == nil {
			return ErrNotOwner
		}
		mine := 0
		for _, o := range w.orders {
			if o.User == user {
				mine++
			}
		}
		if mine+p.countMarket(marketCreate) >= MarketMaxOrders {
			return ErrFull
		}
		return OK
	})
}

// QueueCancelOrder is Game.market.cancelOrder.
func (w *World) QueueCancelOrder(user, id string) int {
	return w.queueMarket(user, MarketIntent{kind: marketCancel, OrderID: id}, func(*pendingRequests) int {
		if o := w.orders[id]; o == nil || o.User != user {
			return ErrInvalidArgs
		}
		return OK
	})
}

// QueueChangeOrderPrice is Game.market.changeOrderPrice, price in millicredits.
func (w *World) QueueChangeOrderPrice(user, id string, price int64) int {
	return w.queueMarket(user, MarketIntent{kind: marketChangePrice, OrderID: id, Price: price}, func(*pendingRequests) int {
		o := w.orders[id]
		if o == nil || o.User != user || price <= 0 {
			return ErrInvalidArgs
		}
		if price > o.Price && float64(price-o.Price)*float64(o.RemainingAmount)*MarketFee > float64(w.credits[user]) {
			return ErrNotEnoughResources
		}
		return OK
	})
}

// QueueExtendOrder is Game.market.extendOrder.
func (w *World) QueueExtendOrder(user, id string, add int) int {
	return w.queueMarket(user, MarketIntent{kind: marketExtend, OrderID: id, Amount: add}, func(*pendingRequests) int {
		o := w.orders[id]
		if o == nil || o.User != user || add <= 0 {
			return ErrInvalidArgs
		}
		if float64(o.Price)*float64(add)*MarketFee > float64(w.credits[user]) {
			return ErrNotEnoughResources
		}
		return OK
	})
}

// QueueDeal is Game.market.deal: amount of an active order through user's terminal in room.
func (w *World) QueueDeal(user, id string, amount int, room string) int {
	return w.queueMarket(user, MarketIntent{kind: marketDeal, OrderID: id, Amount: amount, RoomName: room}, func(p *pendingRequests) int {
		o := w.orders[id]
		if o == nil || !o.Active || amount <= 0 || room == "" {
			return ErrInvalidArgs
		}
		if code := w.dealTerminalCode(user, o, amount, room); code != OK {
			return code
		}
		if o.Type == OrderSell && w.credits[user] < int64(amount)*o.Price {
			return ErrNotEnoughResources
		}
		if p.countMarket(marketDeal) >= MarketMaxDeals {
			return ErrFull
		}
		return OK
	})
}

// dealTerminalCode checks the dealer's terminal in room: owned, with the energy to send
// amount, not cooling down, and holding what it would sell to a buy order.
func (w *World) dealTerminalCode(user string, o *Order, amount int, room string) int {
	t := w.ownTerminalLocked(user, room)
	if t == nil {
		return ErrNotOwner
	}
	dist, _ := RoomLinearDistance(room, o.RoomName)
	cost := TerminalEnergyCost(amount, dist)
	if t.Store[ResourceEnergy] < cost {
		return ErrNotEnoughResources
	}
	if t.CooldownTime > w.GameTime {
		return ErrTired
	}
	need := amount
	if o.ResourceType == ResourceEnergy {
		need += cost
	}
	if o.Type == OrderBuy && t.Store[o.ResourceType] < need {
		return ErrNotEnoughResources
	}
	return OK
}

// marketTick is the global phase's view of the market for one tick.
type marketTick struct {
	w        *World
	byRoom   map[string]*Entity
	botTime  int64
	existing []*Order // the orders at the start of the phase, by ID
	skip     map[string]bool
	created  map[string]bool
	gone     map[string]bool
}

// processMarket is global-intents/market.js after the sends: every player's createOrder,
// changeOrderPrice, extendOrder and cancelOrder, then the deals nearest first, then each
// order's upkeep (removal, expiry, what it can deal). w.mu is held.
func processMarket(w *World, byRoom map[string]*Entity, intents []authorized[MarketIntent]) {
	m := &marketTick{w: w, byRoom: byRoom, botTime: w.GameTime - 1, skip: map[string]bool{}, created: map[string]bool{}, gone: map[string]bool{}}
	if w.credits == nil {
		w.credits = map[string]int64{}
	}
	if w.orders == nil {
		w.orders = map[string]*Order{}
	}
	ids := make([]string, 0, len(w.orders))
	for id := range w.orders {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		m.existing = append(m.existing, w.orders[id])
	}
	var deals []authorized[MarketIntent]
	for kind := marketCreate; kind <= marketDeal; kind++ {
		for _, in := range intents {
			if in.request.kind != kind {
				continue
			}
			if kind == marketDeal {
				if m.dealable(in) {
					deals = append(deals, in)
				}
				continue
			}
			m.apply(in.userID, in.request)
		}
	}
	slices.SortStableFunc(deals, func(a, b authorized[MarketIntent]) int {
		return m.dealDistance(a.request) - m.dealDistance(b.request)
	})
	for _, d := range deals {
		m.deal(d.request)
	}
	for _, o := range m.existing {
		m.upkeep(o)
	}
	m.npcUpkeep()
}

func (m *marketTick) apply(user string, in MarketIntent) {
	switch in.kind {
	case marketCreate:
		m.create(user, in)
	case marketChangePrice:
		m.changePrice(user, in)
	case marketExtend:
		if o := m.own(user, in.OrderID); o != nil && in.Amount > 0 && m.pay(user, marketFee(o.Price, in.Amount)) {
			o.RemainingAmount += in.Amount
			o.TotalAmount += in.Amount
		}
	case marketCancel:
		if o := m.own(user, in.OrderID); o != nil {
			o.RemainingAmount = 0
			m.gone[o.ID] = true
		}
	}
}

// pay takes fee from user's credits, if it has them.
func (m *marketTick) pay(user string, fee int64) bool {
	if m.w.credits[user] < fee {
		return false
	}
	m.w.credits[user] -= fee
	return true
}

func (m *marketTick) create(user string, in MarketIntent) {
	w := m.w
	t := m.byRoom[in.RoomName]
	if in.Price <= 0 || in.Amount <= 0 || !IsResource(in.ResourceType) || t == nil || t.User != user {
		return
	}
	if !m.pay(user, marketFee(in.Price, in.Amount)) {
		return
	}
	o := &Order{
		ID: w.nextEntityID("order"), Created: m.botTime, User: user, Type: in.Type, ResourceType: in.ResourceType,
		Price: in.Price, TotalAmount: in.Amount, RemainingAmount: in.Amount, RoomName: in.RoomName,
	}
	if o.Type != OrderSell {
		o.Type = OrderBuy
	}
	w.orders[o.ID] = o
	m.created[o.ID] = true
}

func (m *marketTick) changePrice(user string, in MarketIntent) {
	o := m.own(user, in.OrderID)
	if o == nil || in.Price <= 0 {
		return
	}
	if in.Price != o.Price {
		m.skip[o.ID] = true // no deals on an order whose price moved this tick
	}
	if in.Price > o.Price && !m.pay(user, marketFee(in.Price-o.Price, o.RemainingAmount)) {
		return
	}
	o.Price = in.Price
}

// own is user's order id from the start of the phase, or nil.
func (m *marketTick) own(user, id string) *Order {
	o := m.w.orders[id]
	if o == nil || o.User != user || m.created[id] {
		return nil
	}
	return o
}

func (m *marketTick) dealable(in authorized[MarketIntent]) bool {
	o := m.w.orders[in.request.OrderID]
	if o == nil || m.skip[o.ID] || in.request.Amount <= 0 {
		return false
	}
	t := m.byRoom[in.request.RoomName]
	return t != nil && t.User == in.userID
}

func (m *marketTick) dealDistance(in MarketIntent) int {
	d, _ := RoomLinearDistance(in.RoomName, m.w.orders[in.OrderID].RoomName)
	return d
}

// deal fills one deal: the dealer's terminal pays the energy, the buyer pays the seller, the
// order shrinks and the dealer's terminal cools down.
func (m *marketTick) deal(in MarketIntent) {
	w := m.w
	o := w.orders[in.OrderID]
	orderT, dealerT := m.byRoom[o.RoomName], m.byRoom[in.RoomName]
	if o.User == "" {
		orderT = &Entity{Type: StructureTerminal, Room: o.RoomName, Store: map[string]int{}} // an NPC terminal
	}
	if orderT == nil || dealerT == nil || dealerT.CooldownTime > m.botTime {
		return
	}
	seller, buyer := orderT, dealerT
	if o.Type == OrderBuy {
		seller, buyer = dealerT, orderT
	}
	amount := min(in.Amount, o.RemainingAmount)
	if seller.User != "" {
		amount = min(amount, seller.Store[o.ResourceType])
	}
	if buyer.User != "" {
		amount = min(amount, max(0, buyer.StoreCapacity-buyer.UsedCapacity("")))
		amount = min(amount, int(w.credits[buyer.User]/o.Price))
	}
	if amount <= 0 {
		return
	}
	tr := Transaction{Order: &TransactionOrder{ID: o.ID, Type: o.Type, Price: o.Price}}
	moved := w.executeTerminalTransfer(seller, buyer, o.ResourceType, amount, dealerT, tr)
	if moved <= 0 {
		return
	}
	cost := int64(moved) * o.Price
	if seller.User != "" {
		w.credits[seller.User] += cost
		m.recordSale(o.ResourceType, moved, o.Price)
		w.noteTrade(seller.User, o.ResourceType, moved, cost, true)
	}
	if buyer.User != "" {
		w.credits[buyer.User] -= cost
		w.noteTrade(buyer.User, o.ResourceType, moved, cost, false)
	}
	o.Amount = max(0, o.Amount-moved)
	o.RemainingAmount -= moved
	dealerT.CooldownTime = m.botTime + TerminalCooldown
	w.recordEventLocked(dealerT.Room, "trade", w.dealMessageLocked(o, dealerT.User, moved), dealerT)
}

// dealMessageLocked is a deal's event from the dealer's side: "Alpha sold 2,000 O to NPC @ 2.48 cr".
func (w *World) dealMessageLocked(o *Order, dealer string, amount int) string {
	verb, dir := "bought", "from"
	if o.Type == OrderBuy {
		verb, dir = "sold", "to"
	}
	other := "NPC"
	if o.User != "" {
		other = w.userNameLocked(o.User)
	}
	return fmt.Sprintf("%s %s %s %s %s %s @ %s cr", w.userNameLocked(dealer), verb, groupThousands(amount), o.ResourceType, dir, other, strconv.FormatFloat(float64(o.Price)/1000, 'f', -1, 64))
}

// groupThousands is n with commas between thousands: 12,000.
func groupThousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// recordSale adds a player's sale to its market day, and drops days getHistory no longer shows.
func (m *marketTick) recordSale(res string, amount int, price int64) {
	w := m.w
	day := m.botTime / MarketDayTicks
	var d *MarketDay
	for i := range w.marketDays {
		if w.marketDays[i].ResourceType == res && w.marketDays[i].Day == day {
			d = &w.marketDays[i]
		}
	}
	if d == nil {
		w.marketDays = slices.DeleteFunc(w.marketDays, func(d MarketDay) bool { return d.Day <= day-MarketHistoryDays })
		w.marketDays = append(w.marketDays, MarketDay{ResourceType: res, Day: day})
		d = &w.marketDays[len(w.marketDays)-1]
	}
	if d.Transactions == 0 {
		d.Open, d.High, d.Low = price, price, price
	}
	d.High, d.Low, d.Close = max(d.High, price), min(d.Low, price), price
	p := float64(price) / 1000
	d.Transactions++
	d.Volume += amount
	d.SumCost += int64(amount) * price
	d.SumPriceSq += float64(amount) * p * p
}

// upkeep is the end of global-intents/market.js for one order: a cancelled or expired order
// goes (an expired one refunding the fee on what was left), and an order's amount and active
// flag follow its terminal and its owner's credits. An order created this tick waits a tick.
func (m *marketTick) upkeep(o *Order) {
	w := m.w
	if m.gone[o.ID] {
		delete(w.orders, o.ID)
		return
	}
	if o.User != "" && m.botTime-o.Created > MarketOrderLifeTime {
		w.credits[o.User] += int64(float64(o.RemainingAmount) * float64(o.Price) * MarketFee)
		delete(w.orders, o.ID)
		return
	}
	if o.User == "" {
		return
	}
	t := m.byRoom[o.RoomName]
	if o.Type == OrderSell {
		avail := 0
		if t != nil && t.User == o.User {
			avail = t.Store[o.ResourceType]
		}
		avail = min(avail, o.RemainingAmount)
		switch {
		case o.Active && avail <= 0:
			o.Active, o.Amount = false, 0
		case avail > 0:
			o.Active, o.Amount = true, avail
		}
		return
	}
	amount := min(int(w.credits[o.User]/o.Price), o.RemainingAmount)
	if t != nil && t.User != "" {
		amount = min(amount, max(0, t.StoreCapacity-t.UsedCapacity("")))
	}
	o.Amount = amount
	o.Active = t != nil && t.User == o.User && amount > 0
}

// MarketOrders returns copies of the active orders of res ("" for every resource), by ID.
func (w *World) MarketOrders(res string) []Order {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var out []Order
	for _, o := range w.orders {
		if o.Active && (res == "" || o.ResourceType == res) {
			out = append(out, *o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// UserOrders returns copies of user's orders, active or not, by ID.
func (w *World) UserOrders(user string) []Order {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var out []Order
	for _, o := range w.orders {
		if o.User == user {
			out = append(out, *o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// OrderByID returns a copy of order id: user's own in any state, anyone's while active.
func (w *World) OrderByID(user, id string) (Order, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	o := w.orders[id]
	if o == nil || !o.Active && o.User != user {
		return Order{}, false
	}
	return *o, true
}

// MarketHistory is Game.market.getHistory: res's ("" for every resource) player sales by
// market day over the last MarketHistoryDays days, oldest first.
func (w *World) MarketHistory(res string) []MarketStat {
	w.mu.RLock()
	defer w.mu.RUnlock()
	today := w.GameTime / MarketDayTicks
	days := slices.Clone(w.marketDays)
	sort.SliceStable(days, func(i, j int) bool { return days[i].Day < days[j].Day })
	var out []MarketStat
	for _, d := range days {
		if d.Day <= today-MarketHistoryDays || res != "" && d.ResourceType != res || d.Volume <= 0 {
			continue
		}
		avg := float64(d.SumCost) / 1000 / float64(d.Volume)
		variance := max(0, d.SumPriceSq/float64(d.Volume)-avg*avg)
		out = append(out, MarketStat{
			ResourceType: d.ResourceType, Date: marketEpoch.AddDate(0, 0, int(d.Day)).Format("2006-01-02"),
			Transactions: d.Transactions, Volume: d.Volume,
			AvgPrice: round3(avg), StddevPrice: round3(math.Sqrt(variance)),
		})
	}
	return out
}

// MarketCandles returns res's market days that getHistory shows, oldest first. A day saved
// before candles were recorded has its average as open, high, low and close.
func (w *World) MarketCandles(res string) []MarketCandle {
	w.mu.RLock()
	defer w.mu.RUnlock()
	today := w.GameTime / MarketDayTicks
	var out []MarketCandle
	for _, d := range w.marketDays {
		if d.ResourceType != res || d.Day <= today-MarketHistoryDays || d.Volume <= 0 {
			continue
		}
		avg := float64(d.SumCost) / 1000 / float64(d.Volume)
		c := MarketCandle{Day: d.Day, Avg: avg, Open: avg, High: avg, Low: avg, Close: avg, Volume: d.Volume, Transactions: d.Transactions}
		if d.High > 0 {
			c.Open, c.High, c.Low, c.Close = float64(d.Open)/1000, float64(d.High)/1000, float64(d.Low)/1000, float64(d.Close)/1000
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	return out
}

// MarketDeals returns the last limit transactions that filled a market order, newest first.
// The slice is a copy.
func (w *World) MarketDeals(limit int) []Transaction {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var out []Transaction
	for i := len(w.Transactions) - 1; i >= 0 && len(out) < limit; i-- {
		if tr := w.Transactions[i]; tr.Order != nil {
			out = append(out, tr)
		}
	}
	return out
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

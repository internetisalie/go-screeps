package lua

import (
	"encoding/json"

	rt "github.com/internetisalie/golua/runtime"
)

// roomGetEventLog is Room.getEventLog(raw) (rooms.js): the room's events from the last tick,
// parsed once per turn, or with raw the JSON string itself.
func (vm *BotVM) roomGetEventLog(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	self, err := checkTable(c, 0)
	if err != nil {
		return nil, err
	}
	roomName, ok := vm.roomNameOf(self)
	if !ok || vm.world == nil {
		return c.PushingNext1(t.Runtime, rt.NilValue), nil
	}
	if rt.Truth(argAt(c, 1)) {
		raw, err := json.Marshal(vm.world.RoomEventLog(roomName))
		if err != nil {
			return nil, err
		}
		if string(raw) == "null" {
			raw = []byte("[]")
		}
		return c.PushingNext1(t.Runtime, rt.StringValue(string(raw))), nil
	}
	if cached := vm.eventLogs[roomName]; cached != nil {
		return c.PushingNext1(t.Runtime, rt.TableValue(cached)), nil
	}
	list := rt.NewTable()
	for _, ev := range vm.world.RoomEventLog(roomName) {
		e := rt.NewTableWithCapacity(0, 3)
		tblSet(e, "event", rt.IntValue(int64(ev.Event)))
		tblSet(e, "objectId", rt.StringValue(ev.ObjectID))
		if ev.Data != nil {
			tblSet(e, "data", rt.TableValue(goMapToLuaTable(ev.Data)))
		}
		appendList(list, rt.TableValue(e))
	}
	if vm.eventLogs == nil {
		vm.eventLogs = map[string]*rt.Table{}
	}
	vm.eventLogs[roomName] = list
	return c.PushingNext1(t.Runtime, rt.TableValue(list)), nil
}

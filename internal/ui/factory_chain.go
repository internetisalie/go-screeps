package ui

import (
	"encoding/json"

	"github.com/bankai-tensei/gowaku"

	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
)

// chainRead is a room's factory chain target as its owner's bot last kept it, read off the UI
// thread once per tick: who names the bot and room, and tick the tick it was read at.
type chainRead struct {
	who     string
	tick    int64
	reading bool
	target  string
}

// chainTargetOf reads the bundled bots' convention: Memory.rooms[room].chain.target, the
// commodity the factory's chain makes. A bot that keeps none shows none.
func chainTargetOf(mem map[string]any) string {
	chain, _ := mem["chain"].(map[string]any)
	target, _ := chain["target"].(string)
	return target
}

// factoryChain returns the chain target of factory's owner in its room from the last read of
// its Memory, and starts a new read when the room or tick has changed since. It needs the local
// runner.
func (s *worldPaneState) factoryChain(factory screeps.RoomObject) string {
	runner := s.session.localRunner
	bot := s.snap.Users[factory.User]
	if runner == nil || bot == "" {
		return ""
	}
	r := &s.chainMem
	who, tick := bot+"\x00"+s.snap.Room, s.snap.GameTime
	if (r.who != who || r.tick != tick) && !r.reading {
		r.reading = true
		path := lua.MemoryPath{{Name: "rooms"}, {Name: s.snap.Room}}
		go func() {
			var mem map[string]any
			if text, err := runner.MemoryJSON(bot, path); err == nil {
				_ = json.Unmarshal([]byte(text), &mem) // not a table: no chain
			}
			target := chainTargetOf(mem)
			gowaku.Post(func() {
				set := func() { r.who, r.tick, r.reading, r.target = who, tick, false, target }
				if s.Mounted() {
					s.SetState(set)
				} else {
					set()
				}
			})
		}()
	}
	if r.who != who {
		return ""
	}
	return r.target
}

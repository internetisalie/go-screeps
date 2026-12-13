package ui

import (
	"encoding/json"
	"fmt"

	"github.com/bankai-tensei/gowaku"

	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
)

// creepAssignment is what a creep's bot says it is for, read from its Memory: the role, and
// the task it holds with that task's target, described for the card.
type creepAssignment struct {
	role, task string
}

// creepMemoryRead is the selected creep's Memory as last read, off the UI thread, once per
// tick: who names the bot and creep, and tick the tick it was read at.
type creepMemoryRead struct {
	who     string
	tick    int64
	reading bool
	mem     map[string]any
	// route is the creep's moveTo path ahead, when its bot keeps one (routeOK).
	route   lua.CreepRoute
	routeOK bool
	// search is the last path search its bot's moveTo made for it (searchOK).
	search   lua.PathSearch
	searchOK bool
}

// creepAssignmentOf reads the bundled bots' conventions: Memory.creeps[name].role, a job held
// through Hive.act ({action, id}), a starter builder's builderOrder ({action, target}), and a
// targetRoom for creeps sent to another room. A bot that keeps none of these shows nothing.
func creepAssignmentOf(mem map[string]any, objects []screeps.RoomObject) creepAssignment {
	var a creepAssignment
	a.role, _ = mem["role"].(string)
	action, target := "", ""
	if job, ok := mem["job"].(map[string]any); ok {
		action, _ = job["action"].(string)
		target, _ = job["id"].(string)
	} else if order, ok := mem["builderOrder"].(map[string]any); ok {
		action, _ = order["action"].(string)
		target, _ = order["target"].(string)
	}
	switch {
	case action != "" && target != "":
		a.task = action + " → " + describeTarget(target, objects)
	case action != "":
		a.task = action
	}
	if room, _ := mem["targetRoom"].(string); room != "" {
		if a.task == "" {
			a.task = "Heading to " + room
		} else {
			a.task += " • for " + room
		}
	}
	return a
}

// describeTarget names an object by type and tile when it is in the room in view, and by a
// shortened id otherwise.
func describeTarget(id string, objects []screeps.RoomObject) string {
	for _, o := range objects {
		if o.ID == id {
			name := o.Type
			if o.Name != "" {
				name = o.Name
			}
			return fmt.Sprintf("%s (%d, %d)", name, o.X, o.Y)
		}
	}
	if len(id) > 8 {
		id = id[:8] + "…"
	}
	return id
}

// creepAssignment returns the selected creep's assignment from the last read of its Memory,
// and starts a new read when the creep or tick has changed since. It needs the local runner.
func (s *worldPaneState) creepAssignment(obj screeps.RoomObject) *creepAssignment {
	runner := s.session.localRunner
	if runner == nil || obj.Type != "creep" {
		return nil
	}
	bot := s.snap.Users[obj.User]
	if bot == "" {
		return nil
	}
	r := &s.creepMem
	who, tick := bot+"\x00"+obj.Name, s.snap.GameTime
	if (r.who != who || r.tick != tick) && !r.reading {
		r.reading = true
		path, room := creepMemoryPath(obj), s.snap.Room
		go func() {
			text, err := runner.MemoryJSON(bot, path)
			var mem map[string]any
			if err == nil {
				_ = json.Unmarshal([]byte(text), &mem) // not a table: no assignment
			}
			route, routeOK := runner.CreepRoute(bot, obj.Name, room, obj.X, obj.Y)
			search, searchOK := runner.CreepSearch(bot, obj.ID)
			gowaku.Post(func() {
				set := func() {
					r.who, r.tick, r.reading, r.mem = who, tick, false, mem
					r.route, r.routeOK = route, routeOK
					r.search, r.searchOK = search, searchOK
				}
				if s.Mounted() {
					s.SetState(set)
				} else {
					set()
				}
			})
		}()
	}
	if r.who != who || r.mem == nil {
		return nil // nothing read yet for this creep
	}
	a := creepAssignmentOf(r.mem, s.snap.Objects)
	if a.role == "" && a.task == "" {
		return nil
	}
	return &a
}

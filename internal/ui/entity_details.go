package ui

import (
	"fmt"
	"go-screeps/internal/screeps"
	"sort"
	"strings"
)

// entityDetails interprets one snapshot for both the hover and selected cards.
type entityDetails struct {
	obj    screeps.RoomObject
	tick   int64
	creep  *creepDetails
	action string
	store  *storeDetails
}
type creepDetails struct {
	fatigue, ttl, carryParts int
	body                     []bodyPartDetail
}
type bodyPartDetail struct {
	typ  string
	dead bool
}
type storeDetails struct {
	used, capacity int
	contents       string
}

func describeEntity(obj screeps.RoomObject, tick int64) entityDetails {
	d := entityDetails{obj: obj, tick: tick, action: formatActionLog(obj), creep: describeCreep(obj, tick)}
	carry := 0
	if d.creep != nil {
		carry = d.creep.carryParts
	}
	d.store = describeStore(obj, carry)
	return d
}

func describeCreep(obj screeps.RoomObject, tick int64) *creepDetails {
	if obj.Type != "creep" && obj.Type != "powerCreep" {
		return nil
	}
	c := &creepDetails{ttl: -1}
	c.fatigue, _ = intField(obj.Raw, "fatigue")
	if age, ok := intField(obj.Raw, "ageTime"); ok && tick > 0 {
		c.ttl = max(0, age-int(tick))
	}
	body, _ := obj.Raw["body"].([]any)
	for _, item := range body {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := m["type"].(string)
		hits, known := intField(m, "hits")
		c.body = append(c.body, bodyPartDetail{typ: typ, dead: known && hits <= 0})
		if typ == "carry" {
			c.carryParts++
		}
	}
	sort.SliceStable(c.body, func(i, j int) bool { return bodyPartOrder(c.body[i].typ) < bodyPartOrder(c.body[j].typ) })
	return c
}

func describeStore(obj screeps.RoomObject, carry int) *storeDetails {
	if capacity := storeCapacity(obj, carry); capacity > 0 || len(obj.Store) > 0 {
		st := &storeDetails{capacity: capacity, contents: "Empty"}
		var resources []string
		for k := range obj.Store {
			n, _ := intField(obj.Store, k)
			st.used += n
			if n > 0 {
				resources = append(resources, fmt.Sprintf("%s: %d", k, n))
			}
		}
		if len(resources) > 0 {
			sort.Strings(resources)
			st.contents = strings.Join(resources, ", ")
		}
		return st
	}
	return nil
}

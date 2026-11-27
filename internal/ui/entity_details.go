package ui

import (
	"fmt"
	"go-screeps/internal/screeps"
	"sort"
	"strings"
)

// entityDetails interprets one snapshot for both the hover and selected cards.
type entityDetails struct {
	obj     screeps.RoomObject
	tick    int64
	creep   bool
	fatigue int
	action  string
	body    []any
	ttl     int
	store   *storeDetails
}
type storeDetails struct {
	used, capacity int
	contents       string
}

func describeEntity(obj screeps.RoomObject, tick int64) entityDetails {
	d := entityDetails{obj: obj, tick: tick, creep: obj.Type == "creep" || obj.Type == "powerCreep", action: formatActionLog(obj), ttl: -1}
	carry := 0
	if d.creep {
		d.fatigue, _ = intField(obj.Raw, "fatigue")
		d.body, _ = obj.Raw["body"].([]any)
		for _, item := range d.body {
			m, _ := item.(map[string]any)
			if m["type"] == "carry" {
				carry++
			}
		}
		if age, ok := intField(obj.Raw, "ageTime"); ok && tick > 0 {
			d.ttl = max(0, age-int(tick))
		}
	}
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
		d.store = st
	}
	return d
}

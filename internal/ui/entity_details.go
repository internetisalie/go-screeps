package ui

import (
	"fmt"
	"sort"
	"strings"

	"go-screeps/internal/screeps"
)

// entityDetails interprets one snapshot for both the hover and selected cards.
type entityDetails struct {
	obj                         screeps.RoomObject
	energyCapacity              int
	regen, mineralAmount, decay *int
	mineralType                 *string
	creep                       *creepDetails
	action                      string
	store                       *storeDetails
	controller                  *controllerDetails
	spawning                    *spawnDetails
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
	used, capacity, energy int
	contents               string
}

func describeEntity(obj screeps.RoomObject, tick int64) entityDetails {
	d := entityDetails{obj: obj, action: formatActionLog(obj), creep: describeCreep(obj, tick)}
	remaining := func(key string) *int {
		if end, ok := intField(obj.Raw, key); ok && tick > 0 {
			n := max(0, end-int(tick))
			return &n
		}
		return nil
	}
	d.decay = remaining("nextDecayTime")
	if d.decay == nil {
		d.decay = remaining("decayTime")
	}
	carry := 0
	if d.creep != nil {
		carry = d.creep.carryParts
	}
	d.store = describeStore(obj, carry)
	switch obj.Type {
	case "source":
		d.energyCapacity, _ = intField(obj.Raw, "energyCapacity")
		d.regen = remaining("nextRegenerationTime")
	case "mineral":
		if n, ok := intField(obj.Raw, "mineralAmount"); ok {
			d.mineralAmount = &n
		}
		if name, ok := obj.Raw["mineralType"].(string); ok {
			d.mineralType = &name
		}
	case "controller":
		d.controller = describeController(obj, tick)
	case "spawn", "invaderCore":
		d.spawning = describeSpawn(obj, tick)
	}
	return d
}

type controllerDetails struct {
	level, progress, progressTotal     int
	downgrade, safeModeAvailable       *int // Zero is meaningful; nil means unavailable.
	safeMode, reserved, upgradeBlocked int  // Remaining active ticks.
	reservationUser                    string
}

func describeController(obj screeps.RoomObject, tick int64) *controllerDetails {
	c := &controllerDetails{level: obj.Level}
	if p, ok := intField(obj.Raw, "progress"); ok {
		c.progress = p
		c.progressTotal, _ = intField(obj.Raw, "progressTotal")
	}
	if end, ok := intField(obj.Raw, "downgradeTime"); ok && tick > 0 {
		remaining := max(0, end-int(tick))
		c.downgrade = &remaining
	}
	remaining := func(key string) int {
		if end, ok := intField(obj.Raw, key); ok {
			return max(0, end-int(tick))
		}
		return 0
	}
	c.safeMode = remaining("safeMode")
	if n, ok := intField(obj.Raw, "safeModeAvailable"); ok {
		c.safeModeAvailable = &n
	}
	c.reservationUser, _ = obj.Raw["reservationUser"].(string)
	if c.reservationUser != "" {
		c.reserved = remaining("reservationEndTime")
	}
	c.upgradeBlocked = remaining("upgradeBlocked")
	return c
}

type spawnDetails struct {
	name       string
	done, need int
}

func describeSpawn(obj screeps.RoomObject, tick int64) *spawnDetails {
	if len(obj.Spawning) == 0 {
		return nil
	}
	name, _ := obj.Spawning["name"].(string)
	need, _ := intField(obj.Spawning, "needTime")
	end, _ := intField(obj.Spawning, "spawnTime")
	return &spawnDetails{name: name, need: need, done: max(0, need-max(0, end-int(tick)))}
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
	sort.SliceStable(c.body, func(i, j int) bool { return bodyPart(c.body[i].typ).order < bodyPart(c.body[j].typ).order })
	return c
}

func describeStore(obj screeps.RoomObject, carry int) *storeDetails {
	if capacity := storeCapacity(obj, carry); capacity > 0 || len(obj.Store) > 0 {
		st := &storeDetails{capacity: capacity, contents: "Empty"}
		st.energy, _ = intField(obj.Store, "energy")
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

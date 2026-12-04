package ui

import (
	"time"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
)

// Sample plans at display cadence independently of simulation speed. Switching rooms
// or explicitly enabling the layer requests a fresh sample immediately.
func (s *worldScene) refreshBlueprints(force bool) {
	if s.painter.HideBlueprints || s.session.localRunner == nil {
		return
	}
	if !force && s.blueprintRoom == s.snap.Room && time.Since(s.blueprintAt) < 250*time.Millisecond {
		return
	}
	rooms := append([]*screeps.RoomSnapshot{&s.snap}, s.painter.Neighbors...)
	owners := make(map[string]string, len(rooms))
	for _, r := range rooms {
		for _, o := range r.Objects {
			if o.Type == engine.StructureController && o.User != "" {
				owners[r.Room] = o.User
				break
			}
			if o.Type == engine.StructureSpawn {
				owners[r.Room] = o.User
			}
		}
	}
	plans := s.session.localRunner.ConstructionPlans(owners)
	markers := make(map[string][]screeps.VisualOp, len(plans))
	for _, r := range rooms {
		if plan := plans[r.Room]; len(plan) > 0 {
			markers[r.Room] = blueprintMarkers(plan, r.Objects)
		}
	}
	s.painter.Blueprints = markers
	s.blueprintAt = time.Now()
	s.blueprintRoom = s.snap.Room
}

type occupancy struct{ solid, road, rampart bool }

func blueprintMarkers(plan []lua.PlannedStructure, objects []screeps.RoomObject) []screeps.VisualOp {
	var occupied [engine.RoomSize][engine.RoomSize]occupancy
	for _, o := range objects {
		if !engine.InBounds(o.X, o.Y) {
			continue
		}
		kind := o.Type
		if kind == engine.TypeConstructionSite {
			kind, _ = o.Raw["structureType"].(string)
		}
		tile := &occupied[o.Y][o.X]
		switch kind {
		case engine.StructureRampart:
			tile.rampart = true
		case engine.StructureRoad:
			tile.road = true
		default:
			tile.solid = tile.solid || (&engine.Entity{Type: kind}).IsStructure()
		}
	}
	var ops []screeps.VisualOp
	for _, p := range plan {
		if op, show := blueprintMarker(p, occupied[p.Y][p.X]); show {
			ops = append(ops, op)
		}
	}
	return ops
}

func blueprintMarker(p lua.PlannedStructure, tile occupancy) (screeps.VisualOp, bool) {
	op := screeps.VisualOp{X: float32(p.X), Y: float32(p.Y), Type: "c", R: .42, SW: .1, Opac: .45}
	switch p.Kind {
	case engine.StructureRoad:
		op.Fill = "#90a4ae"
		op.R = .14
		op.Opac = .28
		return op, !tile.solid && !tile.road
	case engine.StructureRampart:
		op.Col = "#66bb6a"
		op.R = .46
		op.Opac = .3
		return op, !tile.rampart
	case engine.StructureExtension:
		op.Col = "#ffd54f"
		op.R = .34
	case engine.StructureTower:
		op.Col = "#ff7043"
	case engine.StructureContainer, engine.StructureStorage, engine.StructureLink:
		op.Type = "r"
		op.Col = "#4fc3f7"
		half := float32(.3)
		if p.Kind == engine.StructureContainer {
			op.Col = "#ffb74d"
		}
		if p.Kind == engine.StructureStorage {
			half = .36
		}
		op.X -= half
		op.Y -= half
		op.W, op.H = 2*half, 2*half
	default:
		return op, false
	}
	return op, !tile.solid
}

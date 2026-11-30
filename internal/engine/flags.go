package engine

import (
	"slices"
	"strings"
)

// Flags are each player's private markers (game/flags.js). The engine keeps them per user,
// outside the rooms' objects: other players never see them and nothing collides with them.

// FlagsLimit is FLAGS_LIMIT, the most flags a player may have.
const FlagsLimit = 10000

// COLOR_* constants: COLOR_RED (1) to COLOR_WHITE (10).
const (
	ColorRed = iota + 1
	ColorPurple
	ColorBlue
	ColorCyan
	ColorGreen
	ColorYellow
	ColorOrange
	ColorBrown
	ColorGrey
	ColorWhite
)

// MaxFlagNameLength is the longest flag name Room.createFlag accepts.
const MaxFlagNameLength = 100

// Flag is one player's flag.
type Flag struct {
	Name           string `json:"name"`
	Color          int    `json:"color"`
	SecondaryColor int    `json:"secondaryColor"`
	Room           string `json:"room"`
	X              int    `json:"x"`
	Y              int    `json:"y"`
}

// ValidColor reports whether c is a COLOR_* constant.
func ValidColor(c int) bool { return c >= ColorRed && c <= ColorWhite }

// FlagRequest creates (or, with Remove, removes) a flag at the end of the tick, as the
// createFlag and removeFlag room intents do.
type FlagRequest struct {
	Remove         bool
	Name           string
	Room           string
	X, Y           int
	Color          int
	SecondaryColor int
}

// QueueFlag queues a flag change for this tick. The API checks names and colors first; the
// change is checked again when applied.
func (w *World) QueueFlag(user string, r FlagRequest) {
	r.Room = strings.ToUpper(strings.TrimSpace(r.Room))
	w.pendingMu.Lock()
	defer w.pendingMu.Unlock()
	p := w.pendingForLocked(user)
	p.flags = append(p.flags, authorized[FlagRequest]{user, r})
}

// UserFlags returns a player's flags sorted by name.
func (w *World) UserFlags(user string) []Flag {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.userFlagsLocked(user)
}

func (w *World) userFlagsLocked(user string) []Flag {
	out := make([]Flag, 0, len(w.flags[user]))
	for _, f := range w.flags[user] {
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b Flag) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// applyFlagRequests follows room/create-flag.js and remove-flag.js, in the order queued, so a
// setPosition (remove, then create) moves the flag.
func applyFlagRequests(w *World, reqs []authorized[FlagRequest]) {
	for _, in := range reqs {
		r := in.request
		mine := w.flags[in.userID]
		if r.Remove {
			delete(mine, r.Name)
			continue
		}
		if _, exists := mine[r.Name]; exists || r.Name == "" || len(r.Name) > MaxFlagNameLength {
			continue
		}
		if !ValidColor(r.Color) || !ValidColor(r.SecondaryColor) || !InBounds(r.X, r.Y) || len(mine) >= FlagsLimit {
			continue
		}
		if w.Rooms[r.Room] == nil {
			continue
		}
		if mine == nil {
			if w.flags == nil {
				w.flags = map[string]map[string]Flag{}
			}
			mine = map[string]Flag{}
			w.flags[in.userID] = mine
		}
		mine[r.Name] = Flag{Name: r.Name, Color: r.Color, SecondaryColor: r.SecondaryColor, Room: r.Room, X: r.X, Y: r.Y}
	}
}

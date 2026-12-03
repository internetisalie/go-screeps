package engine

import "slices"

// RawMemory segments (driver runtime.js, data.js): each user has 100 string segments of up to
// 100 KB. A bot names up to 10 active segments with setActiveSegments; their contents are in
// RawMemory.segments from the next turn on, and every segment left in that table at the end
// of a turn is written back. Segments live beside the rooms, guarded by their own mutex, since
// bots read and write them between steps.
const (
	MemorySegmentCount     = 100
	MaxActiveSegments      = 10
	MemorySegmentMaxLength = 100 * 1024
)

// SegmentState is one user's segments, as kept in the world snapshot.
type SegmentState struct {
	Active []int          `json:"active,omitempty"`
	Data   map[int]string `json:"data,omitempty"`
	// Public is the segments other players may read (setPublicSegments).
	Public []int `json:"public,omitempty"`
	// DefaultPublic is setDefaultPublicSegment's id; 0 is none, as the driver reads it.
	DefaultPublic int `json:"defaultPublic,omitempty"`
	// Foreign is the other player's segment loaded each turn (setActiveForeignSegment).
	Foreign *ForeignSegmentRef `json:"foreign,omitempty"`
}

// ForeignSegmentRef is the driver's user.activeForeignSegment: the player asked for, their
// id once found, and the segment, 0 for none.
type ForeignSegmentRef struct {
	Username string `json:"username"`
	UserID   string `json:"userId,omitempty"`
	ID       int    `json:"id,omitempty"`
}

// SegmentSettings is a turn's calls that set public and foreign segments; nil fields were
// not called.
type SegmentSettings struct {
	Public        *[]int
	DefaultPublic *int // -1 clears it
	// Foreign is the last setActiveForeignSegment call; ClearForeign is a call with null.
	Foreign      *ForeignSegmentRef
	ClearForeign bool
}

// ForeignSegment is RawMemory.foreignSegment; Written is false for a segment never saved,
// whose data is undefined in the reference.
type ForeignSegment struct {
	Username string
	ID       int
	Data     string
	Written  bool
}

// ActiveMemorySegments returns the contents of user's active segments, "" for ones never
// written.
func (w *World) ActiveMemorySegments(user string) map[int]string {
	w.segMu.Lock()
	defer w.segMu.Unlock()
	st := w.segments[user]
	if st == nil {
		return nil
	}
	out := make(map[int]string, len(st.Active))
	for _, id := range st.Active {
		out[id] = st.Data[id]
	}
	return out
}

// SaveMemorySegments stores a turn's segment writes and, when setActive, the segments to
// load from the next turn. Callers have validated ids and lengths.
func (w *World) SaveMemorySegments(user string, writes map[int]string, active []int, setActive bool) {
	if len(writes) == 0 && !setActive {
		return
	}
	w.segMu.Lock()
	defer w.segMu.Unlock()
	st := w.segmentStateLocked(user)
	if len(writes) > 0 && st.Data == nil {
		st.Data = make(map[int]string, len(writes))
	}
	for id, s := range writes {
		st.Data[id] = s
	}
	if setActive {
		st.Active = slices.Clone(active)
	}
}

func (w *World) segmentsState() map[string]SegmentState {
	w.segMu.Lock()
	defer w.segMu.Unlock()
	if len(w.segments) == 0 {
		return nil
	}
	out := make(map[string]SegmentState, len(w.segments))
	for user, st := range w.segments {
		data := make(map[int]string, len(st.Data))
		for id, s := range st.Data {
			data[id] = s
		}
		out[user] = SegmentState{
			Active: slices.Clone(st.Active), Data: data, Public: slices.Clone(st.Public),
			DefaultPublic: st.DefaultPublic, Foreign: cloneForeignRef(st.Foreign),
		}
	}
	return out
}

func segmentsFromState(st map[string]SegmentState) map[string]*SegmentState {
	out := make(map[string]*SegmentState, len(st))
	for user, s := range st {
		out[user] = &SegmentState{
			Active: slices.Clone(s.Active), Data: s.Data, Public: slices.Clone(s.Public),
			DefaultPublic: s.DefaultPublic, Foreign: cloneForeignRef(s.Foreign),
		}
	}
	return out
}

func cloneForeignRef(f *ForeignSegmentRef) *ForeignSegmentRef {
	if f == nil {
		return nil
	}
	c := *f
	return &c
}

// segmentStateLocked returns user's segment state, creating it. segMu is held.
func (w *World) segmentStateLocked(user string) *SegmentState {
	if w.segments == nil {
		w.segments = map[string]*SegmentState{}
	}
	st := w.segments[user]
	if st == nil {
		st = &SegmentState{}
		w.segments[user] = st
	}
	return st
}

// SaveSegmentSettings stores a turn's public and foreign segment calls as driver make.js
// does.
func (w *World) SaveSegmentSettings(user string, s SegmentSettings) {
	if s.Public == nil && s.DefaultPublic == nil && s.Foreign == nil && !s.ClearForeign {
		return
	}
	foreignOwner := ""
	if s.Foreign != nil {
		foreignOwner = w.userIDByName(s.Foreign.Username)
	}
	w.segMu.Lock()
	defer w.segMu.Unlock()
	st := w.segmentStateLocked(user)
	// make.js writes publicSegments only when the joined list is non-empty, so an empty
	// call leaves the earlier list.
	if s.Public != nil && len(*s.Public) > 0 {
		st.Public = slices.Clone(*s.Public)
	}
	if s.DefaultPublic != nil {
		st.DefaultPublic = max(*s.DefaultPublic, 0)
	}
	if s.ClearForeign {
		st.Foreign = nil
	} else if s.Foreign != nil {
		st.Foreign = w.resolveForeignLocked(st.Foreign, *s.Foreign, foreignOwner)
	}
}

// resolveForeignLocked is make.js's update of activeForeignSegment. A call naming the same
// player with an id keeps the player found before; otherwise the player is looked up by
// name, and with no id (or id 0) takes their default public segment. An unknown player is
// kept unresolved, so nothing loads. segMu is held.
func (w *World) resolveForeignLocked(prev *ForeignSegmentRef, call ForeignSegmentRef, owner string) *ForeignSegmentRef {
	if prev != nil && prev.Username == call.Username && call.ID != 0 {
		next := *prev
		next.ID = call.ID
		return &next
	}
	ref := &ForeignSegmentRef{Username: call.Username, UserID: owner, ID: call.ID}
	if o := w.segments[owner]; owner != "" && o != nil && ref.ID == 0 {
		ref.ID = o.DefaultPublic
	}
	return ref
}

// userIDByName finds a user's id from their name.
func (w *World) userIDByName(name string) string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	for id, n := range w.Users {
		if n == name {
			return id
		}
	}
	return ""
}

// ForeignMemorySegment is what driver data.js loads into RawMemory.foreignSegment: the
// segment user asked for, if its owner has made it public. A segment id of 0 never loads,
// as the driver tests the id for truth.
func (w *World) ForeignMemorySegment(user string) (ForeignSegment, bool) {
	w.segMu.Lock()
	defer w.segMu.Unlock()
	st := w.segments[user]
	if st == nil || st.Foreign == nil || st.Foreign.UserID == "" || st.Foreign.ID == 0 {
		return ForeignSegment{}, false
	}
	f := st.Foreign
	owner := w.segments[f.UserID]
	if owner == nil || !slices.Contains(owner.Public, f.ID) {
		return ForeignSegment{}, false
	}
	data, written := owner.Data[f.ID]
	return ForeignSegment{Username: f.Username, ID: f.ID, Data: data, Written: written}, true
}

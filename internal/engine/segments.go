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
	if w.segments == nil {
		w.segments = map[string]*SegmentState{}
	}
	st := w.segments[user]
	if st == nil {
		st = &SegmentState{}
		w.segments[user] = st
	}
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
		out[user] = SegmentState{Active: slices.Clone(st.Active), Data: data}
	}
	return out
}

func segmentsFromState(st map[string]SegmentState) map[string]*SegmentState {
	out := make(map[string]*SegmentState, len(st))
	for user, s := range st {
		out[user] = &SegmentState{Active: slices.Clone(s.Active), Data: s.Data}
	}
	return out
}

package ui

import (
	"fmt"
	"strings"
	"testing"

	"go-screeps/internal/lua"
)

// graphText writes a laid-out graph, a row a line: the dot's lane, then the lines below it, the
// live ones marked.
func graphText(rows []graphRow) string {
	var out []string
	for _, r := range rows {
		s := fmt.Sprint(r.lane)
		for _, l := range r.below {
			s += fmt.Sprintf(" %d-%d", l.from, l.to)
			if l.live {
				s += "*"
			}
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

// The graph joins each checkpoint to its nearest ancestor left, keeps the line to the world now
// leftmost, and gives branches off the same checkpoint one lane.
func TestLayOutCheckpoints(t *testing.T) {
	// Checkpoints are newest first, each its ID and then its ancestors.
	for _, c := range []struct {
		name, lineage string
		all           []string
		lanes         int
		want          string
	}{
		{"none", "", nil, 1, "0"},
		{"a line", "b a", []string{"b a", "a"}, 1, "0 0-0*\n0 0-0*\n0"},
		{"retries share a lane", "a", []string{"d a", "c a", "b a", "a"}, 2, "0 0-0*\n1 0-0* 1-0\n1 0-0* 1-0\n1 0-0* 1-0\n0"},
		{"an older branch", "d a", []string{"d a", "c b a", "b a", "a"}, 2, "0 0-0*\n0 0-0*\n1 0-0* 1-1\n1 0-0* 1-0\n0"},
		{"a branch newer than the line", "b a", []string{"c a", "b a", "a"}, 2, "0 0-0*\n1 0-0* 1-1\n0 0-0* 1-0\n0"},
		{"a deleted parent", "c b a", []string{"c b a", "a"}, 1, "0 0-0*\n0 0-0*\n0"},
		{"two roots", "b", []string{"b", "a"}, 1, "0 0-0*\n0\n0"},
	} {
		var all []lua.SnapshotInfo
		for _, p := range c.all {
			ids := strings.Fields(p)
			all = append(all, lua.SnapshotInfo{ID: ids[0], Ancestors: ids[1:]})
		}
		rows, lanes := layOutCheckpoints(strings.Fields(c.lineage), all)
		if got := graphText(rows); got != c.want || lanes != c.lanes {
			t.Errorf("%s: %d lanes, want %d:\n%s\nwant:\n%s", c.name, lanes, c.lanes, got, c.want)
		}
	}
}

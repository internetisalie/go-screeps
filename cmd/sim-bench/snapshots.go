package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"

	"go-screeps/bots"
	"go-screeps/bots/shared"
	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// A snapshot line is a directory of saves of one match, tick-<game time>.json, grown a chunk
// at a time (-grow) so that late-game states need not be replayed from tick 0. manifest.json
// records the seed and, per snapshot, what made it: later snapshots go stale when the bots or
// the engine change, and -regrow starts the line again.
type snapshotLine struct {
	dir       string
	Seed      int64                   `json:"seed"`
	Snapshots map[string]snapshotInfo `json:"snapshots"` // by game time
}

type snapshotInfo struct {
	Bots     string `json:"bots"`     // botsFingerprint of the scripts that played
	Revision string `json:"revision"` // the commit sim-bench was built from, "+dirty" if modified
}

const manifestName = "manifest.json"

// openLine reads the line in dir, a new one for seed when there is none. With regrow it
// deletes the line's snapshots, keeping its seed.
func openLine(dir string, seed int64, regrow bool) (*snapshotLine, error) {
	l := &snapshotLine{dir: dir, Seed: seed, Snapshots: map[string]snapshotInfo{}}
	raw, err := os.ReadFile(filepath.Join(dir, manifestName))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(raw, l); err != nil {
			return nil, fmt.Errorf("%s: %w", manifestName, err)
		}
	}
	if regrow {
		for tick := range l.Snapshots {
			if err := os.Remove(filepath.Join(dir, "tick-"+tick+".json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		}
		l.Snapshots = map[string]snapshotInfo{}
		return l, l.write()
	}
	if newest := l.newestTick(); newest != "" && l.Snapshots[newest].Bots != botsFingerprint() {
		log.Printf("warning: %s was made by other bots than these; -regrow starts the line again", l.newest())
	}
	return l, nil
}

func (l *snapshotLine) newestTick() string {
	ticks := make([]int64, 0, len(l.Snapshots))
	for t := range l.Snapshots {
		if n, err := strconv.ParseInt(t, 10, 64); err == nil {
			ticks = append(ticks, n)
		}
	}
	if len(ticks) == 0 {
		return ""
	}
	sort.Slice(ticks, func(i, j int) bool { return ticks[i] < ticks[j] })
	return strconv.FormatInt(ticks[len(ticks)-1], 10)
}

// newest is the path of the line's latest snapshot, or "" for a line not yet started.
func (l *snapshotLine) newest() string {
	if t := l.newestTick(); t != "" {
		return filepath.Join(l.dir, "tick-"+t+".json")
	}
	return ""
}

// snapshot saves the match when the game time is a multiple of every.
func (l *snapshotLine) snapshot(runner *lua.LocalRunner, world *engine.World, every int) {
	if l == nil || every <= 0 || world.GameTime%int64(every) != 0 {
		return
	}
	tick := strconv.FormatInt(world.GameTime, 10)
	path := filepath.Join(l.dir, "tick-"+tick+".json")
	if err := runner.SaveState(path); err != nil {
		log.Fatal(err)
	}
	l.Snapshots[tick] = snapshotInfo{Bots: botsFingerprint(), Revision: buildRevision()}
	if err := l.write(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("snapshot %s\n", path)
}

func (l *snapshotLine) write() error {
	raw, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(l.dir, manifestName), append(raw, '\n'), 0o644)
}

// botsFingerprint is a hash of the bundled bots' Lua: the starter, the raider and the shared
// library.
func botsFingerprint() string {
	h := sha256.New()
	for _, fsys := range []fs.FS{bots.StarterFS, bots.RaiderFS} {
		err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := fs.ReadFile(fsys, path)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(h, "%s %d\n", path, len(data)) // a hash.Hash never fails a write
			h.Write(data)
			return nil
		})
		if err != nil {
			log.Fatal(err)
		}
	}
	h.Write(shared.Kernel)
	h.Write(shared.Compose)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func buildRevision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	rev, dirty := "", ""
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			if s.Value == "true" {
				dirty = "+dirty"
			}
		}
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	return rev + dirty
}

package lua

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go-screeps/internal/engine"
)

// quickSlot is the one slot whose ID is not random, the file of an older quicksave; it lists and
// opens as any saved world.
const quickSlot = "quick"

// SnapshotInfo is the first field of a named save, so listing reads only its preview.
type SnapshotInfo struct {
	ID, Name           string
	Tick               int64
	Created            time.Time
	Rooms, Creeps, GCL int
	// Auto marks a checkpoint the viewer took by itself.
	Auto bool `json:",omitempty"`
	// Ancestors are the checkpoints this one came from, the latest first. They may have been
	// deleted since, so its parent is the first still there.
	Ancestors []string `json:",omitempty"`

	Size    int64  `json:"-"`
	Problem string `json:"-"`
}

type SnapshotStore struct{ Dir string }

func DefaultSnapshotStore() (SnapshotStore, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return SnapshotStore{}, err
	}
	return SnapshotStore{filepath.Join(d, "go-screeps", "snapshots")}, nil
}

func (s SnapshotStore) path(id string) (string, error) {
	if id != quickSlot {
		if len(id) != 32 {
			return "", fmt.Errorf("invalid snapshot ID")
		}
		if _, err := hex.DecodeString(id); err != nil {
			return "", fmt.Errorf("invalid snapshot ID: %w", err)
		}
	}
	return filepath.Join(s.Dir, id+".json"), nil
}

// Save creates a named slot if id is empty, or atomically replaces the specified slot.
func (s SnapshotStore) Save(r *LocalRunner, id, name string) (SnapshotInfo, error) {
	draft, err := r.CaptureSnapshot()
	if err != nil {
		return SnapshotInfo{}, err
	}
	return s.SaveDraft(draft, id, name)
}

// SnapshotDraft holds the tick shown in the Save As preview while the user names it.
type SnapshotDraft struct {
	state SaveFile
	Info  SnapshotInfo
}

// snapshotName is name trimmed, or an error if it is empty or too long.
func snapshotName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 160 {
		return "", fmt.Errorf("enter a snapshot name (1–160 bytes)")
	}
	return name, nil
}

func newSnapshotID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (s SnapshotStore) SaveDraft(d SnapshotDraft, id, name string) (SnapshotInfo, error) {
	name, err := snapshotName(name)
	if err != nil {
		return SnapshotInfo{}, err
	}
	if id == "" {
		id = newSnapshotID()
	}
	path, err := s.path(id)
	if err != nil {
		return SnapshotInfo{}, err
	}
	sf, info := d.state, d.Info
	info.ID, info.Name = id, name
	sf.Snapshot = &info
	err = writeSaveFile(path, sf)
	return info, err
}

// Rename gives the snapshot id a new name, keeping its world and when it was made.
func (s SnapshotStore) Rename(id, name string) (SnapshotInfo, error) {
	name, err := snapshotName(name)
	if err != nil {
		return SnapshotInfo{}, err
	}
	path, err := s.path(id)
	if err != nil {
		return SnapshotInfo{}, err
	}
	sf, err := LoadSaveFile(path)
	if err != nil {
		return SnapshotInfo{}, err
	}
	if sf.Snapshot == nil || sf.Snapshot.ID != id {
		return SnapshotInfo{}, fmt.Errorf("missing snapshot preview")
	}
	info := *sf.Snapshot
	info.Name = name
	sf.Snapshot = &info
	return info, writeSaveFile(path, *sf)
}

func (r *LocalRunner) CaptureSnapshot() (SnapshotDraft, error) {
	if err := r.lockStep(); err != nil {
		return SnapshotDraft{}, err
	}
	defer r.stepMu.Unlock()
	return r.captureSnapshotLocked(), nil
}

// captureSnapshotLocked is CaptureSnapshot for a caller that holds stepMu.
func (r *LocalRunner) captureSnapshotLocked() SnapshotDraft {
	sf := r.captureStateLocked()
	info := SnapshotInfo{Tick: sf.World.GameTime, Created: time.Now(), Rooms: len(sf.World.Rooms), GCL: 1}
	for _, room := range sf.World.Rooms {
		for _, e := range room.Entities {
			if e.Type == engine.TypeCreep {
				info.Creeps++
			}
		}
	}
	if len(r.bots) > 0 {
		r.world.RLock()
		info.GCL, _, _ = r.world.UserGCLInfoLocked(r.bots[0].UserID)
		r.world.RUnlock()
	}
	return SnapshotDraft{sf, info}
}

func (s SnapshotStore) Load(id string) (*SaveFile, error) {
	p, err := s.path(id)
	if err != nil {
		return nil, err
	}
	return LoadSaveFile(p)
}

func (s SnapshotStore) Delete(id string) error {
	p, err := s.path(id)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

func (s SnapshotStore) List() ([]SnapshotInfo, error) {
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result []SnapshotInfo
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		p, err := s.path(id)
		if err != nil {
			continue
		}
		info, err := snapshotPreview(p, id)
		if err != nil {
			info = SnapshotInfo{ID: id, Name: id, Problem: err.Error()}
		}
		result = append(result, info)
	}
	slices.SortFunc(result, func(a, b SnapshotInfo) int { return cmp.Or(b.Created.Compare(a.Created), strings.Compare(a.ID, b.ID)) })
	return result, nil
}

func snapshotPreview(path, id string) (SnapshotInfo, error) {
	var info SnapshotInfo
	f, err := os.Open(path)
	if err != nil {
		return info, err
	}
	defer func() { _ = f.Close() }()
	dec := json.NewDecoder(io.LimitReader(f, 8192))
	first, err := dec.Token()
	if err != nil || first != json.Delim('{') {
		return info, fmt.Errorf("invalid snapshot header")
	}
	key, err := dec.Token()
	if err != nil || key != "snapshot" {
		return info, fmt.Errorf("missing snapshot preview")
	}
	if err := dec.Decode(&info); err != nil {
		return info, err
	}
	if info.ID != id {
		return info, fmt.Errorf("snapshot ID mismatch")
	}
	stat, err := f.Stat()
	if err == nil {
		info.Size = stat.Size()
	}
	return info, err
}

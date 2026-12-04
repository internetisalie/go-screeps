package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// recentDirsKept is how many bot directories the menus offer.
const recentDirsKept = 5

// recentDir is a bot directory a script was last taken from, and when.
type recentDir struct {
	Path string    `json:"path"`
	Used time.Time `json:"used"`
}

// recentDirs keeps the bot directories used last in a file, newest first. With path empty it
// keeps nothing.
type recentDirs struct{ path string }

func defaultRecentDirs() recentDirs {
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return recentDirs{filepath.Join(dir, "go-screeps", "recent_bot_dirs.json")}
	}
	return recentDirs{}
}

// list is the directories, newest first; an unreadable file is an empty list.
func (r recentDirs) list() []recentDir {
	if r.path == "" {
		return nil
	}
	data, err := os.ReadFile(r.path)
	if err != nil {
		return nil
	}
	var dirs []recentDir
	if json.Unmarshal(data, &dirs) != nil {
		return nil
	}
	return dirs
}

// use puts dir first, used at now, keeping recentDirsKept.
func (r recentDirs) use(dir string, now time.Time) {
	if r.path == "" || dir == "" {
		return
	}
	dirs := slices.DeleteFunc(r.list(), func(d recentDir) bool { return d.Path == dir })
	dirs = append([]recentDir{{Path: dir, Used: now}}, dirs...)
	dirs = dirs[:min(len(dirs), recentDirsKept)]
	data, err := json.MarshalIndent(dirs, "", "  ")
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(r.path), 0o755) == nil {
		_ = os.WriteFile(r.path, data, 0o600)
	}
}

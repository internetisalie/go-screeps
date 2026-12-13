package ui

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"

	"go-screeps/bots"
	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
)

// sceneEntry is a scene of a scenario file the binary embeds (bots.ScenariosFS).
type sceneEntry struct {
	lua.Scene
	path string // bots/scenarios/<file>.lua
	src  []byte
}

// sceneTopics are the topics the Scenes tab groups scenes under, in order, with their icons;
// a topic not named here comes after them, in order of name, with the flask.
var sceneTopics = []struct {
	name string
	icon *paint.Path
}{
	{"Industry", icons.Glyph("factory")}, {"Economy", icons.Glyph("colonies")}, {"Combat", icons.Glyph("target")}, {"Market", icons.Glyph("market")},
}

func sceneTopicIcon(topic string) *paint.Path {
	for _, t := range sceneTopics {
		if t.name == topic {
			return t.icon
		}
	}
	return icons.Glyph("flask")
}

func sceneTopicRank(topic string) int {
	for i, t := range sceneTopics {
		if t.name == topic {
			return i
		}
	}
	return len(sceneTopics)
}

// embeddedScenes are the scenes of the embedded scenario files, by topic, then title.
var embeddedScenes = sync.OnceValue(func() []sceneEntry { return scenesIn(bots.ScenariosFS, "scenarios") })

// scenesIn lists the scenes of the .lua files in dir of fsys, by topic, then title.
func scenesIn(fsys fs.FS, dir string) []sceneEntry {
	files, _ := fs.Glob(fsys, dir+"/*.lua")
	var out []sceneEntry
	for _, f := range files {
		src, err := fs.ReadFile(fsys, f)
		if err != nil {
			continue
		}
		for _, sc := range lua.Scenes(src) {
			out = append(out, sceneEntry{Scene: sc, path: "bots/" + f, src: src})
		}
	}
	slices.SortStableFunc(out, func(a, b sceneEntry) int {
		return cmp.Or(cmp.Compare(sceneTopicRank(a.Topic), sceneTopicRank(b.Topic)), cmp.Compare(a.Topic, b.Topic), cmp.Compare(a.Title, b.Title))
	})
	return out
}

// findScene is the scene -scene names: a scene_* function of the embedded scenarios, or
// FILE.lua:scene_name, read from disk.
func findScene(name string) (sceneEntry, error) {
	if file, fn, ok := strings.Cut(name, ":"); ok && strings.HasSuffix(file, ".lua") {
		src, err := os.ReadFile(file)
		if err != nil {
			return sceneEntry{}, err
		}
		for _, sc := range lua.Scenes(src) {
			if sc.Func == fn {
				return sceneEntry{Scene: sc, path: file, src: src}, nil
			}
		}
		return sceneEntry{}, fmt.Errorf("-scene: %s has no %s", file, fn)
	}
	var names []string
	for _, e := range embeddedScenes() {
		if e.Func == name {
			return e, nil
		}
		names = append(names, e.Func)
	}
	return sceneEntry{}, fmt.Errorf("-scene: no scene %s; the built-in scenes are %s", name, strings.Join(names, ", "))
}

// sceneBots are the bot codes a scene's sim.bot takes: the stock compositions.
func sceneBots() map[string]lua.ScenarioBot {
	out := map[string]lua.ScenarioBot{}
	for name, fsys := range bots.Compositions {
		out[name] = lua.ScenarioBot{FS: fsys, Subdir: name}
	}
	return out
}

// sceneMatches is whether e shows under filter: its title, topic or description holds it,
// case aside.
func sceneMatches(e sceneEntry, filter string) bool {
	f := strings.ToLower(strings.TrimSpace(filter))
	return f == "" || strings.Contains(strings.ToLower(e.Title+"\n"+e.Topic+"\n"+e.About), f)
}

// builtScene is a scene's world as the Scenes tab shows it: built once, on a runner of its own,
// when the scene is first picked.
type builtScene struct {
	world  *engine.World
	bots   []lua.SceneBot
	err    error
	room   string // where the camera opens: the scene's, or its first bot's room
	x, y   int
	rooms  int
	owners map[string]string // user ID to name
}

// buildScene builds e's world for the Scenes tab.
func buildScene(e sceneEntry) builtScene {
	runner := lua.NewLocalRunner(engine.NewWorld(), "")
	defer runner.Close()
	b := builtScene{world: runner.World()}
	b.bots, b.err = lua.BuildScene(runner, e.path, e.src, e.Func, sceneBots(), nil)
	b.room, b.x, b.y = sceneCamera(e.Scene, b.bots)
	w := b.world
	w.RLock()
	defer w.RUnlock()
	b.rooms = len(w.Rooms)
	b.owners = map[string]string{}
	for id, name := range w.Users {
		b.owners[id] = name
	}
	return b
}

// sceneCamera is where a scene opens the camera: where its comment says, or the middle of its
// first bot's room.
func sceneCamera(sc lua.Scene, attached []lua.SceneBot) (string, int, int) {
	if sc.Room != "" {
		return sc.Room, sc.X, sc.Y
	}
	if len(attached) > 0 {
		return attached[0].Room, 25, 25
	}
	return "", 25, 25
}

// sceneSummary is a built scene's chips: its rooms, its bots by name in the order it attaches them, and whether invaders raid.
func sceneSummary(b builtScene) []string {
	names := make([]string, 0, len(b.bots))
	for _, sb := range b.bots {
		names = append(names, sb.User)
	}
	who := "No bots"
	if len(names) > 0 {
		who = plural(len(names), "bot") + " · " + strings.Join(names, ", ")
	}
	invaders := "Invaders off"
	if b.world != nil && b.world.Invaders {
		invaders = "Invaders on"
	}
	return []string{plural(b.rooms, "room"), who, invaders}
}

// scenePreviewPainter draws the room a scene opens on, tile by tile, as the minimap does, with
// a pin where the camera opens.
type scenePreviewPainter struct {
	b     builtScene
	sty   *viewerStyle
	path  paint.Path
	owner string // the first bot's name: its structures and creeps take the home colours
}

func (p *scenePreviewPainter) Paint(c *paint.Canvas, sz geom.Size) {
	w := p.b.world
	if w == nil {
		return
	}
	w.RLock()
	defer w.RUnlock()
	rm := w.Rooms[p.b.room]
	if rm == nil {
		return
	}
	cell := sz.W / iso.GridSize
	drawRadarTerrain(iso.GridSize, 1, rm, p.sty, c, 0, cell, 0, cell)
	at := func(e *engine.Entity) geom.Offset {
		return geom.Offset{X: (float32(e.X) + 0.5) * cell, Y: (float32(e.Y) + 0.5) * cell}
	}
	for _, e := range rm.Entities {
		// The minimap's blips are a few pixels for a whole room; here a tile is a few pixels,
		// so each blip is scaled to the tile, a structure's 2.2 px a tile's 0.85.
		if col, bsz, ok := structureBlip(e, p.sty, w, p.owner); ok {
			side := bsz / 2.2 * 0.85 * cell
			o := at(e)
			c.DrawRect(geom.Rect{X: o.X - side/2, Y: o.Y - side/2, W: side, H: side}, mmFill(col))
		}
	}
	for _, e := range rm.Entities {
		if e.Type != engine.TypeCreep {
			continue
		}
		col := p.sty.Map.RivalUnit
		if w.Users[e.User] == p.owner {
			col = p.sty.Map.HomeUnit
		}
		o, r := at(e), 0.45*cell
		c.DrawRRect(geom.RRectAll(geom.Rect{X: o.X - r, Y: o.Y - r, W: 2 * r, H: 2 * r}, r), mmFill(col))
	}
	tip := geom.Offset{X: (float32(p.b.x) + 0.5) / iso.GridSize * sz.W, Y: (float32(p.b.y) + 0.5) / iso.GridSize * sz.H}
	drawPin(c, &p.path, tip, 7, p.sty.Status.Danger, p.sty.Text.Primary)
}

// sceneSource names where a scene is written: its file and function.
func sceneSource(e sceneEntry) string { return fmt.Sprintf("%s · %s", e.path, e.Func) }

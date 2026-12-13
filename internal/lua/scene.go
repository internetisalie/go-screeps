package lua

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Scenes are worlds a scenario file sets up for the viewer to open: global scene_* functions
// that build a world with the sim module, as a test does, and check nothing. The comment
// above one names it:
//
//	-- Scene: Running factory
//	-- Topic: Industry
//	-- Icon: factory
//	-- Camera: W9N7 factory
//	-- RCL 7 colony making wire from stocked silicon and utrium.
//	-- The starter makes utrium bars, then wire, and sells it.
//	function scene_running_factory()
//
// Scene, Topic, Icon and Camera are each optional (the title defaults to the function's name, the
// topic to "Other", the camera to the first bot's room; Camera is a room and a tile, a room
// and a structure type, or a room alone for its centre); the other lines are its description,
// whose first line is its blurb.

// Scene is a scene_* function of a scenario file and what its comment says of it.
type Scene struct {
	Func         string
	Line         int
	Title, Topic string
	Icon         string // a viewer glyph's name, or "" for the topic's
	Blurb, About string
	// Room, X and Y are where the camera opens; Room is "" when the comment names none.
	// Target, when the comment names a structure type instead of a tile ("Camera: W9N7
	// factory"), is where in Room it opens: on the first of that type the scene built.
	Room, Target string
	X, Y         int
}

// SceneBot is a bot a scene attached: its user, its bot code and its room.
type SceneBot struct {
	User, Code, Room string
}

var sceneDecl = regexp.MustCompile(`(?m)^[ \t]*(?:function[ \t]+(scene_[A-Za-z0-9_]*)[ \t]*\(|(scene_[A-Za-z0-9_]*)[ \t]*=[ \t]*function\b)`)

// Scenes lists the scene_* functions declared at the start of a line in src, in order, with
// what the comment lines straight above each say.
func Scenes(src []byte) []Scene {
	var out []Scene
	text := string(src)
	for _, m := range sceneDecl.FindAllStringSubmatchIndex(text, -1) {
		name := ""
		switch {
		case m[2] >= 0:
			name = text[m[2]:m[3]]
		case m[4] >= 0:
			name = text[m[4]:m[5]]
		}
		sc := Scene{Func: name, Line: 1 + strings.Count(text[:m[0]], "\n"), Topic: "Other"}
		sc.Title = strings.ReplaceAll(strings.TrimPrefix(name, "scene_"), "_", " ")
		sc.readComment(commentAbove(text, m[0]))
		out = append(out, sc)
	}
	return out
}

// commentAbove is the run of "--" lines that ends on the line before offset, prefixes taken off.
func commentAbove(text string, offset int) []string {
	lines := strings.Split(text[:offset], "\n")
	lines = lines[:len(lines)-1] // the declaration's own line, up to it
	var out []string
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(l, "--") {
			break
		}
		out = append([]string{strings.TrimSpace(strings.TrimLeft(l, "-"))}, out...)
	}
	return out
}

func (sc *Scene) readComment(lines []string) {
	var about []string
	for _, l := range lines {
		key, val, ok := strings.Cut(l, ":")
		val = strings.TrimSpace(val)
		switch {
		case ok && key == "Scene":
			sc.Title = val
		case ok && key == "Topic":
			sc.Topic = val
		case ok && key == "Icon":
			sc.Icon = val
		case ok && key == "Camera":
			sc.readCamera(val)
		case l != "":
			about = append(about, l)
		}
	}
	if len(about) > 0 {
		sc.Blurb = strings.TrimSuffix(about[0], ".")
		sc.About = strings.Join(about, " ")
	}
}

// readCamera reads "ROOM X Y", "ROOM TYPE" for the first structure of that type, or "ROOM"
// alone for its centre.
func (sc *Scene) readCamera(val string) {
	f := strings.Fields(val)
	if len(f) == 0 {
		return
	}
	sc.Room, sc.X, sc.Y = strings.ToUpper(f[0]), 25, 25
	if len(f) == 2 {
		sc.Target = strings.ToLower(f[1])
	}
	if len(f) == 3 {
		x, errX := strconv.Atoi(f[1])
		y, errY := strconv.Atoi(f[2])
		if errX == nil && errY == nil {
			sc.X, sc.Y = x, y
		}
	}
}

// BuildScene runs scene fn of a scenario file on runner, building its world, and returns the
// bots it attached.
func BuildScene(runner *LocalRunner, path string, src []byte, fn string, bots map[string]ScenarioBot, log io.Writer) ([]SceneBot, error) {
	if !strings.HasPrefix(fn, "scene_") {
		return nil, fmt.Errorf("%s: %s is not a scene", path, fn)
	}
	return runScenarioFunc(runner, path, src, fn, bots, log)
}

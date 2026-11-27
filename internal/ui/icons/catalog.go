package icons

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"
)

//go:embed events/event_icons.json
var eventIconsJSON []byte

//go:embed entities/entity_icons.json
var entityIconsJSON []byte

// Spec holds a cached vector path and its manifest color.
type Spec struct {
	Path  *paint.Path
	Color geom.Color
}

var (
	eventIconMap  = loadIconManifest(eventIconsJSON)
	entityIconMap = loadIconManifest(entityIconsJSON)
)

func parseHexColor(s string, fallback geom.Color) geom.Color {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return fallback
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return fallback
	}
	return geom.Hex(uint32(v))
}

// Entity looks up an entity or creep-role icon.
func Entity(key string) (Spec, bool) { s, ok := entityIconMap[key]; return s, ok }

// Event looks up an event feed icon by kind.
func Event(key string) (Spec, bool) { s, ok := eventIconMap[key]; return s, ok }

func loadIconManifest(raw []byte) map[string]Spec {
	var manifest struct {
		Icons map[string]struct {
			Color string `json:"color"`
			Path  string `json:"path"`
		} `json:"icons"`
	}
	out := make(map[string]Spec)
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return out
	}
	for k, v := range manifest.Icons {
		if p, err := paint.ParseSVGPath(v.Path); err == nil && p != nil {
			out[k] = Spec{
				Path:  p,
				Color: parseHexColor(v.Color, geom.Hex(0x8b9bb4)),
			}
		}
	}
	return out
}

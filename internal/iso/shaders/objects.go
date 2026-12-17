package shaders

import (
	"fmt"
	"io/fs"

	"github.com/bankai-tensei/gowaku/paint"
)

// ObjectKinds is the number of object models, numbered from 1 (iso objectModels).
const ObjectKinds = 24

const (
	// CreepKind is the creep's model, whose look is picked by its role (the shader's flags).
	CreepKind = 9
	// CreepRoles is the number of creep roles, numbered from 0 (iso creepRoleFlag).
	CreepRoles = 12
)

// ObjectShaders is the number of object shaders: one a model, and the creep's one a role.
const ObjectShaders = ObjectKinds - 1 + CreepRoles

// objects holds one raymarched SDF shader per model, indexed by kind, and creeps one per creep
// role; nil where the platform has none. Each is objects.hlsl compiled with its kind (and role)
// fixed: a driver compiles the whole file as one shader so slowly that a first start with an empty
// shader cache stopped answering the desktop, and the creep model with every role took 0.85 s.
var (
	objects [ObjectKinds + 1]*paint.Shader
	creeps  [CreepRoles]*paint.Shader
)

// Objects is the shader for an object model kind with the given flags, or nil. Flags pick the
// creep's role; other kinds read them at draw time.
func Objects(kind, flags float32) *paint.Shader {
	k := int(kind + 0.5)
	if k < 1 || k > ObjectKinds {
		return nil
	}
	if k == CreepKind {
		return creeps[min(max(int(flags+0.5), 0), CreepRoles-1)]
	}
	return objects[k]
}

// ObjectShader is the kind and flags that draw object shader i, for i from 0 to ObjectShaders-1.
func ObjectShader(i int) (kind, flags float32) {
	if i < CreepKind-1 {
		return float32(i + 1), 0
	}
	if i < CreepKind-1+CreepRoles {
		return CreepKind, float32(i - (CreepKind - 1))
	}
	return float32(i - CreepRoles + 2), 0
}

// ObjectShaderName names the model object shader i draws, for the loading notice.
func ObjectShaderName(i int) string {
	kind, flags := ObjectShader(i)
	if kind == CreepKind {
		return creepRoleNames[int(flags)] + " creep"
	}
	return kindNames[int(kind)]
}

var (
	kindNames = [ObjectKinds + 1]string{
		1: "Spawn", 2: "Controller", 3: "Source", 4: "Mineral", 5: "Extension", 6: "Tower", 7: "Storage",
		8: "Container", 10: "Dropped resource", 11: "Wall", 12: "Tombstone", 13: "Extractor", 14: "Link",
		15: "Terminal", 16: "Ruined tower", 17: "Invader core", 18: "Lab", 19: "Factory", 20: "Deposit",
		21: "Power bank", 22: "Power spawn", 23: "Observer", 24: "Power creep",
	}
	creepRoleNames = [CreepRoles]string{
		"Harvester", "Hauler", "Builder", "Upgrader", "Scout", "Defender", "Dismantler", "Healer",
		"Skirmisher", "Claimer", "Mineral harvester", "Pioneer",
	}
)

// loadObjects makes the shaders from files named objects_kNN.<ext> and, for the creep,
// objects_k09_rNN.<ext>, set by code from the file.
func loadObjects(fsys fs.FS, ext string, shader func(name string, code []byte) paint.Shader) {
	load := func(name string) *paint.Shader {
		code, err := fs.ReadFile(fsys, name+"."+ext)
		if err != nil {
			panic(err) // embedded at build time
		}
		return paint.NewShader(shader("screeps_"+name, code))
	}
	for k := 1; k <= ObjectKinds; k++ {
		if k != CreepKind {
			objects[k] = load(fmt.Sprintf("objects_k%02d", k))
		}
	}
	for r := range CreepRoles {
		creeps[r] = load(fmt.Sprintf("objects_k%02d_r%02d", CreepKind, r))
	}
}

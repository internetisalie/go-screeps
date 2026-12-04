package shaders

import (
	"fmt"
	"io/fs"

	"github.com/bankai-tensei/gowaku/paint"
)

// ObjectKinds is the number of object models, numbered from 1 (iso sdfModels).
const ObjectKinds = 17

// objects holds one raymarched SDF shader per model, indexed by kind; nil where the platform has
// none. Each is objects.hlsl compiled with its kind fixed: a driver compiles the whole file as one
// shader so slowly that a first start with an empty shader cache stopped answering the desktop.
var objects [ObjectKinds + 1]*paint.Shader

// Objects is the shader for an object model kind, or nil.
func Objects(kind float32) *paint.Shader {
	k := int(kind + 0.5)
	if k < 1 || k > ObjectKinds {
		return nil
	}
	return objects[k]
}

// loadObjects makes the shaders from files named objects_kNN.<ext>, set by code from the file.
func loadObjects(fsys fs.FS, ext string, shader func(name string, code []byte) paint.Shader) {
	for k := 1; k <= ObjectKinds; k++ {
		code, err := fs.ReadFile(fsys, fmt.Sprintf("objects_k%02d.%s", k, ext))
		if err != nil {
			panic(err) // embedded at build time
		}
		objects[k] = paint.NewShader(shader(fmt.Sprintf("screeps_objects_k%02d", k), code))
	}
}

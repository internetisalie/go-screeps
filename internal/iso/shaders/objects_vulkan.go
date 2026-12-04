//go:build linux

package shaders

import (
	"embed"

	"github.com/bankai-tensei/gowaku/paint"
)

//go:embed objects_k*.spv
var objectsSPIRV embed.FS

func init() {
	loadObjects(objectsSPIRV, "spv", func(name string, code []byte) paint.Shader {
		return paint.Shader{Name: name, SPIRV: code}
	})
}

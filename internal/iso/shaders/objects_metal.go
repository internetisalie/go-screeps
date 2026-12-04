//go:build darwin

package shaders

import (
	"embed"

	"github.com/bankai-tensei/gowaku/paint"
)

//go:embed objects_k*.metal
var objectsMSL embed.FS

func init() {
	loadObjects(objectsMSL, "metal", func(name string, code []byte) paint.Shader {
		return paint.Shader{Name: name, MSL: code}
	})
}

package ui

import (
	"os"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"

	"go-screeps/internal/iso"
	"go-screeps/internal/iso/shaders"
)

// testFonts are the fonts every test sets text in: the Go fonts, so that tests pass and lay out
// alike on a machine with no fonts installed.
var testFonts = [][]byte{goregular.TTF, gomedium.TTF, gobold.TTF, gomono.TTF}

// Tests draw no frames through a driver, so the World page would wait on its object models for
// ever; they start with the models drawn. TestLoadingNotice resets that for itself.
func TestMain(m *testing.M) {
	iso.SetModelsWarmed(shaders.ObjectShaders)
	os.Exit(m.Run())
}

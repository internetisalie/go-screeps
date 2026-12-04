package ui

import (
	"os"
	"testing"

	"go-screeps/internal/iso"
	"go-screeps/internal/iso/shaders"
)

// Tests draw no frames through a driver, so the World page would wait on its object models for
// ever; they start with the models drawn. TestLoadingNotice resets that for itself.
func TestMain(m *testing.M) {
	iso.SetModelsWarmed(shaders.ObjectShaders)
	os.Exit(m.Run())
}

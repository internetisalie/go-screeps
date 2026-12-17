package widgets

import (
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

// testFonts are the fonts every test sets text in: the Go fonts, so that tests pass and lay out
// alike on a machine with no fonts installed.
var testFonts = [][]byte{goregular.TTF, gomedium.TTF, gobold.TTF, gomono.TTF}

package icons

import (
	"encoding/xml"
	"io/fs"
	"math"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"
)

// TestLoadEveryGraphic loads every embedded .svg file through the loader and
// checks that each one became a non-empty path in its set.
func TestLoadEveryGraphic(t *testing.T) {
	sets := map[string]map[string]bool{}
	for dir, names := range map[string][]string{"events": EventKinds(), "entities": EntityKeys(), "glyphs": GlyphNames()} {
		sets[dir] = map[string]bool{}
		for _, n := range names {
			sets[dir][n] = true
		}
	}
	count := 0
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		count++
		dir, base := path.Split(name)
		dir = strings.TrimSuffix(dir, "/")
		key := strings.TrimSuffix(base, ".svg")
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		p, err := parseIcon(raw)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return nil
		}
		if p.Empty() || p.Bounds().W <= 0 || p.Bounds().H <= 0 {
			t.Errorf("%s: empty drawing", name)
		}
		if !sets[dir][key] {
			t.Errorf("%s: not in the %s set", name, dir)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	total := len(sets["events"]) + len(sets["entities"]) + len(sets["glyphs"])
	if count != total || count == 0 {
		t.Fatalf("embedded %d files, loaded %d graphics", count, total)
	}
	for _, k := range EventKinds() {
		if p, ok := Event(k); !ok || p == nil {
			t.Errorf("Event(%q) missing", k)
		}
	}
	for _, k := range EntityKeys() {
		if p, ok := Entity(k); !ok || p == nil {
			t.Errorf("Entity(%q) missing", k)
		}
	}
	for _, k := range GlyphNames() {
		if Glyph(k) != Glyph(k) {
			t.Errorf("Glyph(%q) returns a new path per call; widgets key their atlas on it", k)
		}
	}
}

func TestGlyphUnknownPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Glyph of an unknown name did not panic")
		}
	}()
	Glyph("no-such-glyph")
}

func TestLoaderRejects(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`
	good := head + `<path d="M1 1 L2 2 Z" fill="currentColor"/></svg>`
	if _, err := load(fstest.MapFS{"x/a.svg": {Data: []byte(good)}}, "x"); err != nil {
		t.Fatalf("good file: %v", err)
	}
	for name, src := range map[string]string{
		"hex colour":              head + `<path d="M1 1 L2 2 Z" stroke="#38bdf8"/></svg>`,
		"named colour":            head + `<path d="M1 1 L2 2 Z" fill="red"/></svg>`,
		"style attribute":         head + `<path d="M1 1 L2 2 Z" style="fill:red"/></svg>`,
		"transform":               head + `<path d="M1 1 L2 2 Z" transform="scale(2)"/></svg>`,
		"group":                   head + `<g><path d="M1 1 L2 2 Z"/></g></svg>`,
		"circle":                  head + `<path d="M1 1 L2 2 Z"/><circle cx="1" cy="1" r="1"/></svg>`,
		"two paths":               head + `<path d="M1 1 L2 2 Z"/><path d="M3 3 L4 4 Z"/></svg>`,
		"no path":                 head + `</svg>`,
		"empty d":                 head + `<path d=""/></svg>`,
		"bad d":                   head + `<path d="M1 1 X 2"/></svg>`,
		"viewBox":                 `<svg viewBox="0 0 16 16"><path d="M1 1 L2 2 Z"/></svg>`,
		"root colour":             `<svg viewBox="0 0 24 24" fill="red"><path d="M1 1 L2 2 Z"/></svg>`,
		"not svg":                 `<g><path d="M1 1 L2 2 Z"/></g>`,
		"malformed":               head + `<path d="M1 1 L2 2 Z"></svg>`,
		"fill and stroke":         head + `<path d="M1 1 L2 2 Z" fill="currentColor" stroke="currentColor"/></svg>`,
		"default fill and stroke": head + `<path d="M1 1 L2 2 Z" stroke="currentColor"/></svg>`,
		"neither":                 head + `<path d="M1 1 L2 2 Z" fill="none"/></svg>`,
		"bad width":               head + `<path d="M1 1 L2 2" fill="none" stroke="currentColor" stroke-width="0"/></svg>`,
		"bad cap":                 head + `<path d="M1 1 L2 2" fill="none" stroke="currentColor" stroke-linecap="pointy"/></svg>`,
		"bad join":                head + `<path d="M1 1 L2 2" fill="none" stroke="currentColor" stroke-linejoin="pointy"/></svg>`,
	} {
		if _, err := load(fstest.MapFS{"x/a.svg": {Data: []byte(src)}}, "x"); err == nil {
			t.Errorf("%s: loaded without error", name)
		}
	}
	if _, err := load(fstest.MapFS{}, "x"); err == nil {
		t.Error("empty directory: loaded without error")
	}
}

// A stroked path loads as the outline of its stroke, with the file's width
// and caps, not as the bare path filled.
func TestStrokedPathLoadsAsItsOutline(t *testing.T) {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`
	for _, c := range []struct {
		attrs string
		want  geom.Rect
	}{
		{`stroke-width="2"`, geom.Rect{X: 4, Y: 11, W: 16, H: 2}},
		{`stroke-width="2" stroke-linecap="round"`, geom.Rect{X: 3, Y: 11, W: 18, H: 2}},
		{`stroke-linecap="square"`, geom.Rect{X: 3.5, Y: 11.5, W: 17, H: 1}}, // default width 1
	} {
		p, err := parseIcon([]byte(head + `<path d="M4 12 L20 12" fill="none" stroke="currentColor" ` + c.attrs + `/></svg>`))
		if err != nil {
			t.Fatalf("%s: %v", c.attrs, err)
		}
		b := p.Bounds()
		if math.Abs(float64(b.X-c.want.X)) > 0.05 || math.Abs(float64(b.Y-c.want.Y)) > 0.05 || math.Abs(float64(b.W-c.want.W)) > 0.05 || math.Abs(float64(b.H-c.want.H)) > 0.05 {
			t.Errorf("%s: bounds %+v, want %+v", c.attrs, b, c.want)
		}
	}
}

// Every stroked file in the catalog is drawn as its stroke: the loaded path
// is never the file's bare d, which a fill would turn into a blob.
func TestCatalogStrokesStrokedFiles(t *testing.T) {
	stroked := 0
	for dir, m := range map[string]map[string]*paint.Path{"events": events, "entities": entities, "glyphs": glyphs} {
		names, _ := fs.Glob(files, path.Join(dir, "*.svg"))
		for _, name := range names {
			raw, _ := fs.ReadFile(files, name)
			if !strings.Contains(string(raw), `stroke="currentColor"`) {
				continue
			}
			stroked++
			dec := xml.NewDecoder(strings.NewReader(string(raw)))
			var d string
			for tok, err := dec.Token(); err == nil; tok, err = dec.Token() {
				if e, ok := tok.(xml.StartElement); ok && e.Name.Local == "path" {
					d = attr(e, "d")
				}
			}
			bare, err := paint.ParseSVGPath(d)
			if err != nil {
				t.Fatal(err)
			}
			if m[strings.TrimSuffix(path.Base(name), ".svg")].Equal(bare) {
				t.Errorf("%s is stroked but loaded as its bare path, to be filled", name)
			}
		}
	}
	if stroked == 0 {
		t.Fatal("found no stroked files; the check checks nothing")
	}
}

// Package icons holds every vector graphic the viewer draws, one SVG file per
// graphic, and parses them once into paint paths to fill.
//
// The files live in four sets, one directory each: events (event feed kinds),
// entities (room object types and creep roles), resources (deposit resources,
// commodities, and one bar for every compressed mineral) and glyphs (toolbar,
// dashboard and control icons). A file is named after its key. Each holds one <path> on a
// 24-unit grid and no colour of its own: fill and stroke are "none" or
// "currentColor", and the viewer chooses the colour from its style roles.
//
// A path is either filled or stroked, not both. A stroked path (fill="none"
// stroke="currentColor", with stroke-width, stroke-linecap and
// stroke-linejoin as in SVG) is turned into the outline of its stroke when it
// loads, so every icon is drawn the same way, as a fill.
//
// A file that breaks those rules stops the program when the package loads,
// rather than drawing an empty square.
package icons

import (
	"bytes"
	"embed"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/bankai-tensei/gowaku/paint"
)

//go:embed events/*.svg entities/*.svg resources/*.svg glyphs/*.svg
var files embed.FS

var (
	events    = mustLoad(files, "events")
	entities  = mustLoad(files, "entities")
	resources = mustLoad(files, "resources")
	glyphs    = mustLoad(files, "glyphs")
)

// Event looks up the icon of an event feed kind.
func Event(kind string) (*paint.Path, bool) { p, ok := events[kind]; return p, ok }

// Entity looks up the icon of a room object type or creep role. Keys are case
// sensitive, as in constructedWall.
func Entity(key string) (*paint.Path, bool) { p, ok := entities[key]; return p, ok }

// Resource looks up the icon of a resource key: a deposit resource or commodity by its
// RESOURCE_* name, or "bar" for every compressed mineral.
func Resource(key string) (*paint.Path, bool) { p, ok := resources[key]; return p, ok }

// Glyph returns a named glyph. Glyph names are fixed in code, so an unknown
// name is a programming error and panics.
func Glyph(name string) *paint.Path {
	p, ok := glyphs[name]
	if !ok {
		panic(fmt.Sprintf("icons: no glyph %q in glyphs/", name))
	}
	return p
}

// EventKinds, EntityKeys, ResourceKeys and GlyphNames list the keys of each set, sorted.
func EventKinds() []string   { return keys(events) }
func EntityKeys() []string   { return keys(entities) }
func ResourceKeys() []string { return keys(resources) }
func GlyphNames() []string   { return keys(glyphs) }

func keys(m map[string]*paint.Path) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func mustLoad(fsys fs.FS, dir string) map[string]*paint.Path {
	m, err := load(fsys, dir)
	if err != nil {
		panic(err)
	}
	return m
}

// load parses every .svg file in dir, keyed by file name without extension.
func load(fsys fs.FS, dir string) (map[string]*paint.Path, error) {
	names, err := fs.Glob(fsys, path.Join(dir, "*.svg"))
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("icons: no .svg files in %s", dir)
	}
	out := make(map[string]*paint.Path, len(names))
	for _, name := range names {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		p, err := parseIcon(raw)
		if err != nil {
			return nil, fmt.Errorf("icons: %s: %w", name, err)
		}
		out[strings.TrimSuffix(path.Base(name), ".svg")] = p
	}
	return out, nil
}

// parseIcon reads an icon file: an <svg> root with a 0 0 24 24 viewBox and a
// single <path> child. Anything the loader would not draw is an error.
func parseIcon(raw []byte) (*paint.Path, error) {
	s := iconScan{dec: xml.NewDecoder(bytes.NewReader(raw))}
	if err := s.scan(); err != nil {
		return nil, err
	}
	if s.paths != 1 {
		return nil, fmt.Errorf("%d <path> elements, want 1", s.paths)
	}
	if strings.TrimSpace(s.d) == "" {
		return nil, errors.New("<path> has no d")
	}
	p, err := paint.ParseSVGPath(s.d)
	if err != nil {
		return nil, err
	}
	if p.Empty() {
		return nil, errors.New("<path> d draws nothing")
	}
	return paintOf(p, s.pathAttrs)
}

// iconScan walks the elements of an icon file, checking each one and keeping
// the d and attributes of the last <path> it met and how many there were.
type iconScan struct {
	dec       *xml.Decoder
	depth     int
	paths     int
	d         string
	pathAttrs []xml.Attr
}

// scan reads the file to its end, stopping at the first element or attribute
// the loader would not draw.
func (s *iconScan) scan() error {
	for {
		tok, err := s.dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if err := s.start(t); err != nil {
				return err
			}
		case xml.EndElement:
			s.depth--
		}
	}
}

// start checks an opening element: the <svg> root, its <path>, or a <title>
// or <desc>, which it skips.
func (s *iconScan) start(t xml.StartElement) error {
	s.depth++
	switch {
	case s.depth == 1 && t.Name.Local == "svg":
		return checkSVGRoot(t)
	case s.depth == 2 && t.Name.Local == "path":
		s.paths++
		s.d = attr(t, "d")
		s.pathAttrs = t.Attr
		for _, a := range t.Attr {
			if err := checkAttr(a); err != nil {
				return err
			}
		}
		return nil
	case s.depth == 2 && (t.Name.Local == "title" || t.Name.Local == "desc"):
		if err := s.dec.Skip(); err != nil {
			return err
		}
		s.depth--
		return nil
	default:
		return fmt.Errorf("unsupported element <%s>: an icon is one <path> in an <svg>", t.Name.Local)
	}
}

// checkSVGRoot rejects an <svg> root without the 24-unit viewBox, or with an
// attribute other than xmlns, width, height and viewBox.
func checkSVGRoot(t xml.StartElement) error {
	if vb := attr(t, "viewBox"); vb != "0 0 24 24" {
		return fmt.Errorf("viewBox %q, want \"0 0 24 24\"", vb)
	}
	for _, a := range t.Attr {
		switch a.Name.Local {
		case "xmlns", "width", "height", "viewBox":
		default:
			return fmt.Errorf("unsupported <svg> attribute %s", a.Name.Local)
		}
	}
	return nil
}

// paintOf applies the path's fill or stroke: a filled path is returned as it
// is, a stroked one as the outline of its stroke. A missing fill is
// currentColor and a missing stroke none, as in SVG.
func paintOf(p *paint.Path, attrs []xml.Attr) (*paint.Path, error) {
	filled, stroked := attrOr(attrs, "fill", "currentColor") != "none", attrOr(attrs, "stroke", "none") != "none"
	switch {
	case filled && stroked:
		return nil, errors.New("<path> is both filled and stroked: an icon is one or the other")
	case filled:
		return p, nil
	case !stroked:
		return nil, errors.New("<path> has fill and stroke none: it draws nothing")
	}
	st, err := strokeStyleOf(attrs)
	if err != nil {
		return nil, err
	}
	return p.Stroke(st), nil
}

// strokeStyleOf reads a stroked path's stroke-width, stroke-linecap and
// stroke-linejoin, defaulting to 1, butt and miter as in SVG.
func strokeStyleOf(attrs []xml.Attr) (paint.StrokeStyle, error) {
	st := paint.StrokeStyle{Width: 1}
	if w := attrOr(attrs, "stroke-width", ""); w != "" {
		v, err := strconv.ParseFloat(w, 32)
		if err != nil || v <= 0 {
			return st, fmt.Errorf("stroke-width=%q: want a positive number", w)
		}
		st.Width = float32(v)
	}
	switch c := attrOr(attrs, "stroke-linecap", "butt"); c {
	case "butt":
	case "round":
		st.Cap = paint.CapRound
	case "square":
		st.Cap = paint.CapSquare
	default:
		return st, fmt.Errorf("stroke-linecap=%q: want butt, round or square", c)
	}
	switch j := attrOr(attrs, "stroke-linejoin", "miter"); j {
	case "miter":
	case "round":
		st.Join = paint.JoinRound
	case "bevel":
		st.Join = paint.JoinBevel
	default:
		return st, fmt.Errorf("stroke-linejoin=%q: want miter, round or bevel", j)
	}
	return st, nil
}

// attrOr is the value of the first attribute called name, or def if there is
// none.
func attrOr(attrs []xml.Attr, name, def string) string {
	for _, a := range attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return def
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// checkAttr rejects path attributes that would change the drawing but that the
// loader ignores: colour, opacity, transforms and styles. Colour comes from the
// viewer's style roles.
func checkAttr(a xml.Attr) error {
	switch a.Name.Local {
	case "d", "stroke-width", "stroke-linecap", "stroke-linejoin":
		return nil
	case "fill", "stroke":
		if a.Value == "none" || a.Value == "currentColor" {
			return nil
		}
		return fmt.Errorf("%s=%q: use none or currentColor; colours belong to the viewer's style roles", a.Name.Local, a.Value)
	default:
		return fmt.Errorf("unsupported <path> attribute %s", a.Name.Local)
	}
}

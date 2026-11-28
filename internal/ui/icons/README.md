# Viewer vector graphics

Every fixed vector graphic the viewer draws is one `.svg` file in this directory,
embedded once and parsed by `catalog.go` into a `*paint.Path`.

| Directory   | Lookup                | Keys                                                        | Drawn as |
|-------------|-----------------------|-------------------------------------------------------------|----------|
| `events/`   | `icons.Event(kind)`   | `WorldEvent.Kind`                                           | stroked, width 2.1 |
| `entities/` | `icons.Entity(key)`   | room object type or creep role, case sensitive (`constructedWall`) | stroked, width 2.1 |
| `glyphs/`   | `icons.Glyph(name)`   | fixed names used in `internal/ui`                           | filled, or stroked where a widget strokes it |

`spawn` is in both `events/` and `entities/` with different geometry; the sets are
separate lookups.

## File rules

The loader enforces these, and the package panics on load if a file breaks them, so
`go test ./internal/ui/...` fails rather than an icon drawing blank:

- Root `<svg>` with `viewBox="0 0 24 24"`; only `xmlns`, `width`, `height`, `viewBox`.
- Exactly one `<path>` (optionally `<title>`/`<desc>`). Its `d` may use any SVG 1.1
  path command.
- No colour in the file: `fill` and `stroke` are `none` or `currentColor`. Event and
  entity colours are style roles in `internal/ui/viewer_style.go` (`Icon.Event`,
  `Icon.Entity`); glyph colours come from the widget that draws them.
- `stroke-width`, `stroke-linecap` and `stroke-linejoin` are allowed so the file
  previews like the viewer draws it, but the viewer does not read them.

To add a graphic, drop `<key>.svg` into the right directory; for an event or entity
icon also add its colour role. `TestIconColorRoles` and `TestGlyphNamesExist` in
`internal/ui` check both directions.

## Creep roles

Creep entities pick a role icon by substring of the creep name (see
`creepIconNames` in `internal/ui/icon_widgets.go`) and fall back to `creep`.

# Viewer vector graphics

Every fixed vector graphic the viewer draws is one `.svg` file in this directory,
embedded once and parsed by `catalog.go` into a `*paint.Path` to fill. Every icon
is drawn as a fill: a stroked file is turned into the outline of its stroke when it
loads, so a widget never strokes an icon itself.

| Directory   | Lookup                | Keys                                                        | Drawn as |
|-------------|-----------------------|-------------------------------------------------------------|----------|
| `events/`   | `icons.Event(kind)`   | `WorldEvent.Kind`                                           | stroke files, width 2.1 |
| `entities/` | `icons.Entity(key)`   | room object type or creep role, case sensitive (`constructedWall`) | stroke files, width 2.1 |
| `resources/` | `icons.Resource(key)` | deposit resource or commodity (`silicon`, `wire`), `bar` for every compressed mineral | stroke files, width 2 |
| `glyphs/`   | `icons.Glyph(name)`   | fixed names used in `internal/ui`                           | mostly fill files; `beams`, `blueprint`, `borders`, `fullscreen`, `grid`, `hpbars`, `reach`, `route`, `speech`, `towerdps`, `visuals` are stroked at 2.1 and `camera`, `jump`, `market`, `shipments` and `wallet` at 2 |

`spawn` is in both `events/` and `entities/` with different geometry; the sets are
separate lookups.

## File rules

The loader enforces these, and the package panics on load if a file breaks them, so
`go test ./internal/ui/...` fails rather than an icon drawing blank:

- Root `<svg>` with `viewBox="0 0 24 24"`; only `xmlns`, `width`, `height`, `viewBox`.
- Exactly one `<path>` (optionally `<title>`/`<desc>`). Its `d` may use any SVG 1.1
  path command.
- No colour in the file: `fill` and `stroke` are `none` or `currentColor`. Event and
  entity colours are style roles in `internal/ui/style/style.go` (`Icon.Event`,
  `Icon.Entity`); glyph colours come from the widget that draws them.
- A path is filled or stroked, not both: `fill="currentColor"` (or no `fill`) with no
  `stroke`, or `fill="none" stroke="currentColor"`. A stroked path's `stroke-width`
  (default 1), `stroke-linecap` and `stroke-linejoin` are read as in SVG, so the file
  previews as the viewer draws it.

To add a graphic, drop `<key>.svg` into the right directory; for an event or entity
icon also add its colour role. `TestIconColorRoles` and `TestGlyphNamesExist` in
`internal/ui` check both directions.

## Creep roles

Creep entities pick a role icon by substring of the creep name (see
`creepIconNames` in `internal/ui/icon_widgets.go`) and fall back to `creep`.

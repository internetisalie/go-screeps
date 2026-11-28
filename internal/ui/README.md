# Styling viewer components

Use Gowaku's active theme for typography, layout spacing, and standard controls. The viewer extends it in `viewerTheme()` for domain-specific styling:

- Use `styleOf(th)` for surfaces, text, status, gauges, minimap and emblem colors. Choose by meaning: colony energy and source energy share `Gauge.Energy`; warning text uses `Status.Warning`.
- Use `pill` or `segment` to resolve interactive states, including selected text and borders. Toolbar and inspector controls share the same selected style.
- Use the control and gauge metrics for repeated dimensions; panel widths and map geometry belong to their layouts. For body-part chips, use the body palette and chip metrics.
- Resolve styles when building a widget and pass them into custom painters. Treat palettes as read-only. To preview a variant, copy `*defaultViewerStyle`, change the desired roles, and register the copy with `theme.WithExtension`.
- Vector icons are one `.svg` per graphic under `icons/` (see `icons/README.md`); the files hold geometry only, and event and entity icon colours are the `Icon.Event` and `Icon.Entity` roles. `TestViewerColorBoundary` flags direct color construction in widget source files and painters; run it with `go test ./internal/ui`.

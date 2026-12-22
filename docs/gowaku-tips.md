# Gowaku tips

How the viewer (`internal/ui`) uses gowaku, and the traps found along the way. It is for anyone
adding or changing viewer UI. It does not teach gowaku: start with gowaku's own guide, then come back
here for what this project does on top of it. What each page shows is in [ui.md](ui.md).

## Where gowaku's own documentation is

The module is at `$(go list -m -f '{{.Dir}}' github.com/bankai-tensei/gowaku)`.
It is our fork, [internetisalie/gowaku](https://github.com/internetisalie/gowaku), which keeps the original
module path: `go.mod` takes it through a `replace`.

| Need | Read |
|---|---|
| Widgets, state, layout | `docs/guide/en/concepts.md`, `layout.md`, `recipes.md` |
| A widget's options | `docs/catalog/en/`, and the widget's source in `widgets/` |
| Why something behaves as it does | `docs/ADR/` (about 160 records; grep for the widget's name) |
| Tests and previews | `docs/guide/en/testing-and-preview.md`, `gowakutest/gowakutest.go` |
| Theme, text input, windows | `theme.md`, `text-and-ime.md`, `windows-and-os.md` |

The source is the final word: doc comments are thorough, and the `_test.go` files show intended use.

## State and updates from other goroutines

- Widgets that hold state are `core.StatefulBase` with a `core.StateBase` state. Change state only
  inside `SetState`, on the UI goroutine.
- **Work on another goroutine posts back.** Take `post := s.Poster()` in `InitState` and call
  `post(func() { ... })` from the goroutine. Stop the goroutine in `Dispose`, and check in the posted
  function that the state is still current: a post can arrive after the dialog closed. The Remote Server
  dialog's health ticker (`remote_dialog.go`, `InitState`) is the pattern.
- **Updates that arrive faster than frames** go through `refreshScheduler` (`refresh_scheduler.go`):
  `gowaku.Post` with a leading and a trailing edge, at most one per 16 ms or the configured interval, so
  a fast simulation never queues frames and the newest snapshot is never dropped.
- **A custom painter repaints without rebuilding.** `control.CustomPaint{Painter: p, Repaint: &signal}`
  repaints when `signal.Notify()` is called. The world view calls it for hover and camera moves;
  rebuild (`SetState`) only when widgets change.

## Dialogs and focus

- `overlay.ShowDialog(ctx, func(dismiss func()) core.Widget { ... })` opens a modal and returns
  `dismiss`. Build it with `overlay.Dialog{Title, Message, Content, Actions, Width}` (width 280–560), or
  `widgets.WideDialog` for a wider one that draws its own header. A dialog may stay open after its
  main action to show progress (Remote Server's Connect does).
- **Put focus on the safe button.** Set `Autofocus` on a `control.Button`, as the remove-bot confirmation
  (`bot_dialogs.go`) does so that Enter or Space cancels. A `widgets.WideButton` has none: wrap it in
  `widgets.FocusFirst`, which requests focus for the first focusable render object on its first
  layout; a dialog lets that stand over its own (ADR 0126).
- **Long content in a dialog** goes in `basic.Flexible{Child: basic.Scroll{Fit: true, ...}}`. A dialog is a
  Column, so without the `Flexible` the content runs past the window and takes the buttons with it.
- Field submit: `field.Input{OnSubmit}` runs on Enter. Make every field in a dialog submit, and have
  submit check the form is complete, as `remoteDialogState.submit` does.

## Layout traps

- **`TextStyle.LineHeight` is a multiplier, not pixels.** A field whose height you compute is
  `Size * LineHeight` tall in text, plus padding. `passwordField` (`remote_dialog.go`) pads its
  `field.Input` to `theme.ControlHeight` that way.
- **A button inside a field**: `basic.Stack` with the field and a `basic.Positioned{Right, Top,
  AnchorRight: true}` child, and right padding on the field so text does not run under it (the password
  eye).
- **Columns that may not fit**: wrap them in `basic.Scroll`. The Profiler's stats column overflowed at
  700–800 px wide until it did. Toolbars of pills: `basic.Wrap`, so they take a second line.
- **Every page must fit every window size.** `TestViewerPagesFitEverySize` (`layout_fit_test.go`)
  opens each page of a local simulation at `viewerMinSize` (1024×700, the window's `MinSize`),
  1280×800 and 1600×1000, with the Go fonts so layout is the same on every machine, and fails on any
  `gowakutest.WarnOverflow`. A widget that may get no height at all (the World page's event feed in
  a short window) sits in a `basic.ClipRect`.
- **Follow a growing log**: `basic.Scroll{StickToEnd: true, Controller: &c, OnScroll: ...}` keeps the
  end in view until the user scrolls up (`workbench_logs.go`, ADR 0139).
- Side-by-side panes with a draggable divider: `control.SplitPane` (`workbench_memory.go`).

## Look: theme, colour, icons

- Read colours and metrics from `styleOf(th)` (`viewer_style.go`, `style/style.go`) and text styles from
  `th.Text`. **No colour literals outside the style files**: `TestViewerColorBoundary` fails the build
  for any `geom` colour constructed elsewhere.
- Icons are SVGs in `internal/ui/icons/{glyphs,entities,events}`, one path on a 24-unit grid with
  `currentColor` or `none`, loaded with `icons.Glyph(name)`. The colour comes from the style at the
  call site; package `icons` rejects files that carry their own.
- Toolbar buttons that show a page or open a dialog are icon-only, with the name in a tooltip:
  `widgets.IconButton(label, tip, icon, active, press)`, grouped with `toolGroups`. Buttons that do
  something keep their label: `commandButton`. A nil `press` disables a button.
- New UI starts from a mockup; build the one picked.

## Windows

- `gowaku.WindowOf(ctx)` panics when there is no window, which is the case under `gowakutest`. Use
  `windowOf(ctx)` (`app.go`), which returns nil there.
- Gowaku does not expose the native window handle to widgets (`WindowHandle` has no accessor in
  v0.3.0).

## Custom drawing and shaders

- `control.CustomPaint` with a `Painter` whose `Paint(cv *paint.Canvas, sz geom.Size)` draws: the
  minimap (`minimap.go`) with paths, the world view (`internal/iso/renderer.go`) with shaders.
- A shader is a `paint.Shader` with a source per backend: `SPIRV` on Linux and Windows, `MSL` on macOS
  (`internal/iso/shaders/*_vulkan.go` and `*_metal.go`, chosen by build tag), drawn with `cv.DrawShader(rect, paint.ShaderCall{...})`.
  Change both sources together; the Metal side can only be checked on a Mac.
- Drivers compile a shader on first use, on the UI thread, which can stall a frame for over a second
  with an empty cache. `internal/iso/shader_warmup.go` draws new models a few per frame, out of sight,
  before showing them.

## Testing with gowakutest

```go
tt := gowakutest.New(t, widget, gowakutest.Options{Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
tt.Tap("Remote Server")                       // by accessibility label
tt.Settle()                                   // run frames until nothing animates (fake clock)
tt.WaitUntil(func() bool { ... }, 5*time.Second) // real time, for work posted by goroutines
n, ok := tt.Find("Open world")                 // or tt.FindFunc(func(n *gowakutest.Node) bool { ... })
disabled := n.State&semantics.Disabled != 0   // also Focused, Obscured
```

- **`Settle` uses a fake clock; `WaitUntil` waits in real time** and pumps frames as posted work
  arrives. Anything fed by a goroutine (a fake server, the simulation) needs `WaitUntil`; call `Settle`
  after it to let a closing dialog finish. Both fail the test themselves; neither returns a result.
- **A modal hides the nodes behind it.** Close the dialog before asserting on the page under it, or the
  node is simply not found.
- Put `tt.Dump()` (the semantics tree) in failure messages: it shows what was on screen.
- Labels come from what the user sees: a button's `Label` (also when `HideLabel` is set), a field's
  `Label`, text content. Give icon-only buttons a meaningful label.
- Isolate anything the UI writes: `t.Setenv("XDG_CONFIG_HOME", t.TempDir())` for recent-files lists,
  temp paths for saves. A whole viewer can run against a fake Screeps server
  (`internal/screeps/screepstest`), as `remote_dialog_test.go` does.
- `tt.SaveScreenshot(path)` writes a PNG of the test window.

## Seeing the real app

- To show it on the desktop from an agent session, launch it from the Terminal panel; a launch from a
  sandboxed shell runs without a visible window.
- Headless screenshots: run under `Xvfb :147 -screen 0 1280x800x24` with
  `env -u WAYLAND_DISPLAY DISPLAY=:147 GOWAKU_BACKEND=x11 VK_DRIVER_FILES=/usr/share/vulkan/icd.d/lvp_icd.json`
  (lavapipe: GPU drivers cannot present to Xvfb), capture with
  `ffmpeg -draw_mouse 0 -f x11grab -video_size 1280x800 -i :147 -frames:v 1 out.png`, and drive it with
  `xdotool`.
- Pass a copy of `world_state.json` with `-state`, so the real save is not advanced.

## Not tried here

These have gowaku support and ADRs but no use in the viewer yet, so nothing above covers their traps:
text selection across widgets (`field.SelectionArea`, ADR 0089), Markdown (the separate
`gowaku/markdown` module), the read-only `widgets/editor`, measured virtual lists (`collection.List`,
ADR 0078) combined with `StickToEnd`, motion and transitions (`motion.md`), dock layouts, and
localization.

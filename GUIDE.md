# `ntimgui` Developer Guide: Binding & Widget Reference

Because `ntimgui` is an **Immediate-Mode GUI (IMGUI)**, there are **no widget objects to retain**, **no `OnClick` / `OnChange` callbacks to register**, and **no two-way data synchronization glue**.

Your Go struct fields *are* the source of truth. Every frame inside your `Update` (or UI builder) method, you pass pointers to your state directly into `ntimgui` widget calls and branch on their `bool` return values using standard Go `if` statements.

---

## 1. The Three Binding Patterns

Every interactive control in `ntimgui` uses one of three immediate-mode patterns:

### A. Action Trigger (`bool` return)
Push buttons (`Button`, `ButtonSized`) and raw radio buttons (`RadioButton`) return `true` **only on the frame the user activates them** (mouse click-and-release or `Enter`/`Space` when focused):

```go
if ui.Button("Reset Camera") {
    m.cameraYaw = 0
    m.cameraPitch = 0
}
```

### B. Pointer Mutation + Change Notification (`*T` pointer + `bool` return)
Stateful controls (`Checkbox`, `Toggle`, `RadioButtonInt`, `SliderFloat`, `SliderInt`, `TextInput`, `Combo`, `ListBox`, `TabBar`, `ColorEdit`) take a **pointer to your Go variable** (`*bool`, `*int`, `*float64`, `*string`, `*ntimgui.RGBA`).

1. They read the current value from your pointer to render the control.
2. If the user interacts with the control on this frame, `ntimgui` mutates your variable **in place** and returns `true` so you can run side effects (like rebuilding a mesh or logging an event):

```go
// 1. Simple binding (mutates m.wireframe automatically when clicked):
ui.Checkbox("Wireframe", &m.wireframe)

// 2. Binding + side effect when the value changes:
if ui.SliderFloat("FOV", &m.fov, 30.0, 120.0, "%.0f°") {
    m.camera.SetFOV(m.fov) // runs only on frames where m.fov changed
}
```

### C. Conditional Scope (`if ui.Begin...` / `End...`)
Containers (`BeginPanel`, `CollapsingHeader`, `TreeNode`) return `true` when open/expanded. Because your UI is just Go code executing top-to-bottom, hiding or collapsing widgets is a normal `if` block—collapsed widgets aren't even evaluated:

```go
if ui.BeginPanel("Inspector", ntimgui.NewRect(2, 1, 36, 18)) {
    if ui.CollapsingHeader("Transform", true) {
        ui.SliderFloat("Scale", &m.scale, 0.1, 5.0, "%.2fx")
    }
}
ui.EndPanel() // Always call EndPanel() after BeginPanel(), even if collapsed
```

> **Note:** `EndPanel()` is always called unconditionally after `BeginPanel(...)`, whereas `TreePop()` is called **inside** the `if ui.TreeNode(...) { ... ui.TreePop() }` block.

---

## 2. Widget-by-Widget Binding Reference

### Buttons, Checkboxes, Toggles & Radio Buttons

```go
// Push button (3 cells tall by default, or 1 cell tall when Theme.CompactButtons = true)
if ui.Button("Apply Shader") {
    m.compileShader()
}

// Explicit width/height in terminal cells
if ui.ButtonSized("Save", 12, 1) {
    m.save()
}

// Checkbox ([x] / [ ]) bound to *bool
ui.Checkbox("VSync", &m.vsync)

// Pill switch ((─●) / (○─)) bound to *bool
ui.Toggle("Bloom Pass", &m.bloom)

// Integer-bound radio group (mutates m.renderMode to 0, 1, or 2)
ui.BeginHorizontal()
ui.RadioButtonInt("Solid", &m.renderMode, 0)
ui.RadioButtonInt("Wire",  &m.renderMode, 1)
ui.RadioButtonInt("Lit",   &m.renderMode, 2)
ui.EndHorizontal()

// Custom-type radio group using raw RadioButton(label, isActive)
for _, preset := range []string{"Low", "Medium", "Ultra"} {
    if ui.RadioButton(preset, m.qualityPreset == preset) {
        m.qualityPreset = preset
    }
}
```

### Numeric Sliders & Text Input

```go
// Float64 slider with printf format string (drag with mouse or Left/Right arrow keys)
ui.SliderFloat("Exposure", &m.exposure, 0.0, 4.0, "%.2f EV")

// Integer slider
ui.SliderInt("Subdivisions", &m.subdiv, 1, 6)

// Single-line editable text box (width in cells; 0 = fill available width)
if ui.TextInput("Search", &m.filterQuery, 18) {
    m.refreshFilter()
}
```

`SliderFloat`, `SliderInt` and `ColorEdit` drag with sub-cell precision when the host
supplies pixel coordinates (see section 8). Holding Shift while dragging moves the
value ten times finer, Left/Right step a focused slider, and the mouse wheel steps a
slider that is both focused and hovered.

`TextInput` is a single-line editor. While it has focus, typed and pasted text goes in
at the cursor; Left/Right/Home/End move it; Backspace and Delete remove the rune before
and under it; Ctrl+A/E jump to the ends and Ctrl+K/U/W delete to the end, to the start,
and the previous word. Clicking in the field places the cursor, and long text scrolls
to keep the cursor visible. Enter or Escape ends editing.

### Selectors: `TabBar`, `Combo`, `Dropdown`, and `ListBox`

All four bind to an `*int` index into a `[]string` slice:

```go
// Horizontal TabBar
tabs := []string{"Controls", "Plots", "Trees", "Themes"}
ui.TabBar("MainTabs", &m.activeTab, tabs)

// Inline cycle selector: ◂ Kitty ▸
backends := []string{"Glyph (ntcanvas)", "Raster (Kitty)", "Raster (Sixel)"}
if ui.Combo("Backend", &m.backendIdx, backends) {
    m.switchBackend(m.backendIdx)
}

// Drop-down selector: opens its list in a popup over the widgets below
if ui.Dropdown("Quality", &m.qualityIdx, []string{"Low", "Medium", "High"}) {
    m.setQuality(m.qualityIdx)
}

// Scrollable bordered list box (mouse wheel + Up/Down arrow keys)
meshes := []string{"Torus Knot", "Suzanne", "Utah Teapot", "Stanford Bunny"}
if ui.ListBox("Scene Mesh", &m.selectedMesh, meshes, 6) {
    m.loadMesh(meshes[m.selectedMesh])
}
```

### Color Picker (`ColorEdit`)

Binds directly to an `*ntimgui.RGBA` struct and renders a live color swatch, hex readout (`#RRGGBB`), and `R`/`G`/`B` sliders:

```go
var lightColor = ntimgui.RGB(88, 166, 255)

if ui.ColorEdit("Key Light", &m.lightColor) {
    m.scene.SetLightColor(m.lightColor)
}
```

### Hierarchical Trees (`TreeNode` / `TreePop`)

`TreeNode` persists its open/closed state in `ui.Storage` (keyed by widget ID), indents child widgets, and pushes an ID scope automatically when open:

```go
if ui.TreeNode("Scene Root", true) {
    if ui.TreeNode("Rigged Camera", true) {
        ui.SliderFloat("FOV", &m.fov, 30, 120, "%.0f°")
        ui.TreePop()
    }
    if ui.TreeNode("Directional Light", false) {
        ui.Checkbox("Cast Shadows", &m.shadows)
        ui.TreePop()
    }
    ui.TreePop()
}
```

### Read-Only Data, Telemetry & Plots

```go
// Static & formatted text
ui.Label("Renderer Status")
ui.LabelMuted("60.0 Hz target")
ui.Text("Frame: %d (%.2f ms)", m.frameCount, m.frameTimeMs)

// Two-column key/value row (left muted key, right-aligned value)
ui.KeyValue("GPU Memory", "142.4 MB")

// Structured table rows
widths := []int{18, 10, 8}
ui.TableRow([]string{"Pass", "Time", "Draws"}, widths, true)  // header = true
ui.TableRow([]string{"ShadowMap", "0.42 ms", "12"}, widths, false)

// Fractional progress bar in [0.0 .. 1.0]
ui.ProgressBar(m.loadProgress, 0, fmt.Sprintf("Loading %d%%", int(m.loadProgress*100)))

// Inline sparkline & bar histogram (auto-normalized to [min..max] of the slice)
ui.PlotLines("FPS", m.fpsHistory, 0, 2, "60.0 FPS")
ui.PlotHistogram("Frame ms", m.msHistory, 0, 2, "16.6 ms")

// Hover tooltip attached to the immediately preceding widget
ui.Button("Rebuild BVH")
ui.Tooltip("Recomputes bounding volume hierarchy for ray picking")
```

---

## 3. Widget Identity & Loops (`##`, `###`, `PushID`)

`ntimgui` tracks hover (`Hot`), click/drag (`Active`), and keyboard focus (`Focus`) by hashing each widget's label string into a 64-bit FNV-1a [`ntimgui.ID`](id.go).

If you create multiple widgets with the **same visible label**, disambiguate their IDs using one of three mechanisms:

### 1. `Display##hidden_suffix`
Text after `##` is hashed into the ID but **hidden from screen**:

```go
ui.Button("Reset##camera") // Displays "Reset", hashes "Reset##camera"
ui.Button("Reset##lights") // Displays "Reset", hashes "Reset##lights"
```

### 2. `Dynamic Text###stable_id`
When a button or panel's visible label changes dynamically (e.g. a live FPS counter in a panel title), `###` tells `ntimgui` to hash **only** the suffix after `###` so dragging/focus doesn't break when the text updates:

```go
title := fmt.Sprintf("Telemetry (%.1f FPS)###telemetry_panel", m.fps)
if ui.BeginPanel(title, ntimgui.NewRect(2, 1, 36, 14)) {
    // ...
}
ui.EndPanel()
```

### 3. `PushID` / `PushIDInt` + `PopID` in Loops
When rendering repeated controls in a `for` loop, push the loop index onto the ID stack:

```go
for i := range m.lights {
    ui.PushIDInt(i)
    ui.BeginHorizontal()
    ui.Checkbox("Enabled", &m.lights[i].Enabled)
    ui.SliderFloat("Intensity", &m.lights[i].Intensity, 0, 10, "%.1f")
    ui.EndHorizontal()
    ui.PopID()
}
```

---

## 4. Layout & Positioning Primitives

Inside a panel (or at the root screen cursor), widgets stack **vertically** by default. You can control layout flow inline:

```go
// Place multiple widgets on a single horizontal row
ui.BeginHorizontal()
if ui.Button("Play")  { m.playing = true }
if ui.Button("Pause") { m.playing = false }
ui.EndHorizontal()

// Or append the next widget onto the same line as the previous widget
ui.Checkbox("Grid", &m.showGrid)
ui.SameLine()
ui.Checkbox("Axes", &m.showAxes)

// Indentation and vertical spacing
ui.Indent(2)
ui.LabelMuted("Indented note")
ui.Unindent(2)
ui.Spacing(1)
ui.Separator()
```

### Scrolling: panels and child regions

A panel whose content is taller than the panel scrolls: with the mouse wheel over it,
with PageUp/PageDown, by dragging the one-cell scrollbar on its right border, and
automatically to keep a widget focused with Tab in view. `BeginChild` / `EndChild` give
the same behavior to any region inside a panel or at the root:

```go
ui.BeginChild("log", 0, 8) // width 0 = available width; 8 rows including the border
for _, line := range m.logLines {
    ui.Label(line)
}
ui.EndChild() // always call EndChild, whatever BeginChild returned
```

The wheel goes to the innermost region that can scroll, so a `ListBox` or child region
inside a panel scrolls without also scrolling the panel. Pass `WithChildBorder(false)`
for a borderless region.

### Asking about the last widget

After any widget, `LastWidgetRect` holds its rectangle and these queries describe it:

| Query | True when |
| --- | --- |
| `IsItemHovered()` | The mouse is over it. Works for static widgets (`Label`, `ProgressBar`, `Separator`, `KeyValue`, plots) too, so `Tooltip` can follow them. |
| `IsItemActive()` | The mouse button is held on it. False on the release frame. |
| `IsItemFocused()` | It has keyboard focus. |
| `IsItemActivated()` | The mouse button went down on it this frame. |
| `IsItemEdited()` | Its value changed this frame. |
| `IsItemDeactivated()` | The interaction ended. True for one frame: the one in which the button is released. |
| `IsItemDeactivatedAfterEdit()` | The interaction ended and changed the value. True on that same frame, while the widget's value is still the one it settled on. |

Use the last one to do expensive work once per edit instead of on every frame of a drag:

```go
if ui.SliderFloat("Exposure", &m.exposure, 0, 4, "%.2f") {
    m.renderDraft() // cheap, every frame of the drag
}
if ui.IsItemDeactivatedAfterEdit() {
    m.renderFinal() // once, when the slider is released
}
```

It is also true on each keyboard step of a slider, on the release of a click widget,
and when an edited `TextInput` loses focus.

---

## 5. Preventing Input Bleed into 3D Viewports (`nt3d`)

When overlaying floating `ntimgui` panels on top of an interactive 3D viewport (`nt3dwidget`) or custom canvas, check `WantCaptureMouse()` and `WantCaptureKeyboard()` after `EndFrame()` so dragging a slider or typing in a `TextInput` doesn't orbit the 3D camera or trigger global hotkeys:

```go
// 1. Let ntimgui process the Bubble Tea message and evaluate widgets first:
m.ui.ProcessInput(msg)
m.buildUI() // calls BeginFrame() ... widgets ... EndFrame()

// 2. Only forward mouse/keyboard events to the 3D scene if ntimgui didn't capture them:
switch msg.(type) {
case tea.MouseMsg:
    if !m.ui.WantCaptureMouse() {
        cmd = m.viewport3D.Update(msg)
    }
case tea.KeyPressMsg:
    if !m.ui.WantCaptureKeyboard() {
        cmd = m.viewport3D.Update(msg)
    }
}
```

`WantCaptureKeyboard()` is also true while a popup, modal or menu is open, and
`WantCaptureMouse()` is true while a modal is open and for the click that dismisses a
popup.

---

## 6. Choosing a Render Backend

The same `ui.DrawList` generated between `BeginFrame()` and `EndFrame()` can be rendered by any backend (or switched at runtime):

1. **Glyph Backend (`ntimgui.GlyphBackend`)**:
   - Renders into an `ntcanvas.GraphemeGrid` using crisp Unicode box drawing (`╭─╮│╰─╯`), eighth-block sliders (`█▉▊▋▌▍▎▏`), and sparklines (`▁▂▃▄▅▆▇█`).
   - Can render standalone (`glyph.RenderToString(ui.DrawList)`) or composite non-empty cells over an existing Bubble Tea view string (`glyph.OverlayString(baseView, ui.DrawList)`).
2. **Raster Backend (`ntimgui.RasterBackend`)**:
   - Scales cell coordinates by `(CellPixelWidth, CellPixelHeight)` and alpha-blends translucent HUD panels, pixel sliders, and `basicfont` text directly onto an `*image.RGBA` buffer (`raster.RenderToImage(rgbaImg, ui.DrawList)`).
   - Ideal for compositing a HUD directly onto an `nt3d` framebuffer before presenting via `ntpicture` (Kitty / Sixel / iTerm2 graphics protocols).
   - Text is locked to the cell grid at every cell size, so columns match the glyph backend and the rectangles used for hit-testing. The built-in 7x13 font is enlarged by whole multiples when the cell allows (2x at 18x36), and common symbols (`◆ ◐ … ✓ ✕ ▲ ▼`, block elements, box drawing) are drawn as shapes scaled to the cell. Pass `WithFontFace` to use your own face at its own size.


## 7. Ebitengine overlays and snapshot ownership

Import `ntimguiebiten "nimbleterminal.dev/ntimgui/ebiten"` from your GPU integration,
not from ntimgui widget code. Use the same backend with a normal Ebitengine game or
with `ntebitengine.DrawFunc`. Create it once on the callback side and reuse it:

```go
// Ebitengine callback goroutine:
backend := ntimguiebiten.New() // bundled Go Mono; defaults to 9x18 pixels per cell
backend.Render(dst, commands, ntimguiebiten.RenderOptions{
    ScaleX: 9.5, ScaleY: 17.25,
    OffsetX: 20, OffsetY: 10, // pixels relative to dst.Bounds().Min
})
// When no longer needed, on the same callback side:
backend.Dispose()
```

`Render` does not clear, retain, or dispose `dst`. It supports subimages with
nonzero bounds. Absolute cell edges are rounded once, preserving adjacent edges
at fractional scales. Clipping restricts output without changing layout or
alignment. Input and hit testing continue to use terminal cell coordinates.
`WithFontFaces(regular, bold)` accepts `text/v2` faces at a fixed pixel size;
the bundled default automatically follows the cell scale. See the package docs
for supported style attributes and deliberate raster-backend differences.

`DrawList.Commands()` copies structs but shares `Values` slices. For a cross-loop
handoff, use `DrawList.Snapshot()` or `ntimgui.SnapshotCommands(commands)`. They copy
mutable slices and share immutable strings. Source resets, the next `BeginFrame`,
and source mutations cannot affect the copy. The returned slice is **read-only by
contract** after publication, including its nested `Values`; do not recycle it
while another goroutine might still hold it.

```go
type frame struct {
    Commands []ntimgui.DrawCmd
    Phase float64
}
var latest atomic.Value // initialize before starting either loop
latest.Store(frame{})

// Bubble Tea Update, after ProcessInput and all widget declarations:
ui.EndFrame()
latest.Store(frame{Commands: ui.DrawList.Snapshot(), Phase: phase})

// Ebitengine callback; backend was created on this side:
f := latest.Load().(frame) // load once, for both scene and overlay
drawScene(dst, f.Phase)
backend.Render(dst, f.Commands, ntimguiebiten.RenderOptions{
    ScaleX: float64(geo.Pixels.X) / float64(geo.Cells.X),
    ScaleY: float64(geo.Pixels.Y) / float64(geo.Cells.Y),
})
```

Here `geo` is supplied by ntebitengine. Guard zero cell dimensions. The backend
has no dependency on that adapter or `RasterGeometry`. Keep `Context`, input,
layout, and widget-bound values on Bubble Tea. Subtract terminal header rows from
mouse coordinates with `ui.Input.OffsetY`. Check mouse/keyboard capture before
scene actions; focused buttons/sliders also consume navigation keys even when
`WantCaptureKeyboard()` is false (that flag specifically means text editing).

For ntebitengine, compose scene and UI into the same callback destination. Let
it own the one final readback, geometry invalidation, and ntpicture pacing.
Never pass an `*ebiten.Image` to CPU `RasterBackend.RenderOver`: its generic
per-pixel path can cause GPU reads. Do not start another `RunGame`.

At 1x2 pixels per terminal cell, raster text is not readable. The integration
lab uses a separate glyph control pane below its two-row terminal header in
glyph mode or below 6x12 pixels per cell, and keeps only the animated scene in
the picture. At larger scales it uses draggable translucent GPU panels.

CPU-only validation (no display): `go test . ./ebiten/internal/geometry`.
Real graphics validation: `go test -tags integration ./ebiten` with a working
desktop graphics environment. Set `NTUI_TEST_IMAGE=/tmp/ntimgui.png` to export a
light/dark rendering contact sheet. GPU tests use readback only for assertions;
the backend itself never reads pixels. Font redistribution terms are in
[ebiten/FONT-LICENSE.txt](ebiten/FONT-LICENSE.txt).

## 8. Popups, modals and menus

Popups are drawn on their own layer, above every panel and below tooltips, wherever in
the frame they are declared. They size themselves to their content and stay on screen.

```go
if ui.Button("Options") {
    ui.OpenPopup("options")
}
if ui.BeginPopup("options") { // true while open; call EndPopup only then
    if ui.MenuItem("Reset camera", "R") {
        m.resetCamera()
    }
    ui.MenuItemChecked("Show grid", "G", &m.showGrid)
    ui.EndPopup()
}
```

- `OpenPopup(name)` and `BeginPopup(name)` must run in the same ID scope (the same panel and `PushID` nesting).
- A popup closes on Escape, on a click outside it, when a `MenuItem` inside it is chosen, or through `CloseCurrentPopup()`. The click that dismisses a popup does nothing else.
- While the cursor is over a popup, widgets beneath it do not react to the mouse. Keyboard focus stays in the topmost popup, where Up/Down move between its widgets.
- `WithPopupPos`, `WithPopupSize` and `WithPopupTitle` override the placement, size and title.

A modal blocks everything beneath it until it closes. It is centered, titled with its
name, and does not close on an outside click:

```go
if ui.BeginPopupModal("Delete mesh?") {
    ui.Label("This cannot be undone.")
    if ui.Button("Delete") {
        m.deleteMesh()
        ui.CloseCurrentPopup()
    }
    ui.SameLine()
    if ui.Button("Cancel") {
        ui.CloseCurrentPopup()
    }
    ui.EndPopup()
}
```

A menu bar spans the top row of the screen. `BeginMenu` inside another menu makes a submenu:

```go
if ui.BeginMainMenuBar() {
    if ui.BeginMenu("File") {
        if ui.MenuItem("Open…", "Ctrl+O") {
            m.open()
        }
        if ui.BeginMenu("Export") {
            if ui.MenuItem("PNG", "") {
                m.exportPNG()
            }
            ui.EndMenu()
        }
        ui.EndMenu()
    }
    ui.EndMainMenuBar()
}
```

Shortcut text is only displayed; handle the key in your own update loop.

## 9. Pointer precision, keyboard and gamepad navigation

**Pixel coordinates.** Layout always works in cells, so both backends stay compatible.
When the host knows the pointer position in pixels, pass it and continuous widgets use it:

```go
// A host window or framebuffer: set the position yourself each frame.
ui.Input.SetMousePixelPos(px, py, cellW, cellH)

// Bubble Tea with SGR-pixel mouse reporting: let ProcessInput convert.
ui.SetPixelMouse(cellW, cellH)
```

**Feeding input yourself.** Without Bubble Tea, add keys and text with
`ui.Input.AddKey(k)` and `ui.Input.AddText(s)` rather than writing `Input.Keys` and
`Input.Text`. They keep arrival order. Input written to the fields directly still
works, with keys applied before text.

**Several events per frame.** Input that goes through `ProcessInput`, `Nav`, `AddKey`
or `AddText` is applied one step at a time. A frame takes any amount of pointer motion
and typed text, but only one button press or release, one key, or one wheel tick;
whatever arrived after that waits for the following frames. Shift going down or up in
the middle of a drag also starts a new frame. So
a click lands where it happened even if the pointer has since moved, a drag commits the
value it was released on, and text typed after a Tab goes to the next field, however
your host batches its events.

If you build a frame for every event (the Bubble Tea pattern above) or render
continuously (a game loop), there is nothing to do. If you collect several events and
then build one frame, keep building while input is pending:

```go
for _, msg := range batch {
    m.ui.ProcessInput(msg)
}
m.buildUI()
for m.ui.HasPendingInput() {
    m.buildUI()
}
```

`HasPendingInput` is also true after a frame that moved keyboard focus, because the new
focus is drawn, and an edited field that lost focus reports its commit, on the next
frame. Running the loop above after every event makes both immediate.

Values, clicks and focus come out the same as if you had built a frame after every
event. Two things can differ, because motion and text within one step are merged:

- `IsItemEdited` is reported once for the merged step, not once per event.
- A step that ends where it began is not an edit. Dragging a slider away and releasing
  it back on its starting value, or typing a character and deleting it again, reports
  `IsItemDeactivatedAfterEdit` when each event has its own frame, but not when the
  events are merged before the value is seen to change. The value is the same either
  way.

**Keyboard.** Tab and Shift+Tab move focus through every widget. Enter or Space
activates the focused one. Left/Right adjust sliders and selectors, Up/Down move within
a `ListBox`. Call `ui.SetArrowKeyNavigation(true)` to let Up/Down that the focused
widget does not use move focus to the neighboring widget; it is off by default because
hosts often use the arrow keys themselves.

**Gamepads and other devices.** ntimgui does not depend on any input library. Translate
your device into `NavAction` commands:

```go
// With ntgamepad, or any other source of button events:
switch button {
case dpadUp:
    ui.Nav(ntimgui.NavUp)
case dpadDown:
    ui.Nav(ntimgui.NavDown) // with nothing focused, focuses the first widget
case dpadLeft:
    ui.Nav(ntimgui.NavLeft)
case dpadRight:
    ui.Nav(ntimgui.NavRight)
case buttonA:
    ui.Nav(ntimgui.NavActivate)
case buttonB:
    ui.Nav(ntimgui.NavCancel) // closes the top popup, or clears focus
}
```

`NavUp` and `NavDown` act inside the focused widget when it uses them (a list
selection) and otherwise move focus, so a D-pad alone reaches every widget.

## 10. Performance

A frame whose widgets and values did not change allocates nothing while it is built,
and neither `GlyphBackend.Render` nor `RasterBackend.RenderOver` allocates while it
draws. Two things to know:

- Labels built with `fmt.Sprintf` in your own code allocate in your code. `ui.Text(format, args...)` formats only when its arguments change.
- `DrawCmd.Values` returned by `DrawList.Commands()` is valid until the next `BeginFrame`. Use `Snapshot()` to keep a frame longer.

Run `go test -bench Frame -benchmem` for the figures on your machine.

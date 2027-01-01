# Changelog

## 0.5.0 (2027-01-01)

### Changed

- **Requires Go 1.27**, up from 1.26.8.
- Update Bubble Tea to v2.4.2 and ntcanvas to v0.4.0, and the demos to ntpicture v0.4.0 and Booba v0.16.1.

## 0.4.0 (2026-12-13)

### Added

- `IsItemActivated`, `IsItemDeactivated`, `IsItemEdited`, and `IsItemDeactivatedAfterEdit`, so a host can render cheaply while a slider is dragged and settle once on release without inspecting `ctx.Active`.
- `Label`, `LabelMuted`, `Text`, `Separator`, `ProgressBar`, `KeyValue`, `TableRow`, and the plots now set `LastWidgetRect` and support `IsItemHovered` and `Tooltip`. Hovering them does not capture the mouse.

- `BeginChild` / `EndChild` scrollable child regions, with `WithChildBorder` and `WithChildSpacing`.
- Scrollable panels and child regions show a one-cell scrollbar when their content overflows. They scroll with the mouse wheel, `PageUp`/`PageDown` (new `KeyPageUp` and `KeyPageDown` key codes), by dragging the scrollbar, and automatically to keep a widget focused with Tab in view.

- A popup layer: `OpenPopup`, `BeginPopup`, `BeginPopupModal`, `EndPopup`, `CloseCurrentPopup`, `CloseAllPopups`, and `IsPopupOpen`, with `WithPopupPos`, `WithPopupSize`, and `WithPopupTitle`. Popups draw on the new `LayerPopup`, above panels and below tooltips, whatever the declaration order. They size to their content, stay on screen, and close on Escape or a click outside. Widgets beneath a popup do not react to the mouse while the cursor is over it. A modal blocks all mouse and keyboard input beneath it.
- Menus: `BeginMainMenuBar` / `EndMainMenuBar`, `BeginMenu` / `EndMenu` (including submenus), `MenuItem`, and `MenuItemChecked`.
- `Dropdown`, a selector that opens its item list in a popup over the widgets below. `Combo` is unchanged and still cycles in place.
- `WantCaptureKeyboard` reports true while a popup is open, and `WantCaptureMouse` reports true while a modal is open and for the click that dismisses a popup.
- Inside a popup, Up and Down move keyboard focus between its widgets.

- `TextInput` is now a single-line editor: a cursor with Left/Right/Home/End, Backspace and Delete at the cursor, click to place the cursor, horizontal scrolling that keeps the cursor in view, and multi-rune paste (`tea.PasteMsg`). `ProcessInput` maps Ctrl+A/E to Home/End and Ctrl+K/U/W to the new `KeyKillToEnd`, `KeyKillToStart`, and `KeyKillWord` key codes. `IsItemDeactivatedAfterEdit` reports once when an edited field loses focus.

- Sub-cell pointer precision: `SliderFloat`, `SliderInt`, and `ColorEdit` use the pixel position from `InputState.SetMousePixelPos` while dragging instead of snapping to whole cells. `Context.SetPixelMouse(cellW, cellH)` makes `ProcessInput` read Bubble Tea mouse events as pixel coordinates (SGR-pixel mode). `SetMousePos` returns to cell precision.
- Sliders move ten times finer while Shift is held during a drag (`InputState.Shift`, set from mouse events by `ProcessInput`), and a slider that is both focused and hovered steps with the mouse wheel.
- `Context.Nav` and the `NavAction` commands (`NavNext`, `NavPrev`, `NavUp`, `NavDown`, `NavLeft`, `NavRight`, `NavActivate`, `NavCancel`) drive focus and widgets from any device, such as a gamepad D-pad with A and B, without ntimgui depending on a gamepad library. `SetArrowKeyNavigation` lets Up/Down keys that a widget does not use move focus.

- `RasterBackend` draws common TUI symbols procedurally at any cell size instead of the font's missing-glyph box: `◆ ◇ ◐ ◑ ◌ … ✓ ✕ ▲ ▼ ▴ ▾ ▸ ◂ ● ○ °`, block elements (`█ ▀ ▄ ▌ ▐ ░ ▒ ▓` and the eighth blocks), and light, heavy, rounded and double box-drawing characters. Heavy and double lines are both drawn as thick lines.

- `InputState.AddKey` and `InputState.AddText` record keys and text in arrival order. `ProcessInput` and `Nav` use them, so a `TextInput` applies a paste, a Backspace and an Enter that arrive in one frame in that order, and ignores anything after the Enter. Hosts that write `Input.Keys` and `Input.Text` directly keep working, with keys applied before text.
- `Context.HasPendingInput` reports that another frame is needed to finish handling the input received so far: events are waiting their turn (see Changed), or the last frame moved keyboard focus.

### Changed

- **Several input events before one frame are now applied one step at a time.** Through `ProcessInput`, `Nav`, `AddKey` and `AddText`, a frame takes any amount of pointer motion and text but only one button press or release, one key, or one wheel tick. Later events wait for the following frames, and so does motion after Shift changes mid-drag, so values, clicks and focus come out the same as building a frame after every event. Motion and text within one step are merged: an edit that returns to its starting value within a step (a drag away and back, a character typed and deleted) reports no commit. In v0.3.0, a batch such as press, release and typed text was all applied in one frame, which let a button fire when released elsewhere, lost repeated keys, and sent text typed after a Tab to the wrong field. Hosts that build a frame per event, as the README and examples do, or that render continuously, are unaffected. Hosts that batch events should build frames while `HasPendingInput()` is true. Input written directly to the `Input` fields is applied as before.
- `IsItemActive` is false on the frame the mouse button is released on a dragged widget; `IsItemDeactivated` is true on that frame instead. In v0.3.0 a slider still reported active on its release frame.
- `RasterBackend` text is locked to the cell grid: each rune is centered in its own cell (two cells for wide runes) instead of advancing by a fixed 7 pixels, so text columns match `GlyphBackend` and hit-test rectangles at every cell size. Centered and right-aligned text now lands on the same columns as in the glyph backend. At the default 9x18 cell this spaces letters 2 pixels wider than before.
- `RasterBackend` enlarges the built-in 7x13 font by whole multiples when the cell allows (2x at 18x36 and 20x40), so text is no longer tiny on HiDPI cells. A face set with `WithFontFace` is drawn at its own size.
- The selected tab of a `TabBar` shows keyboard focus as `▸[Tab]`; before, focus on the selected tab was invisible.
- `TextInput` draws a block cursor on the cell being edited instead of appending a `▏` glyph, and clicking in the field places the cursor at the clicked cell rather than always editing at the end.
- `LayerOverlay` moved from value 2 to 3 to make room for `LayerPopup`. Code that uses the named constants is unaffected.
- Panel scroll offsets are clamped in the frame they change, so a panel can no longer be scrolled past its content for a frame.
- The mouse wheel goes to the innermost region that can scroll. A `ListBox` with more items than rows takes the wheel, so its enclosing panel no longer scrolls with it. A panel whose content fits ignores the wheel.

### Performance

Measured on one frame of a 44x46 panel of about 30 widgets (sliders, plots, a list, a tree, text) in steady state, with `go test -bench Frame`:

| Per frame | v0.3.0 | Now |
| --- | --- | --- |
| Build the frame (`BeginFrame` to `EndFrame`) | 39 allocations, 2.5 kB | 0 |
| `RasterBackend.RenderOver` (540x864 px) | about 9,290 allocations, 51 kB, 1.7 ms | 0 allocations, 0.8 ms |
| `GlyphBackend.Render` | about 4,260 allocations, 18 kB, 91 µs | 0 allocations, 25 µs |

- Strings that widgets build every frame (`"[x] " + label`, formatted slider values, panel titles) are remembered per widget and reused while their inputs are unchanged. A frame allocates only for what changed.
- Sparkline values are normalized into storage the draw list reuses each frame. `DrawCmd.Values` from `Commands()` is therefore valid until the next `Reset` or `BeginFrame`; `Snapshot()` still returns independent copies.
- Backends walk the draw list in place instead of copying it, and the glyph backend no longer converts a rune to a new string per cell.
- `RasterBackend` draws glyphs straight from the font mask instead of through a `font.Drawer` per rune, and fills rectangles a row at a time.
- ntcanvas v0.3.1 no longer allocates for each cell written to a `GraphemeGrid`, which accounted for nearly all of the glyph backend's allocations.

### Fixed

- A multi-row widget such as `ListBox` no longer leaks its row height into the vertical advance of the widgets after it. Mixed-height `SameLine` rows still advance by the tallest widget in the row.
- `SetCursorPos` resets the pending row height, and its X coordinate now applies to the next widget in a vertical layout instead of being ignored.
- `ListBox` no longer panics when the wheel scrolls it past its top in the same frame as an Up or Down key press. The scroll offset is clamped before use.
- `SliderInt` on a small range (such as 0 to 5) now moves one unit per Left/Right key press; before, the step rounded away and the value never changed.
- Sliders report a change only when the value actually changes. Pressing a key at a limit, or dragging a `SliderInt` by less than one unit, no longer returns true.
- A `SameLine` call with no preceding widget is dropped instead of being applied to a later pair of widgets.

### Dependencies

- Update Bubble Tea to v2.3.0, Booba to v0.14.0, Ebitengine to v2.10.7, ntcanvas to v0.3.1, and ntpicture to v0.3.1. Bubble Tea now supports `GOOS=js` upstream, so `wasm.work` no longer replaces it with a fork.

## 0.3.0 (2026-11-18)

### Breaking change: ntui is now ntimgui

The project is now named **ntimgui** to make its immediate-mode GUI design explicit. The Go module is `nimbleterminal.dev/ntimgui`, and the root package is `ntimgui`.

### Migration

- Replace imports of `nimbleterminal.dev/ntui` with `nimbleterminal.dev/ntimgui`, including the `/ebiten` subpackage.
- Update root package qualifiers from `ntui` to `ntimgui` (or retain an explicit import alias while migrating).
- Native example binaries now use the `ntimgui-` prefix.

Install this release after publication:

```sh
go get nimbleterminal.dev/ntimgui@v0.3.0
```

The Ebitengine backend and standalone example from v0.2.0 are preserved under the renamed module.

### Dependencies and browser demos

- Migrate Booba from `github.com/NimbleMarkets/go-booba` to `nimbleterminal.dev/booba v0.13.0`.
- Update Bubble Tea to v2.1.2, Ebitengine to v2.10.6, ntcanvas and ntpicture to v0.2.0, and terminfo to v1.3.1. Refresh Ultraviolet and other transitive dependencies.
- Update the browser-only Bubble Tea fork to Booba's compatible pinned revision.
- Refresh ntwebterm browser runtime asset checks, documentation, and third-party license notices.

### Validation

- Add visual regression tests for slider thumb placement, track fill, and color editor swatches in the glyph and raster backends. These tests passed in the local native and WebAssembly CI runs.
- Full `task ci` passed on Linux and macOS for commit `6dbbe49a3a5532f12dedecf751d4f676a087f1ce`.
- Native race tests, no-CGO checks, Windows compilation, WASM tests, and all six browser demo smoke tests passed.
- GitHub Pages build and deployment succeeded.

[CI results](https://github.com/NimbleTerminal/ntimgui/actions/runs/42126381524) · [Pages deployment](https://github.com/NimbleTerminal/ntimgui/actions/runs/42126381566)

**Full changelog:** https://github.com/NimbleTerminal/ntimgui/compare/v0.2.0...v0.3.0

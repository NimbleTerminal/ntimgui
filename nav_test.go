// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"bytes"
	"math"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestSliderUsesSubCellPixelPosition(t *testing.T) {
	ctx := New(WithScreenSize(21, 2))
	val := 0.0
	build := func() {
		runFrame(ctx, func() { ctx.SliderFloat("##g", &val, 0, 1, "") })
	}
	build()
	// Cell coordinates: the middle cell of a 21-cell track is exactly half.
	press(ctx, 10, 0)
	build()
	if !near(val, 0.5) {
		t.Fatalf("cell drag to the middle cell = %v, want 0.5", val)
	}
	// Pixel coordinates at 10 px per cell: the centre of cell 10 is still
	// half, and pixels inside that cell give values between the cell steps.
	for _, tc := range []struct {
		px   int
		want float64
	}{{105, 0.5}, {107, 0.51}, {100, 0.475}, {5, 0}, {0, 0}, {205, 1}, {209, 1}} {
		ctx.Input.SetMousePixelPos(tc.px, 3, 10, 20)
		build()
		if !near(val, tc.want) {
			t.Errorf("pixel x=%d: value = %v, want %v", tc.px, val, tc.want)
		}
	}
	// A plain cell update drops the stale pixel position.
	ctx.Input.SetMousePos(5, 0)
	if ctx.Input.HasPixelPos {
		t.Fatalf("SetMousePos left HasPixelPos set")
	}
	build()
	if !near(val, 0.25) {
		t.Fatalf("cell drag after pixel drag = %v, want 0.25", val)
	}
}

func TestProcessInputPixelMouseMode(t *testing.T) {
	ctx := New(WithScreenSize(40, 10))
	ctx.SetPixelMouse(10, 20)
	ctx.ProcessInput(tea.MouseClickMsg{X: 107, Y: 45, Button: tea.MouseLeft})
	in := ctx.Input
	if in.MouseX != 10 || in.MouseY != 2 || !in.HasPixelPos || in.MousePixelX != 107 || in.MousePixelY != 45 {
		t.Fatalf("pixel-mode click: %+v", in)
	}
	if !in.MousePressed {
		t.Fatalf("pixel-mode click did not press")
	}
	runFrame(ctx, func() {})
	ctx.SetPixelMouse(0, 0)
	ctx.ProcessInput(tea.MouseMotionMsg{X: 7, Y: 3})
	if ctx.Input.MouseX != 7 || ctx.Input.MouseY != 3 || ctx.Input.HasPixelPos {
		t.Fatalf("cell-mode motion: %+v", ctx.Input)
	}
	// The button is still down, so a change of Shift starts a new frame.
	ctx.ProcessInput(tea.MouseMotionMsg{X: 7, Y: 3, Mod: tea.ModShift})
	if ctx.Input.Shift || !ctx.HasPendingInput() {
		t.Fatalf("Shift change mid-drag was merged into the motion before it")
	}
	runFrame(ctx, func() {})
	if !ctx.Input.Shift {
		t.Fatalf("Shift modifier on a mouse event was not recorded")
	}
	runFrame(ctx, func() {})
	ctx.ProcessInput(tea.MouseMotionMsg{X: 7, Y: 3})
	if ctx.Input.Shift {
		t.Fatalf("Shift stayed set after an event without it")
	}
}

func TestSliderShiftDragIsFine(t *testing.T) {
	ctx := New(WithScreenSize(21, 2))
	val := 0.0
	build := func() {
		runFrame(ctx, func() { ctx.SliderFloat("##g", &val, 0, 1, "") })
	}
	build()
	press(ctx, 10, 0)
	build()
	ctx.Input.Shift = true
	drag(ctx, 20, 0) // ten cells: half the range, or a twentieth with Shift
	build()
	if !near(val, 0.55) {
		t.Fatalf("Shift-drag by half the track = %v, want 0.55", val)
	}
	drag(ctx, 0, 0)
	build()
	if !near(val, 0.45) {
		t.Fatalf("Shift-drag back = %v, want 0.45", val)
	}
	ctx.Input.Shift = false
	drag(ctx, 20, 0)
	build()
	if !near(val, 1) {
		t.Fatalf("drag without Shift = %v, want 1 (absolute)", val)
	}
}

func TestWheelAdjustsFocusedHoveredSlider(t *testing.T) {
	ctx := New(WithScreenSize(30, 8))
	gain, level := 0.5, 100
	var gainY int
	build := func() {
		runFrame(ctx, func() {
			if ctx.BeginPanel("P", NewRect(0, 0, 30, 6), WithDraggable(false)) {
				ctx.SliderFloat("Gain", &gain, 0, 1, "")
				gainY = ctx.LastWidgetRect.Y
				ctx.SliderInt("Level", &level, 0, 255)
				for range 8 {
					ctx.Label("filler")
				}
			}
			ctx.EndPanel()
		})
	}
	build()
	// Hovered but not focused: the wheel scrolls the panel, not the slider.
	ctx.Input.SetMousePos(4, gainY)
	ctx.Input.WheelY = 1
	build()
	build()
	if !near(gain, 0.5) || gainY != 0 {
		t.Fatalf("unfocused hover: gain=%v gainY=%d, want 0.5 and the panel scrolled to 0", gain, gainY)
	}
	ctx.Input.WheelY = -1
	build()
	build()

	_, panelID := ctx.GetID("P")
	ctx.SetFocus(hashString(panelID, "Gain"))
	ctx.Input.SetMousePos(4, gainY)
	ctx.Input.WheelY = -3 // wheel up raises the value
	build()
	build()
	if !near(gain, 0.53) || gainY != 1 {
		t.Fatalf("focused hover: gain=%v gainY=%d, want 0.53 with the panel still", gain, gainY)
	}
	ctx.SetFocus(hashString(panelID, "Level"))
	ctx.Input.SetMousePos(4, gainY+1)
	ctx.Input.WheelY = 2
	build()
	if level != 98 {
		t.Fatalf("integer slider wheel: level=%d, want 98", level)
	}
}

func TestNavActionsDriveFocusWithoutAKeyboard(t *testing.T) {
	ctx := New(WithScreenSize(40, 16), WithTheme(HUDTheme()))
	var clicks, mesh int
	gain := 0.5
	on := false
	var focused string
	build := func() {
		focused = ""
		mark := func(name string) {
			if ctx.IsItemFocused() {
				focused = name
			}
		}
		runFrame(ctx, func() {
			if ctx.Button("Run") {
				clicks++
			}
			mark("Run")
			ctx.SliderFloat("Gain", &gain, 0, 1, "")
			mark("Gain")
			ctx.ListBox("Meshes", &mesh, []string{"a", "b", "c"}, 5)
			mark("Meshes")
			ctx.Checkbox("On", &on)
			mark("On")
		})
	}
	nav := func(a NavAction) {
		ctx.Nav(a)
		build()
		build()
	}
	build()
	nav(NavDown)
	if focused != "Run" {
		t.Fatalf("NavDown with nothing focused: focus on %q, want the first widget", focused)
	}
	nav(NavActivate)
	if clicks != 1 {
		t.Fatalf("NavActivate on a button: clicks=%d", clicks)
	}
	nav(NavDown)
	if focused != "Gain" {
		t.Fatalf("second NavDown: focus on %q", focused)
	}
	nav(NavRight)
	if !near(gain, 0.55) {
		t.Fatalf("NavRight on a slider: gain=%v", gain)
	}
	nav(NavDown)
	if focused != "Meshes" || mesh != 0 {
		t.Fatalf("NavDown onto the list: focus=%q mesh=%d", focused, mesh)
	}
	// Inside the list Down moves the selection; past the last item it leaves.
	nav(NavDown)
	nav(NavDown)
	if focused != "Meshes" || mesh != 2 {
		t.Fatalf("NavDown inside the list: focus=%q mesh=%d", focused, mesh)
	}
	nav(NavDown)
	if focused != "On" {
		t.Fatalf("NavDown past the last list item: focus on %q", focused)
	}
	nav(NavDown)
	if focused != "On" {
		t.Fatalf("NavDown on the last widget moved focus to %q", focused)
	}
	nav(NavActivate)
	if !on {
		t.Fatalf("NavActivate on a checkbox did not toggle it")
	}
	nav(NavPrev)
	if focused != "Meshes" {
		t.Fatalf("NavPrev: focus on %q", focused)
	}
	nav(NavNext)
	nav(NavCancel)
	if focused != "" || ctx.Focus != 0 {
		t.Fatalf("NavCancel left focus on %q", focused)
	}
	nav(NavUp)
	if focused != "On" {
		t.Fatalf("NavUp with nothing focused: focus on %q, want the last widget", focused)
	}
}

func TestArrowKeysDoNotMoveFocusUnlessEnabled(t *testing.T) {
	ctx := New(WithScreenSize(40, 8), WithTheme(HUDTheme()))
	build := func() {
		runFrame(ctx, func() {
			ctx.Button("A")
			ctx.Button("B")
		})
	}
	build()
	_, a := ctx.GetID("A")
	_, b := ctx.GetID("B")
	ctx.SetFocus(a)
	key(ctx, KeyDown, build)
	if ctx.Focus != a {
		t.Fatalf("a plain Down key moved focus; hosts use arrows for their own controls")
	}
	ctx.SetArrowKeyNavigation(true)
	key(ctx, KeyDown, build)
	if ctx.Focus != b {
		t.Fatalf("Down with arrow navigation enabled did not move focus")
	}
}

func TestFocusIsVisibleInBothBackends(t *testing.T) {
	type widget struct {
		name string
		draw func(ctx *Context)
	}
	on, idx, tab := false, 0, 0
	val, text := 0.5, "abc"
	for _, theme := range []struct {
		name  string
		theme Theme
	}{{"default", DefaultTheme()}, {"hud", HUDTheme()}, {"amber", AmberTheme()}, {"cyberpunk", CyberpunkTheme()}, {"light", LightTheme()}} {
		for _, w := range []widget{
			{"Button", func(ctx *Context) { ctx.Button("Go") }},
			{"Checkbox", func(ctx *Context) { ctx.Checkbox("Go", &on) }},
			{"Toggle", func(ctx *Context) { ctx.Toggle("Go", &on) }},
			{"RadioButton", func(ctx *Context) { ctx.RadioButton("Go", true) }},
			{"SliderFloat", func(ctx *Context) { ctx.SliderFloat("Go", &val, 0, 1, "") }},
			{"CollapsingHeader", func(ctx *Context) { ctx.CollapsingHeader("Go", false) }},
			{"TextInput", func(ctx *Context) { ctx.TextInput("Go", &text, 12) }},
			{"Combo", func(ctx *Context) { ctx.Combo("Go", &idx, []string{"x", "y"}) }},
			{"Dropdown", func(ctx *Context) { ctx.Dropdown("Go", &idx, []string{"x", "y"}) }},
			{"ListBox", func(ctx *Context) { ctx.ListBox("Go", &idx, []string{"x", "y"}, 4) }},
			{"TreeNode", func(ctx *Context) {
				if ctx.TreeNode("Go", false) {
					ctx.TreePop()
				}
			}},
			{"MenuItem", func(ctx *Context) { ctx.MenuItem("Go", "") }},
			{"TabBar selected tab", func(ctx *Context) { ctx.TabBar("tabs", &tab, []string{"Go", "Other"}) }},
		} {
			t.Run(theme.name+"/"+w.name, func(t *testing.T) {
				ctx := New(WithScreenSize(30, 6), WithTheme(theme.theme))
				ctx.Input.SetMousePos(29, 5) // away from the widget: hover outranks focus
				frame := func() (string, []byte) {
					runFrame(ctx, func() { w.draw(ctx) })
					glyph := NewGlyphBackend(30, 6).RenderToString(ctx.DrawList)
					return glyph, NewRasterBackend(8, 16).RenderToImage(30, 6, ctx.DrawList).Pix
				}
				plainGlyph, plainPix := frame()
				key(ctx, KeyTab, func() { frame() })
				if ctx.Focus == 0 {
					t.Fatalf("Tab did not focus the widget")
				}
				focusGlyph, focusPix := frame()
				if focusGlyph == plainGlyph {
					t.Errorf("glyph backend draws the focused widget like the unfocused one")
				}
				if bytes.Equal(focusPix, plainPix) {
					t.Errorf("raster backend draws the focused widget like the unfocused one")
				}
			})
		}
	}
}

// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"
)

func glyphRow(glyph *GlyphBackend, y int) string {
	var sb strings.Builder
	b := glyph.Grid().Bounds()
	for x := b.Min.X; x < b.Max.X; x++ {
		s := glyph.Grid().Cell(image.Pt(x, y)).Text
		if s == "" {
			s = " "
		}
		sb.WriteString(s)
	}
	return sb.String()
}

// glyphCells returns cells [x0, x1) of row y.
func glyphCells(glyph *GlyphBackend, y, x0, x1 int) string {
	return string([]rune(glyphRow(glyph, y))[x0:x1])
}

// thumbRows returns the rows of column x that show the scrollbar thumb in both backends.
func thumbRows(t *testing.T, ctx *Context, x, w, h int) []int {
	t.Helper()
	glyph := NewGlyphBackend(w, h)
	glyph.Render(ctx.DrawList)
	img := NewRasterBackend(8, 16).RenderToImage(w, h, ctx.DrawList)
	thumb := color.RGBA(ctx.scrollbarStyle(false).FG)
	var rows []int
	for y := 0; y < h; y++ {
		inGlyph := glyph.Grid().Cell(image.Pt(x, y)).Text == "█"
		inRaster := img.RGBAAt(x*8+4, y*16+8) == thumb
		if inGlyph != inRaster {
			t.Errorf("row %d: glyph thumb=%v raster thumb=%v", y, inGlyph, inRaster)
		}
		if inGlyph {
			rows = append(rows, y)
		}
	}
	return rows
}

func TestPanelScrollsWithWheelAndShowsScrollbar(t *testing.T) {
	ctx := New(WithScreenSize(30, 10))
	build := func() {
		runFrame(ctx, func() {
			if ctx.BeginPanel("Inspector", NewRect(0, 0, 20, 8), WithDraggable(false)) {
				for i := range 12 {
					ctx.Label(fmt.Sprintf("row %02d", i))
				}
			}
			ctx.EndPanel()
		})
	}
	rows := func() (first, last string) {
		glyph := NewGlyphBackend(30, 10)
		glyph.Render(ctx.DrawList)
		return glyphCells(glyph, 1, 1, 7), glyphCells(glyph, 6, 1, 7)
	}
	ctx.Input.SetMousePos(5, 3)

	build()
	if first, last := rows(); first != "row 00" || last != "row 05" {
		t.Fatalf("unscrolled rows = %q..%q", first, last)
	}
	if got := thumbRows(t, ctx, 19, 30, 10); fmt.Sprint(got) != "[1 2 3]" {
		t.Fatalf("thumb rows at top = %v, want [1 2 3]", got)
	}

	ctx.Input.WheelY = 2
	build() // wheel is applied at EndPanel and shows on the next frame
	build()
	if first, last := rows(); first != "row 02" || last != "row 07" {
		t.Fatalf("after 2 ticks rows = %q..%q", first, last)
	}
	if got := thumbRows(t, ctx, 19, 30, 10); fmt.Sprint(got) != "[2 3 4]" {
		t.Fatalf("thumb rows after 2 ticks = %v, want [2 3 4]", got)
	}

	ctx.Input.WheelY = 100
	build()
	build()
	if first, last := rows(); first != "row 06" || last != "row 11" {
		t.Fatalf("over-scroll was not clamped: rows = %q..%q", first, last)
	}
	if got := thumbRows(t, ctx, 19, 30, 10); fmt.Sprint(got) != "[4 5 6]" {
		t.Fatalf("thumb rows at bottom = %v, want [4 5 6]", got)
	}

	ctx.Input.WheelY = -100
	build()
	build()
	if first, _ := rows(); first != "row 00" {
		t.Fatalf("scrolling back up: first row = %q", first)
	}
}

func TestPanelWithoutOverflowHasNoScrollbarAndIgnoresWheel(t *testing.T) {
	ctx := New(WithScreenSize(30, 10))
	ctx.Input.SetMousePos(5, 3)
	var y int
	build := func() {
		runFrame(ctx, func() {
			if ctx.BeginPanel("Inspector", NewRect(0, 0, 20, 8), WithDraggable(false)) {
				ctx.Label("only row")
				y = ctx.LastWidgetRect.Y
			}
			ctx.EndPanel()
		})
	}
	ctx.Input.WheelY = 3
	build()
	build()
	if y != 1 {
		t.Fatalf("label moved to row %d in a panel with nothing to scroll", y)
	}
	if got := thumbRows(t, ctx, 19, 30, 10); len(got) != 0 {
		t.Fatalf("scrollbar drawn without overflow: %v", got)
	}
}

func TestWheelOverListBoxScrollsTheListNotThePanel(t *testing.T) {
	ctx := New(WithScreenSize(30, 12))
	items := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}
	sel := 0
	var listRect, tailRect Rect
	build := func() string {
		runFrame(ctx, func() {
			if ctx.BeginPanel("Inspector", NewRect(0, 0, 20, 9), WithDraggable(false)) {
				ctx.ListBox("Meshes", &sel, items, 5)
				listRect = ctx.LastWidgetRect
				for i := range 6 {
					ctx.Label(fmt.Sprintf("tail %d", i))
					if i == 0 {
						tailRect = ctx.LastWidgetRect
					}
				}
			}
			ctx.EndPanel()
		})
		glyph := NewGlyphBackend(30, 12)
		glyph.Render(ctx.DrawList)
		return strings.TrimSpace(glyphCells(glyph, listRect.Y+1, 2, 8))
	}
	build()
	panelY := listRect.Y

	ctx.Input.SetMousePos(listRect.X+3, listRect.Y+2)
	ctx.Input.WheelY = 2
	build()
	if top := build(); top != "c" {
		t.Fatalf("list top item after wheel = %q, want %q", top, "c")
	}
	if listRect.Y != panelY {
		t.Fatalf("panel scrolled along with the list (list Y %d -> %d)", panelY, listRect.Y)
	}

	ctx.Input.SetMousePos(tailRect.X+12, tailRect.Y)
	ctx.Input.WheelY = 2
	build()
	build()
	if listRect.Y != panelY-2 {
		t.Fatalf("wheel over panel body: list Y = %d, want %d", listRect.Y, panelY-2)
	}
}

func TestChildRegionClipsScrollsAndAdvancesParent(t *testing.T) {
	for _, border := range []bool{true, false} {
		t.Run(fmt.Sprintf("border=%v", border), func(t *testing.T) {
			ctx := New(WithScreenSize(30, 12))
			var below Rect
			build := func() *GlyphBackend {
				runFrame(ctx, func() {
					ctx.Label("top")
					ctx.BeginChild("log", 12, 6, WithChildBorder(border))
					for i := range 8 {
						ctx.Label(fmt.Sprintf("l%d", i))
					}
					ctx.EndChild()
					ctx.Label("below")
					below = ctx.LastWidgetRect
				})
				glyph := NewGlyphBackend(30, 12)
				glyph.Render(ctx.DrawList)
				return glyph
			}
			viewY, viewH, textX := 2, 4, 1
			if !border {
				viewY, viewH, textX = 1, 6, 0
			}
			visible := func(glyph *GlyphBackend) (first, last string) {
				return glyphCells(glyph, viewY, textX, textX+2), glyphCells(glyph, viewY+viewH-1, textX, textX+2)
			}

			glyph := build()
			if below.Y != 7 || below.X != 0 {
				t.Fatalf("widget after child at %+v, want row 7 col 0", below)
			}
			if first, last := visible(glyph); first != "l0" || last != fmt.Sprintf("l%d", viewH-1) {
				t.Fatalf("visible rows %q..%q", first, last)
			}
			out := glyph.RenderToString(ctx.DrawList)
			if strings.Contains(out, "l7") {
				t.Fatalf("content below the child view was not clipped:\n%s", out)
			}
			img := NewRasterBackend(8, 16).RenderToImage(30, 12, ctx.DrawList)
			if rasterRowInked(img.SubImage(image.Rect(0, 0, 12*8, 12*16)).(*image.RGBA), 8, 16) {
				t.Fatalf("raster drew child content below the child")
			}

			// Mouse wheel over the child.
			ctx.Input.SetMousePos(3, 3)
			ctx.Input.WheelY = 1
			build()
			if first, _ := visible(build()); first != "l1" {
				t.Fatalf("after wheel first row = %q, want l1", first)
			}
			// PageDown while hovered scrolls a page and clamps at the end.
			ctx.Input.Keys = append(ctx.Input.Keys, KeyPageDown)
			build()
			if _, last := visible(build()); last != "l7" {
				t.Fatalf("after PageDown last row = %q, want l7", last)
			}
			ctx.Input.Keys = append(ctx.Input.Keys, KeyPageUp, KeyPageUp, KeyPageUp)
			build()
			ctx.Input.Keys = append(ctx.Input.Keys, KeyPageUp)
			build()
			if first, _ := visible(build()); first != "l0" {
				t.Fatalf("after PageUp first row = %q, want l0", first)
			}
			// The wheel elsewhere leaves the child alone.
			ctx.Input.SetMousePos(25, 10)
			ctx.Input.WheelY = 3
			build()
			if first, _ := visible(build()); first != "l0" {
				t.Fatalf("wheel outside the child scrolled it: first row = %q", first)
			}
			barX := 11
			if got := thumbRows(t, ctx, barX, 30, 12); len(got) == 0 || got[0] != viewY {
				t.Fatalf("child scrollbar thumb rows = %v, want to start at row %d", got, viewY)
			}
		})
	}
}

func TestNestedChildConsumesWheelBeforePanel(t *testing.T) {
	ctx := New(WithScreenSize(30, 12))
	var childRect Rect
	build := func() {
		runFrame(ctx, func() {
			if ctx.BeginPanel("P", NewRect(0, 0, 24, 9), WithDraggable(false)) {
				ctx.BeginChild("c", 14, 5)
				for i := range 9 {
					ctx.Label(fmt.Sprintf("c%d", i))
				}
				ctx.EndChild()
				childRect = ctx.LastWidgetRect
				for i := range 9 {
					ctx.Label(fmt.Sprintf("p%d", i))
				}
			}
			ctx.EndPanel()
		})
	}
	build()
	y0 := childRect.Y
	ctx.Input.SetMousePos(childRect.X+2, childRect.Y+2)
	ctx.Input.WheelY = 1
	build()
	build()
	if childRect.Y != y0 {
		t.Fatalf("panel scrolled while the wheel was over a scrollable child")
	}
	if got := NewGlyphBackend(30, 12).RenderToString(ctx.DrawList); strings.Contains(got, "c0") || !strings.Contains(got, "c1") {
		t.Fatalf("child did not scroll by one row:\n%s", got)
	}
}

func TestTabFocusScrollsWidgetIntoView(t *testing.T) {
	ctx := New(WithScreenSize(30, 12), WithTheme(HUDTheme()))
	var focused Rect
	var view Rect
	build := func() {
		focused = Rect{}
		runFrame(ctx, func() {
			ctx.BeginChild("c", 16, 5)
			view = ctx.LastWidgetRect.Inset(1, 1)
			for i := range 8 {
				ctx.Button(fmt.Sprintf("Button %d", i))
				if ctx.IsItemFocused() {
					focused = ctx.LastWidgetRect
				}
			}
			ctx.EndChild()
		})
	}
	build()
	for i := range 8 {
		ctx.Input.Keys = append(ctx.Input.Keys, KeyTab)
		build() // Tab resolves at EndFrame
		build() // region scrolls to the new focus
		build()
		if focused.Empty() {
			t.Fatalf("tab %d: no focused button", i)
		}
		if focused.Y < view.Y || focused.Bottom() > view.Bottom() {
			t.Fatalf("tab %d: focused button %+v is outside the view %+v", i, focused, view)
		}
	}
}

func TestScrollbarDrag(t *testing.T) {
	ctx := New(WithScreenSize(30, 10))
	var firstY int
	build := func() {
		runFrame(ctx, func() {
			if ctx.BeginPanel("Inspector", NewRect(0, 0, 20, 8), WithDraggable(false)) {
				for i := range 12 {
					ctx.Label(fmt.Sprintf("row %02d", i))
					if i == 0 {
						firstY = ctx.LastWidgetRect.Y
					}
				}
			}
			ctx.EndPanel()
		})
	}
	build()
	press(ctx, 19, 6) // bottom of the scrollbar track
	build()
	if !ctx.WantCaptureMouse() {
		t.Fatalf("scrollbar press was not captured")
	}
	build()
	if firstY != 1-6 {
		t.Fatalf("after pressing the track bottom first row Y = %d, want %d", firstY, 1-6)
	}
	drag(ctx, 19, 1)
	build()
	release(ctx, 19, 1)
	build()
	build()
	if firstY != 1 {
		t.Fatalf("after dragging to the top first row Y = %d, want 1", firstY)
	}
}

// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"image"
	"testing"
)

// rasterRowInked reports whether any pixel in cell row y of img is non-transparent.
func rasterRowInked(img *image.RGBA, y, cellH int) bool {
	for py := y * cellH; py < (y+1)*cellH; py++ {
		for px := img.Bounds().Min.X; px < img.Bounds().Max.X; px++ {
			if img.RGBAAt(px, py).A != 0 {
				return true
			}
		}
	}
	return false
}

func TestSameLineRowHeights(t *testing.T) {
	for _, tc := range []struct {
		name    string
		heights []int // widgets joined by SameLine
		wantAdv int
	}{
		{"tall then short", []int{4, 1}, 4},
		{"short then tall", []int{1, 3}, 3},
		{"short tall short", []int{1, 3, 1}, 3},
		{"tall short short", []int{5, 1, 2}, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := New(WithScreenSize(80, 24))
			ctx.BeginFrame()
			var first Rect
			for i, h := range tc.heights {
				if i > 0 {
					ctx.SameLine()
				}
				r := ctx.AllocateRect(4, h)
				if i == 0 {
					first = r
				} else if r.Y != first.Y {
					t.Fatalf("widget %d Y = %d, want row Y %d", i, r.Y, first.Y)
				}
			}
			next := ctx.AllocateRect(4, 1)
			after := ctx.AllocateRect(4, 1)
			ctx.EndFrame()
			if next.Y != first.Y+tc.wantAdv {
				t.Errorf("next row Y = %d, want %d", next.Y, first.Y+tc.wantAdv)
			}
			if after.Y != next.Y+1 {
				t.Errorf("row after next Y = %d, want %d (row height leaked)", after.Y, next.Y+1)
			}
		})
	}
}

// A SameLine request that cannot be honoured (nothing precedes it) must not
// linger and glue together two later widgets.
func TestSameLineWithoutPreviousWidgetIsDropped(t *testing.T) {
	ctx := New(WithScreenSize(80, 24))
	ctx.BeginFrame()
	ctx.SameLine()
	a := ctx.AllocateRect(4, 1)
	b := ctx.AllocateRect(4, 1)
	ctx.EndFrame()
	if b.Y != a.Y+1 || b.X != a.X {
		t.Fatalf("stale SameLine applied: a=%+v b=%+v", a, b)
	}
}

func TestTallWidgetDoesNotLeakRowHeight(t *testing.T) {
	type frame func(ctx *Context) (tall, next, after Rect)
	listThen := func(mid func(ctx *Context)) frame {
		return func(ctx *Context) (tall, next, after Rect) {
			sel := 0
			ctx.ListBox("Meshes", &sel, []string{"a", "b", "c"}, 5)
			tall = ctx.LastWidgetRect
			mid(ctx)
			next = ctx.LastWidgetRect
			after = ctx.AllocateRect(4, 1)
			return
		}
	}
	for _, tc := range []struct {
		name  string
		build frame
	}{
		{"collapsing header", listThen(func(ctx *Context) { ctx.CollapsingHeader("Camera", true) })},
		{"tree node", listThen(func(ctx *Context) {
			if ctx.TreeNode("Scene", false) {
				ctx.TreePop()
			}
		})},
		{"checkbox", listThen(func(ctx *Context) { v := false; ctx.Checkbox("Sky", &v) })},
		{"indented", func(ctx *Context) (tall, next, after Rect) {
			ctx.Indent(2)
			tall = ctx.AllocateRect(6, 4)
			next = ctx.AllocateRect(6, 1)
			after = ctx.AllocateRect(6, 1)
			ctx.Unindent(2)
			if tall.X != next.X || next.X != after.X {
				t.Errorf("indent not kept: %+v %+v %+v", tall, next, after)
			}
			return
		}},
		{"horizontal group", func(ctx *Context) (tall, next, after Rect) {
			ctx.BeginHorizontal()
			ctx.AllocateRect(4, 1)
			ctx.AllocateRect(4, 4)
			ctx.AllocateRect(4, 2)
			ctx.EndHorizontal()
			tall = ctx.currentLayout().LastRect
			next = ctx.AllocateRect(6, 1)
			after = ctx.AllocateRect(6, 1)
			return
		}},
		{"set cursor pos", func(ctx *Context) (tall, next, after Rect) {
			ctx.AllocateRect(6, 4)
			ctx.SetCursorPos(Point{X: 0, Y: 10})
			tall = Rect{Y: 9, H: 1}
			next = ctx.AllocateRect(6, 1)
			after = ctx.AllocateRect(6, 1)
			return
		}},
	} {
		for _, inPanel := range []bool{false, true} {
			name := tc.name
			if inPanel {
				name += " in nested panel"
			}
			t.Run(name, func(t *testing.T) {
				ctx := New(WithScreenSize(80, 40))
				ctx.BeginFrame()
				if inPanel {
					ctx.BeginPanel("Outer", NewRect(0, 0, 60, 38))
					ctx.Label("outer")
					ctx.BeginPanel("Inner", NewRect(2, 3, 40, 30))
				}
				tall, next, after := tc.build(ctx)
				if inPanel {
					ctx.EndPanel()
					ctx.EndPanel()
				}
				ctx.EndFrame()
				if next.Y != tall.Bottom() {
					t.Errorf("next Y = %d, want %d", next.Y, tall.Bottom())
				}
				if after.Y != next.Bottom() {
					t.Errorf("after Y = %d, want %d (row height leaked)", after.Y, next.Bottom())
				}
			})
		}
	}
}

func TestTallWidgetLayoutRendersOnBothBackends(t *testing.T) {
	ctx := New(WithScreenSize(20, 9))
	sel := 0
	ctx.BeginFrame()
	ctx.ListBox("Meshes", &sel, []string{"a", "b", "c"}, 5)
	ctx.CollapsingHeader("Camera", true)
	ctx.Label("Sky")
	ctx.EndFrame()

	glyph := NewGlyphBackend(20, 9)
	glyph.Render(ctx.DrawList)
	checkGlyphRow(t, glyph, 4, "╰──────────────────╯")
	checkGlyphRow(t, glyph, 5, "▾ Camera")
	checkGlyphRow(t, glyph, 6, "Sky ")
	checkGlyphRow(t, glyph, 7, "                    ")

	const cellH = 16
	img := NewRasterBackend(8, cellH).RenderToImage(20, 9, ctx.DrawList)
	for y, want := range []bool{true, true, true, true, true, true, true, false, false} {
		if got := rasterRowInked(img, y, cellH); got != want {
			t.Errorf("raster cell row %d inked = %v, want %v", y, got, want)
		}
	}
}

func TestSetCursorPosAppliesColumnToNextWidget(t *testing.T) {
	ctx := New(WithScreenSize(80, 24))
	ctx.BeginFrame()
	ctx.SetCursorPos(Pt(22, 6))
	a := ctx.AllocateRect(4, 1)
	b := ctx.AllocateRect(4, 1)
	ctx.EndFrame()
	if a.X != 22 || a.Y != 6 {
		t.Fatalf("widget after SetCursorPos at %+v, want (22,6)", a)
	}
	if b.X != 0 || b.Y != 7 {
		t.Fatalf("next widget at %+v, want column 0 of row 7", b)
	}
}

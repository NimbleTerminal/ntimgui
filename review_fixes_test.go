// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestListBoxWheelUpAndKeyInTheSameFrameDoesNotPanic(t *testing.T) {
	for _, k := range []KeyCode{KeyDown, KeyUp} {
		for _, wheel := range []int{-1, -50, 50} {
			t.Run(fmt.Sprintf("key=%d wheel=%d", k, wheel), func(t *testing.T) {
				ctx := New(WithScreenSize(30, 10))
				sel := 1
				items := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
				build := func() {
					runFrame(ctx, func() { ctx.ListBox("Meshes", &sel, items, 5) })
				}
				build()
				_, id := ctx.GetID("Meshes")
				ctx.SetFocus(id)
				ctx.Input.SetMousePos(3, 2)
				ctx.Input.WheelY = wheel
				ctx.Input.Keys = append(ctx.Input.Keys, k)
				build()
				build()
				// The selected item is always among the rows drawn.
				if got := renderGlyph(ctx); !strings.Contains(got, "▸ "+items[sel]) {
					t.Fatalf("selected item %q is not visible:\n%s", items[sel], got)
				}
			})
		}
	}
}

func TestTextInputCostDoesNotGrowQuadratically(t *testing.T) {
	for _, focused := range []bool{false, true} {
		t.Run(fmt.Sprintf("focused=%v", focused), func(t *testing.T) {
			value := strings.Repeat("abcdefgh", 4000) // 32,000 runes
			ctx := New(WithScreenSize(40, 4))
			build := func() {
				runFrame(ctx, func() { ctx.TextInput("##t", &value, 20) })
			}
			build()
			if focused {
				_, id := ctx.GetID("##t")
				ctx.SetFocus(id)
			}
			build()
			start := time.Now()
			for range 20 {
				build()
			}
			// Linear work is well under a millisecond a frame; the quadratic
			// scroll loop took hundreds.
			if per := time.Since(start) / 20; per > 10*time.Millisecond {
				t.Fatalf("a frame with a 32,000-rune field takes %v", per)
			}
			if focused {
				// Still shows the end of the text with the cursor after it.
				glyph := NewGlyphBackend(40, 4)
				glyph.Render(ctx.DrawList)
				if got := glyphCells(glyph, 0, 1, 19); !strings.HasSuffix(strings.TrimRight(got, " "), "efgh") {
					t.Fatalf("focused long field shows %q, want the tail of the text", got)
				}
			}
		})
	}
}

func TestTextInputScrollMatchesCursorAtEveryPosition(t *testing.T) {
	// The cursor cell must stay inside the field for wide and narrow runes.
	u := newTextUI("ab日本語cdefg日h", 8) // 6 visible cells
	u.keys(KeyHome)
	for i := 0; i <= 12; i++ {
		col := u.cursorCol(t)
		if col < u.rect.X+1 || u.curEnd >= u.rect.X+7 || u.curEnd-col > 1 {
			t.Fatalf("after %d Rights the cursor covers columns %d..%d, outside the field", i, col, u.curEnd)
		}
		u.keys(KeyRight)
	}
}

func TestOpeningAModalEndsADragBeneathIt(t *testing.T) {
	ctx := New(WithScreenSize(40, 12), WithTheme(HUDTheme()))
	val := 2.0
	open := false
	commits := 0
	build := func() {
		runFrame(ctx, func() {
			ctx.SliderFloat("Gain", &val, 0, 100, "")
			if ctx.IsItemDeactivatedAfterEdit() {
				commits++
			}
			if open {
				ctx.OpenPopup("Confirm")
				open = false
			}
			if ctx.BeginPopupModal("Confirm") {
				ctx.Label("Sure?")
				ctx.EndPopup()
			}
		})
	}
	build()
	press(ctx, 1, 0)
	build()
	drag(ctx, 2, 0)
	build()
	before := val
	if before == 2 {
		t.Fatalf("test setup: the drag did not move the slider")
	}
	open = true // e.g. a timer or a key opens a dialog mid-drag
	build()
	for x := 3; x < 30; x += 5 {
		drag(ctx, x, 0)
		build()
	}
	if val != before {
		t.Fatalf("slider behind the modal moved from %v to %v", before, val)
	}
	if ctx.Active != 0 {
		t.Fatalf("a widget is still Active behind the modal")
	}
	if commits != 1 {
		t.Fatalf("interrupted drag reported %d commits, want 1", commits)
	}
}

func TestOpeningAPopupEndsADragBeneathIt(t *testing.T) {
	ctx := New(WithScreenSize(40, 12), WithTheme(HUDTheme()))
	val := 2.0
	open := false
	build := func() {
		runFrame(ctx, func() {
			ctx.SliderFloat("Gain", &val, 0, 100, "")
			if open {
				ctx.OpenPopup("menu")
				open = false
			}
			if ctx.BeginPopup("menu") {
				ctx.MenuItem("Item", "")
				ctx.EndPopup()
			}
		})
	}
	build()
	press(ctx, 1, 0)
	build()
	drag(ctx, 2, 0)
	build()
	before := val
	open = true
	build()
	drag(ctx, 30, 0)
	build()
	if val != before {
		t.Fatalf("slider behind the popup moved from %v to %v", before, val)
	}
}

func TestSliderIntKeyboardStepsAndReportsOnlyRealEdits(t *testing.T) {
	ctx := New(WithScreenSize(40, 4))
	level := 0
	var changed, edited, commit bool
	build := func() {
		runFrame(ctx, func() {
			changed = ctx.SliderInt("Level", &level, 0, 5)
			edited = ctx.IsItemEdited()
			commit = ctx.IsItemDeactivatedAfterEdit()
		})
	}
	build()
	_, id := ctx.GetID("Level")
	ctx.SetFocus(id)
	// A small range still moves one unit per key press.
	for want := 1; want <= 5; want++ {
		key(ctx, KeyRight, build)
		if level != want || !changed || !edited || !commit {
			t.Fatalf("Right: level=%d changed=%v edited=%v commit=%v, want %d and all true", level, changed, edited, commit, want)
		}
	}
	// At the limit nothing changes, and nothing is reported.
	key(ctx, KeyRight, build)
	if level != 5 || changed || edited || commit {
		t.Fatalf("Right at max: level=%d changed=%v edited=%v commit=%v, want no edit", level, changed, edited, commit)
	}
	key(ctx, KeyLeft, build)
	if level != 4 || !changed {
		t.Fatalf("Left: level=%d changed=%v", level, changed)
	}
	// A wide range keeps the coarser step.
	wide := 0
	wbuild := func() {
		runFrame(ctx, func() { ctx.SliderInt("Wide", &wide, 0, 255) })
	}
	wbuild()
	_, wid := ctx.GetID("Wide")
	ctx.SetFocus(wid)
	key(ctx, KeyRight, wbuild)
	if wide != 13 {
		t.Fatalf("Right on 0..255: wide=%d, want 13", wide)
	}
}

func TestSliderFloatAtLimitReportsNoEdit(t *testing.T) {
	ctx := New(WithScreenSize(40, 4))
	val := 1.0
	var changed, edited bool
	build := func() {
		runFrame(ctx, func() {
			changed = ctx.SliderFloat("Gain", &val, 0, 1, "")
			edited = ctx.IsItemEdited()
		})
	}
	build()
	_, id := ctx.GetID("Gain")
	ctx.SetFocus(id)
	key(ctx, KeyRight, build)
	if changed || edited {
		t.Fatalf("Right at the maximum reported an edit (changed=%v edited=%v)", changed, edited)
	}
}

func TestSliderIntDragWithinOneUnitReportsNoEdit(t *testing.T) {
	ctx := New(WithScreenSize(40, 4))
	level := 0
	edits := 0
	build := func() {
		runFrame(ctx, func() {
			if ctx.SliderInt("##l", &level, 0, 5) {
				edits++
			}
			if ctx.IsItemEdited() {
				edits += 100
			}
		})
	}
	build()
	press(ctx, 0, 0)
	build()
	drag(ctx, 2, 0) // 2/39 of the range: still rounds to 0
	build()
	if level != 0 || edits != 0 {
		t.Fatalf("sub-unit drag: level=%d edits=%d, want none", level, edits)
	}
}

func TestPopupNearScreenEdgeShowsAllContentOnItsFirstFrame(t *testing.T) {
	for _, tc := range []struct {
		name   string
		anchor Point
	}{{"bottom", Pt(2, 9)}, {"right", Pt(34, 2)}, {"corner", Pt(36, 9)}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := New(WithScreenSize(40, 10), WithTheme(HUDTheme()))
			open := true
			// Opened as if by a mouse click somewhere else, so no item takes
			// keyboard focus on the second frame and the frames are comparable.
			ctx.Input.SetMousePos(20, 0)
			ctx.Input.MouseReleased = true
			frame := func() string {
				runFrame(ctx, func() {
					if open {
						ctx.OpenPopup("m")
						open = false
					}
					if ctx.BeginPopup("m", WithPopupPos(tc.anchor)) {
						for _, s := range []string{"Alpha", "Bravo", "Charlie", "Delta"} {
							ctx.MenuItem(s, "")
						}
						ctx.EndPopup()
					}
				})
				return renderGlyph(ctx)
			}
			first := frame()
			for _, s := range []string{"Alpha", "Bravo", "Charlie", "Delta"} {
				if !strings.Contains(first, s) {
					t.Fatalf("opening frame is missing %q:\n%s", s, first)
				}
			}
			// The opening frame already matches the settled one, in both backends.
			firstPix := string(renderRaster(ctx).Pix)
			if second := frame(); second != first {
				t.Fatalf("popup changed after its opening frame:\nfirst:\n%s\nsecond:\n%s", first, second)
			}
			if string(renderRaster(ctx).Pix) != firstPix {
				t.Fatalf("raster popup changed after its opening frame")
			}
		})
	}
}

func TestPopupWithChildRegionNearEdgeIsCompleteOnItsFirstFrame(t *testing.T) {
	ctx := New(WithScreenSize(40, 10), WithTheme(HUDTheme()))
	q := 0
	items := []string{"i0", "i1", "i2", "i3", "i4", "i5", "i6", "i7", "i8", "i9", "i10"}
	var rect Rect
	build := func() string {
		runFrame(ctx, func() {
			ctx.SetCursorPos(Pt(0, 8))
			ctx.Dropdown("##q", &q, items)
			rect = ctx.LastWidgetRect
		})
		return renderGlyph(ctx)
	}
	build()
	press(ctx, rect.X+1, rect.Y)
	build()
	release(ctx, rect.X+1, rect.Y)
	first := build() // the list opens on this frame
	second := build()
	if !strings.Contains(first, "i0") || !strings.Contains(first, "i7") {
		t.Fatalf("opening frame of a scrolling dropdown near the bottom is incomplete:\n%s", first)
	}
	if first != second {
		t.Fatalf("dropdown changed after its opening frame:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

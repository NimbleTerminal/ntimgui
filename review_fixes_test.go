// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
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

// A popup opened earlier in the frame than the widget being dragged must stop
// that drag in the same frame, not one frame later.
func TestPopupOpenedBeforeAnActiveWidgetStopsItsDragThatFrame(t *testing.T) {
	for _, modal := range []bool{true, false} {
		t.Run(fmt.Sprintf("modal=%v", modal), func(t *testing.T) {
			ctx := New(WithScreenSize(40, 14), WithTheme(HUDTheme()))
			val, text := 2.0, "hello world"
			open := false
			commits := 0
			var panelRect Rect
			build := func() {
				runFrame(ctx, func() {
					if open {
						ctx.OpenPopup("Confirm")
						open = false
					}
					begin := ctx.BeginPopup
					if modal {
						begin = ctx.BeginPopupModal
					}
					if begin("Confirm", WithPopupPos(Pt(20, 8))) {
						ctx.Label("Sure?")
						ctx.EndPopup()
					}
					ctx.SliderFloat("Gain", &val, 0, 100, "")
					if ctx.IsItemDeactivatedAfterEdit() {
						commits++
					}
					ctx.TextInput("##t", &text, 20)
					ctx.BeginPanel("P", NewRect(0, 4, 16, 8))
					for i := range 20 {
						ctx.Text("row %d", i)
					}
					panelRect = ctx.panelStack[len(ctx.panelStack)-1].bounds
					ctx.EndPanel()
				})
			}
			build()

			// Slider drag.
			press(ctx, 1, 0)
			build()
			drag(ctx, 2, 0)
			build()
			before := val
			open = true
			drag(ctx, 30, 0)
			build()
			if val != before {
				t.Fatalf("slider moved from %v to %v in the frame the popup opened", before, val)
			}
			drag(ctx, 35, 0)
			build()
			if val != before || commits != 1 {
				t.Fatalf("after the popup opened: val=%v (was %v), commits=%d (want 1)", val, before, commits)
			}
			release(ctx, 35, 0)
			build()
			key(ctx, KeyEscape, build)
			build()

			// Panel drag by its title bar.
			press(ctx, 8, 4)
			build()
			open = true
			drag(ctx, 12, 6)
			build()
			drag(ctx, 14, 7)
			build()
			if panelRect.X != 0 || panelRect.Y != 4 {
				t.Fatalf("panel moved to %+v while a popup was opening", panelRect)
			}
		})
	}
}

func TestTextInputShowsTextAfterDeletingBackToTheLeft(t *testing.T) {
	u := newTextUI("abcdefghij", 8) // six visible cells
	u.keys(KeyEnd)
	if got := u.visible(); got != "fghij " {
		t.Fatalf("at the end the field shows %q", got)
	}
	for i := 1; i <= 5; i++ {
		u.keys(KeyBackspace)
	}
	if u.value != "abcde" {
		t.Fatalf("value = %q", u.value)
	}
	if got := u.visible(); got != "abcde " {
		t.Fatalf("after deleting back to %q the field shows %q", u.value, got)
	}
	if got := u.cursorCol(t); got != u.rect.X+1+5 {
		t.Fatalf("cursor column = %d, want %d", got, u.rect.X+6)
	}

	// Same when text is cut from the middle, or replaced by the host.
	for _, tc := range []struct {
		name string
		do   func(u *textUI)
		want string
	}{
		{"kill to start", func(u *textUI) { u.keys(KeyKillToStart) }, "      "},
		{"kill word", func(u *textUI) { u.keys(KeyKillWord) }, "      "},
		{"host shortens the value", func(u *textUI) { u.value = "xy"; u.build() }, "xy    "},
		{"delete keeps the tail filled", func(u *textUI) {
			u.keys(KeyLeft, KeyLeft, KeyLeft, KeyDelete, KeyDelete, KeyDelete)
		}, "cdefg "},
		{"cursor on the last rune needs no spare cell", func(u *textUI) {
			u.keys(KeyLeft, KeyBackspace, KeyBackspace, KeyBackspace)
		}, "bcdefj"},
		{"wide runes", func(u *textUI) {
			u.value = "日本語日本"
			u.build()
			u.keys(KeyEnd, KeyBackspace, KeyBackspace, KeyBackspace)
		}, "日 本   "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := newTextUI("abcdefghij", 8)
			u.keys(KeyEnd)
			tc.do(u)
			u.build()
			if got := u.visible(); got != tc.want {
				t.Fatalf("value %q shows as %q, want %q", u.value, got, tc.want)
			}
		})
	}
}

func TestShiftDragDoesNotDependOnEventFrequency(t *testing.T) {
	run := func(steps int, integer bool) float64 {
		ctx := New(WithScreenSize(101, 2))
		f, n := 0.0, 0
		build := func() {
			runFrame(ctx, func() {
				if integer {
					ctx.SliderInt("##s", &n, 0, 100)
				} else {
					ctx.SliderFloat("##s", &f, 0, 100, "")
				}
			})
		}
		build()
		press(ctx, 10, 0)
		build()
		ctx.Input.Shift = true
		for i := 1; i <= steps; i++ {
			drag(ctx, 10+50*i/steps, 0)
			build()
		}
		if integer {
			return float64(n)
		}
		return f
	}
	// 50 cells of a 100-cell track with Shift is a twentieth of the range.
	for _, integer := range []bool{true, false} {
		for _, steps := range []int{1, 2, 7, 50} {
			if got := run(steps, integer); got != 15 {
				t.Errorf("integer=%v: 50 cells in %d events gives %v, want 15", integer, steps, got)
			}
		}
	}
}

func TestShiftDragCanBeToggledMidDrag(t *testing.T) {
	ctx := New(WithScreenSize(101, 2))
	f := 0.0
	build := func() {
		runFrame(ctx, func() { ctx.SliderFloat("##s", &f, 0, 100, "") })
	}
	build()
	press(ctx, 10, 0)
	build()
	drag(ctx, 40, 0)
	build() // absolute: 40
	ctx.Input.Shift = true
	drag(ctx, 60, 0)
	build() // fine: 40 + 20/10
	if f != 42 {
		t.Fatalf("Shift pressed mid-drag: value %v, want 42", f)
	}
	ctx.Input.Shift = false
	drag(ctx, 61, 0)
	build()
	if f != 61 {
		t.Fatalf("Shift released mid-drag: value %v, want 61 (absolute)", f)
	}
	ctx.Input.Shift = true
	drag(ctx, 71, 0)
	build()
	if f != 62 {
		t.Fatalf("Shift pressed again: value %v, want 62", f)
	}
}

func TestSliderWithTinyRangeAcceptsEdits(t *testing.T) {
	for _, hi := range []float64{1e-8, 1e-12, 1e-300} {
		t.Run(fmt.Sprint(hi), func(t *testing.T) {
			ctx := New(WithScreenSize(21, 2))
			val := 0.0
			var changed bool
			build := func() {
				runFrame(ctx, func() { changed = ctx.SliderFloat("##s", &val, 0, hi, "") })
			}
			build()
			_, id := ctx.GetID("##s")
			ctx.SetFocus(id)
			key(ctx, KeyRight, build)
			if !changed || val != hi/20 {
				t.Fatalf("Right: changed=%v val=%v, want %v", changed, val, hi/20)
			}
			press(ctx, 10, 0)
			build()
			if !changed || val != hi/2 {
				t.Fatalf("drag to the middle: changed=%v val=%v, want %v", changed, val, hi/2)
			}
			build()
			if changed {
				t.Fatalf("holding still reported a change")
			}
		})
	}
}

// A mouse that is not moving must not steer menus that the keyboard is driving.
func TestRestingMouseDoesNotSwitchKeyboardOpenedMenus(t *testing.T) {
	u := &menuUI{ctx: New(WithScreenSize(40, 12))}
	u.build()
	// The mouse rests on the File title; the keyboard opens Edit.
	u.ctx.Input.SetMousePos(u.fileRect.X+1, 0)
	u.build()
	key(u.ctx, KeyTab, u.build)
	key(u.ctx, KeyTab, u.build)
	if !u.ctx.IsItemFocused() && u.ctx.Focus == 0 {
		t.Fatalf("Tab did not reach the menu bar")
	}
	key(u.ctx, KeyEnter, u.build)
	for range 3 {
		u.build()
		if u.fileOpen || !u.editOpen {
			t.Fatalf("resting mouse switched menus: file=%v edit=%v", u.fileOpen, u.editOpen)
		}
	}
	key(u.ctx, KeyEnter, u.build)
	if u.picked != "Grid" {
		t.Fatalf("Enter in the Edit menu picked %q, want Grid", u.picked)
	}

	// Moving the mouse onto another title still switches.
	u.picked = ""
	click(u.ctx, u.editRect.X+1, 0, u.build)
	u.build()
	drag(u.ctx, u.fileRect.X+1, 0)
	u.build()
	u.build()
	if !u.fileOpen || u.editOpen {
		t.Fatalf("moving onto File did not switch: file=%v edit=%v", u.fileOpen, u.editOpen)
	}
}

func TestRestingMouseDoesNotOpenOrCloseSubmenus(t *testing.T) {
	u := &menuUI{ctx: New(WithScreenSize(40, 12))}
	u.build()
	// The mouse rests where the Export row will appear (row 3).
	u.ctx.Input.SetMousePos(u.fileRect.X+3, 3)
	u.build()
	key(u.ctx, KeyTab, u.build)
	key(u.ctx, KeyEnter, u.build)
	for range 3 {
		u.build()
	}
	if !u.fileOpen || u.sub {
		t.Fatalf("resting mouse opened the submenu: file=%v sub=%v", u.fileOpen, u.sub)
	}
	// Keyboard: Down to Export, Right opens it; a mouse resting on a sibling
	// row must not close it again.
	u.ctx.Input.SetMousePos(u.fileRect.X+3, 2)
	u.build()
	key(u.ctx, KeyDown, u.build)
	key(u.ctx, KeyRight, u.build)
	for range 3 {
		u.build()
		if !u.sub {
			t.Fatalf("resting mouse closed the keyboard-opened submenu")
		}
	}
	key(u.ctx, KeyEnter, u.build)
	if u.picked != "PNG" {
		t.Fatalf("Enter in the submenu picked %q, want PNG", u.picked)
	}
}

func TestTextInputCommitSurvivesImmediateEditOfAnEarlierField(t *testing.T) {
	ctx := New(WithScreenSize(40, 6))
	a, b := "one", "two"
	var commitA, commitB int
	build := func() {
		runFrame(ctx, func() {
			ctx.TextInput("##a", &a, 20)
			if ctx.IsItemDeactivatedAfterEdit() {
				commitA++
			}
			ctx.TextInput("##b", &b, 20)
			if ctx.IsItemDeactivatedAfterEdit() {
				commitB++
			}
		})
	}
	build()
	_, idB := ctx.GetID("##b")
	ctx.SetFocus(idB)
	build()
	ctx.Input.Text = "!"
	build()
	// Shift+Tab to the first field and type in the very next frame.
	ctx.Input.Keys = append(ctx.Input.Keys, KeyShiftTab)
	build()
	ctx.Input.Text = "?"
	build()
	build()
	if a != "one?" || b != "two!" {
		t.Fatalf("values: a=%q b=%q", a, b)
	}
	if commitB != 1 {
		t.Fatalf("second field reported %d commits, want 1", commitB)
	}
	if commitA != 0 {
		t.Fatalf("first field committed while still focused (%d)", commitA)
	}
	key(ctx, KeyEnter, build)
	build()
	if commitA != 1 || commitB != 1 {
		t.Fatalf("after Enter: commitA=%d commitB=%d, want 1 and 1", commitA, commitB)
	}
}

func TestSliderCommitSurvivesImmediatePressOfAnEarlierSlider(t *testing.T) {
	for _, order := range []string{"earlier", "later"} {
		t.Run("next press on the "+order+" slider", func(t *testing.T) {
			ctx := New(WithScreenSize(40, 6))
			vals := [2]float64{}
			commits := [2]int{}
			build := func() {
				runFrame(ctx, func() {
					for i := range vals {
						ctx.SliderFloat(fmt.Sprintf("##s%d", i), &vals[i], 0, 1, "")
						if ctx.IsItemDeactivatedAfterEdit() {
							commits[i]++
						}
					}
				})
			}
			first, second := 1, 0 // drag slider 1, then press slider 0
			if order == "later" {
				first, second = 0, 1
			}
			build()
			press(ctx, 10, first)
			build()
			drag(ctx, 20, first)
			build()
			release(ctx, 20, first)
			build()
			// Press the other slider in the very next frame.
			press(ctx, 30, second)
			build()
			release(ctx, 30, second)
			build()
			build()
			build()
			if commits[first] != 1 || commits[second] != 1 {
				t.Fatalf("commits: first-dragged=%d then-pressed=%d, want 1 and 1", commits[first], commits[second])
			}
		})
	}
}

func TestCheckboxCommitSurvivesEditsElsewhereInTheSameFrame(t *testing.T) {
	ctx := New(WithScreenSize(40, 6))
	on := false
	gain := 0.5
	commits := 0
	build := func() {
		runFrame(ctx, func() {
			ctx.SliderFloat("Gain", &gain, 0, 1, "")
			ctx.Checkbox("On", &on)
			if ctx.IsItemDeactivatedAfterEdit() {
				commits++
			}
		})
	}
	build()
	_, id := ctx.GetID("Gain")
	press(ctx, 1, 1)
	build()
	// A keyboard edit of the slider lands in the checkbox's release frame.
	ctx.SetFocus(id)
	ctx.Input.Keys = append(ctx.Input.Keys, KeyRight)
	release(ctx, 1, 1)
	build()
	if !on || commits != 1 {
		t.Fatalf("checkbox: on=%v commits=%d, want true and 1", on, commits)
	}
}

func TestTextInputAppliesInputThatArrivesWithEnter(t *testing.T) {
	for _, tc := range []struct {
		name string
		feed func(ctx *Context)
		want string
	}{
		{"paste then Enter", func(ctx *Context) {
			ctx.Input.Text = "-new"
			ctx.Input.Keys = append(ctx.Input.Keys, KeyEnter)
		}, "old-new"},
		{"typing then Escape", func(ctx *Context) {
			ctx.Input.Text = "er"
			ctx.Input.Keys = append(ctx.Input.Keys, KeyEscape)
		}, "older"},
		{"Backspace then Enter", func(ctx *Context) {
			ctx.Input.Keys = append(ctx.Input.Keys, KeyBackspace, KeyEnter)
		}, "ol"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := newTextUI("old", 20)
			commits, changes := 0, 0
			step := func() {
				u.build()
				if u.commit {
					commits++
				}
				if u.changed {
					changes++
				}
			}
			tc.feed(u.ctx)
			step()
			step()
			step()
			if u.value != tc.want {
				t.Fatalf("value = %q, want %q", u.value, tc.want)
			}
			if changes != 1 || commits != 1 {
				t.Fatalf("changes=%d commits=%d, want 1 and 1", changes, commits)
			}
			if u.ctx.Focus != 0 || u.ctx.WantCaptureKeyboard() {
				t.Fatalf("field kept focus after Enter/Escape")
			}
		})
	}
}

func TestBackToBackSliderDragsAreSeparateInteractions(t *testing.T) {
	ctx := New(WithScreenSize(40, 4))
	val := 0.0
	var activations, deactivations, commits int
	var settled []float64
	build := func() {
		runFrame(ctx, func() {
			ctx.SliderFloat("##s", &val, 0, 1, "")
			if ctx.IsItemDeactivatedAfterEdit() {
				commits++
				settled = append(settled, val)
			}
			if ctx.IsItemActivated() {
				activations++
			}
			if ctx.IsItemDeactivated() {
				deactivations++
			}
		})
	}
	build()
	// Press, release, press, release on consecutive frames.
	press(ctx, 10, 0)
	build()
	release(ctx, 10, 0)
	build()
	press(ctx, 30, 0)
	build()
	release(ctx, 30, 0)
	build()
	build()
	build()
	if activations != 2 || deactivations != 2 || commits != 2 {
		t.Fatalf("activations=%d deactivations=%d commits=%d, want 2 of each", activations, deactivations, commits)
	}
	// Each commit is read while its own value is still in place: the first
	// before the second press overwrites it.
	if len(settled) != 2 || settled[0] != 10.0/39 || settled[1] != 30.0/39 {
		t.Fatalf("values read at each commit = %v, want [%v %v]", settled, 10.0/39, 30.0/39)
	}

	// A second press that changes nothing still ends the first interaction
	// with its commit, and reports none of its own.
	activations, deactivations, commits = 0, 0, 0
	press(ctx, 5, 0)
	build()
	release(ctx, 5, 0)
	build()
	press(ctx, 5, 0)
	build()
	release(ctx, 5, 0)
	build()
	build()
	if activations != 2 || deactivations != 2 || commits != 1 {
		t.Fatalf("no-op second press: activations=%d deactivations=%d commits=%d, want 2, 2, 1", activations, deactivations, commits)
	}
}

func TestSwitchingMenusNeverDrawsBoth(t *testing.T) {
	for _, dir := range []string{"File to Edit", "Edit to File"} {
		t.Run(dir, func(t *testing.T) {
			u := &menuUI{ctx: New(WithScreenSize(40, 12))}
			u.build()
			from, to := u.fileRect, u.editRect
			gone, shown := []string{"New", "Quit", "Export"}, "Grid"
			if dir == "Edit to File" {
				from, to = u.editRect, u.fileRect
				gone, shown = []string{"Grid"}, "Quit"
			}
			click(u.ctx, from.X+1, 0, u.build)
			u.build()
			drag(u.ctx, to.X+1, 0)
			u.build() // the frame in which the switch happens
			first := renderGlyph(u.ctx)
			firstPix := string(renderRaster(u.ctx).Pix)
			if !strings.Contains(first, shown) {
				t.Fatalf("new menu is not drawn in the switching frame:\n%s", first)
			}
			for _, s := range gone {
				if strings.Contains(first, s) {
					t.Fatalf("old menu item %q is still drawn in the switching frame:\n%s", s, first)
				}
			}
			u.build()
			if second := renderGlyph(u.ctx); second != first {
				t.Fatalf("switching frame differs from the settled frame:\nfirst:\n%s\nsecond:\n%s", first, second)
			}
			if string(renderRaster(u.ctx).Pix) != firstPix {
				t.Fatalf("raster switching frame differs from the settled frame")
			}
		})
	}
}

// Hovering from one open submenu to a sibling submenu declared later must not
// leave the first one, or its highlighted row, on screen for a frame.
func TestSwitchingSubmenusNeverDrawsBoth(t *testing.T) {
	ctx := New(WithScreenSize(50, 12))
	var open func()
	build := func() {
		runFrame(ctx, func() {
			if open != nil {
				open()
				open = nil
			}
			if ctx.BeginPopup("root", WithPopupPos(Pt(0, 0))) {
				for _, name := range []string{"Alpha", "Bravo"} {
					if ctx.BeginMenu(name) {
						ctx.MenuItem(name+"-child", "Ctrl+"+name[:1])
						ctx.EndMenu()
					}
				}
				ctx.EndPopup()
			}
		})
	}
	open = func() { ctx.OpenPopup("root") }
	ctx.Input.SetMousePos(40, 10)
	ctx.Input.MouseReleased = true
	build()
	build()
	for _, tc := range []struct {
		row         int
		shown, gone string
	}{{1, "Alpha-child", "Bravo-child"}, {2, "Bravo-child", "Alpha-child"}, {1, "Alpha-child", "Bravo-child"}} {
		drag(ctx, 3, tc.row)
		build() // the frame in which the hover takes effect
		first := renderGlyph(ctx)
		firstPix := string(renderRaster(ctx).Pix)
		if !strings.Contains(first, tc.shown) || strings.Contains(first, tc.gone) {
			t.Fatalf("hovering row %d: want %q without %q:\n%s", tc.row, tc.shown, tc.gone, first)
		}
		build()
		if second := renderGlyph(ctx); second != first {
			t.Fatalf("hover frame differs from the settled frame:\nfirst:\n%s\nsecond:\n%s", first, second)
		}
		if string(renderRaster(ctx).Pix) != firstPix {
			t.Fatalf("raster hover frame differs from the settled frame (row %d)", tc.row)
		}
	}
}

// A drag is reported as finished on the frame the button is released, so the
// host reads the value it settled on before anything else can change it.
func TestDragDeactivationIsReportedOnTheReleaseFrame(t *testing.T) {
	ctx := New(WithScreenSize(40, 4))
	val := 0.0
	var got lifecycle
	build := func() {
		runFrame(ctx, func() {
			ctx.SliderFloat("##s", &val, 0, 1, "")
			got = queryLifecycle(ctx)
		})
	}
	build()
	press(ctx, 10, 0)
	build()
	if got != (lifecycle{activated: true, active: true, edited: true}) {
		t.Fatalf("press frame = %+v", got)
	}
	release(ctx, 10, 0)
	build()
	if !got.deactivated || !got.afterEdit {
		t.Fatalf("release frame = %+v, want deactivated and committed", got)
	}
	build()
	if got != (lifecycle{}) {
		t.Fatalf("frame after release = %+v, want nothing", got)
	}

	// Press and release that both arrive before one frame.
	ctx.Input.SetMousePos(30, 0)
	ctx.Input.MousePressed, ctx.Input.MouseReleased, ctx.Input.MouseDown = true, true, false
	build()
	if !got.activated || !got.deactivated || !got.afterEdit || val != 30.0/39 {
		t.Fatalf("press and release in one frame = %+v val=%v", got, val)
	}
	build()
	if got != (lifecycle{}) {
		t.Fatalf("frame after a one-frame click = %+v", got)
	}

	// Released away from a button: no click, but the interaction still ends once.
	clicked, ends := 0, 0
	bbuild := func() {
		runFrame(ctx, func() {
			if ctx.Button("Go") {
				clicked++
			}
			if ctx.IsItemDeactivated() {
				ends++
			}
		})
	}
	bbuild()
	press(ctx, 1, 1)
	bbuild()
	release(ctx, 30, 3)
	bbuild()
	bbuild()
	if clicked != 0 || ends != 1 {
		t.Fatalf("release away from the button: clicked=%d ends=%d, want 0 and 1", clicked, ends)
	}
}

func TestTextInputAppliesBatchedEventsInOrder(t *testing.T) {
	paste := func(s string) tea.Msg { return tea.PasteMsg{Content: s} }
	typ := func(r rune) tea.Msg { return tea.KeyPressMsg{Code: r, Text: string(r)} }
	k := func(code rune) tea.Msg { return tea.KeyPressMsg{Code: code} }
	for _, tc := range []struct {
		name string
		msgs []tea.Msg
		want string
	}{
		{"paste, Backspace, Enter", []tea.Msg{paste("XY"), k(tea.KeyBackspace), k(tea.KeyEnter)}, "oldX"},
		{"Backspace, paste", []tea.Msg{k(tea.KeyBackspace), paste("XY")}, "olXY"},
		{"Enter then Backspace leaves the submitted text", []tea.Msg{typ('!'), k(tea.KeyEnter), k(tea.KeyBackspace), typ('?')}, "old!"},
		{"Escape then typing", []tea.Msg{k(tea.KeyEscape), typ('x')}, "old"},
		{"type, Left, type", []tea.Msg{typ('a'), k(tea.KeyLeft), typ('b')}, "oldba"},
		{"Home, type, End, type", []tea.Msg{k(tea.KeyHome), typ('<'), k(tea.KeyEnd), typ('>')}, "<old>"},
		{"space between letters", []tea.Msg{typ('a'), k(tea.KeySpace), typ('b')}, "olda b"},
		{"kill word then type", []tea.Msg{tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl}, typ('n'), typ('o')}, "no"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := newTextUI("old", 20)
			for _, m := range tc.msgs {
				u.ctx.ProcessInput(m)
			}
			settleFrames(u.ctx, u.build)
			if u.value != tc.want {
				t.Fatalf("value = %q, want %q", u.value, tc.want)
			}
		})
	}
}

func TestTextInputOrderedInputAPI(t *testing.T) {
	// Hosts that feed input without Bubble Tea keep the order with AddText and AddKey.
	u := newTextUI("old", 20)
	u.ctx.Input.AddText("XY")
	u.ctx.Input.AddKey(KeyBackspace)
	u.ctx.Input.AddKey(KeyEnter)
	u.ctx.Input.AddKey(KeyBackspace) // after Enter: must not touch the text
	settleFrames(u.ctx, u.build)
	if u.value != "oldX" {
		t.Fatalf("AddText/AddKey: value = %q, want %q", u.value, "oldX")
	}
	if len(u.ctx.Input.Keys) != 0 || u.ctx.Input.Text != "" {
		t.Fatalf("input was not reset after the frames")
	}
	// Hosts that still set the fields directly get keys first, then text.
	v := newTextUI("old", 20)
	v.ctx.Input.Keys = append(v.ctx.Input.Keys, KeyBackspace)
	v.ctx.Input.Text = "XY"
	v.build()
	if v.value != "olXY" {
		t.Fatalf("direct fields: value = %q, want %q", v.value, "olXY")
	}
	// Mixing the two styles in one frame falls back to keys first as well,
	// rather than applying part of the input twice or not at all.
	w := newTextUI("old", 20)
	w.ctx.Input.AddText("A")
	w.ctx.Input.Text += "B"
	w.ctx.Input.Keys = append(w.ctx.Input.Keys, KeyBackspace)
	w.build()
	if w.value != "olAB" {
		t.Fatalf("mixed: value = %q, want %q", w.value, "olAB")
	}
}

// The pointer position that arrives with the release is part of the drag.
func TestDragUsesThePointerPositionOfTheReleaseFrame(t *testing.T) {
	ctx := New(WithScreenSize(101, 12))
	val := 0.0
	var committed []float64
	var panel Rect
	build := func() {
		runFrame(ctx, func() {
			ctx.SliderFloat("##s", &val, 0, 100, "")
			if ctx.IsItemDeactivatedAfterEdit() {
				committed = append(committed, val)
			}
			ctx.BeginPanel("P", NewRect(0, 2, 20, 6))
			panel = ctx.panelStack[len(ctx.panelStack)-1].bounds
			ctx.EndPanel()
		})
	}
	build()
	press(ctx, 10, 0)
	build()
	// Motion to 70 and the release both arrive before the next frame.
	release(ctx, 70, 0)
	build()
	build()
	if val != 70 || len(committed) != 1 || committed[0] != 70 {
		t.Fatalf("val=%v committed=%v, want 70 and [70]", val, committed)
	}

	// The same for a panel dragged by its title bar.
	press(ctx, 8, 2)
	build()
	release(ctx, 18, 5)
	build()
	build()
	if panel.X != 10 || panel.Y != 5 {
		t.Fatalf("panel at (%d,%d) after a drag released at its end point, want (10,5)", panel.X, panel.Y)
	}
}

func TestBatchedInputAfterTabGoesToTheNextField(t *testing.T) {
	typ := func(r rune) tea.Msg { return tea.KeyPressMsg{Code: r, Text: string(r)} }
	tab := tea.KeyPressMsg{Code: tea.KeyTab}
	shiftTab := tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	for _, tc := range []struct {
		name          string
		msgs          []tea.Msg
		a, b, c       string
		frames        int
		commitA, comB int
	}{
		{"A Tab B", []tea.Msg{typ('A'), tab, typ('B')}, "A", "B", "", 2, 1, 0},
		{"A Tab B Tab C", []tea.Msg{typ('A'), tab, typ('B'), tab, typ('C')}, "A", "B", "C", 3, 1, 1},
		{"Tab Tab X", []tea.Msg{tab, tab, typ('X')}, "", "", "X", 3, 0, 0},
		{"A Tab B ShiftTab C", []tea.Msg{typ('A'), tab, typ('B'), shiftTab, typ('C')}, "AC", "B", "", 3, 1, 1},
		{"trailing Tab", []tea.Msg{typ('A'), tab}, "A", "", "", 2, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := New(WithScreenSize(40, 6))
			var a, b, c string
			commitA, commitB := 0, 0
			build := func() {
				runFrame(ctx, func() {
					ctx.TextInput("##a", &a, 20)
					if ctx.IsItemDeactivatedAfterEdit() {
						commitA++
					}
					ctx.TextInput("##b", &b, 20)
					if ctx.IsItemDeactivatedAfterEdit() {
						commitB++
					}
					ctx.TextInput("##c", &c, 20)
				})
			}
			build()
			_, id := ctx.GetID("##a")
			ctx.SetFocus(id)
			build()
			for _, m := range tc.msgs {
				ctx.ProcessInput(m)
			}
			// One frame per focus move: input after a Tab waits for the
			// frame in which the next widget has focus.
			frames := 0
			for {
				build()
				frames++
				if !ctx.HasPendingInput() || frames > 10 {
					break
				}
			}
			if frames != tc.frames {
				t.Errorf("took %d frames, want %d", frames, tc.frames)
			}
			// No extra frame here: a host that builds frames only while
			// HasPendingInput is true must already have seen every commit.
			if a != tc.a || b != tc.b || c != tc.c {
				t.Fatalf("fields = %q %q %q, want %q %q %q", a, b, c, tc.a, tc.b, tc.c)
			}
			if commitA != tc.commitA || commitB != tc.comB {
				t.Errorf("commits a=%d b=%d, want %d and %d", commitA, commitB, tc.commitA, tc.comB)
			}
		})
	}
}

func TestDirectlyWrittenInputIsNotSplitAtTab(t *testing.T) {
	// Without arrival order there is nothing to split on; behave as before.
	ctx := New(WithScreenSize(40, 6))
	var a, b string
	build := func() {
		runFrame(ctx, func() {
			ctx.TextInput("##a", &a, 20)
			ctx.TextInput("##b", &b, 20)
		})
	}
	build()
	_, id := ctx.GetID("##a")
	ctx.SetFocus(id)
	build()
	ctx.Input.Keys = append(ctx.Input.Keys, KeyTab)
	ctx.Input.Text = "AB"
	build()
	if len(ctx.Input.held) > 0 || ctx.Input.carried {
		t.Fatalf("directly written input was held back")
	}
	build()
	if a != "AB" || b != "" {
		t.Fatalf("fields = %q %q, want %q and empty", a, b, "AB")
	}
}

func TestSingleFrameClickReportsFullLifecycle(t *testing.T) {
	oneFrameClick := func(ctx *Context, x, y int) {
		ctx.Input.SetMousePos(x, y)
		ctx.Input.MousePressed, ctx.Input.MouseReleased, ctx.Input.MouseDown = true, true, false
	}
	on, tab, sel := false, 0, 0
	for _, tc := range []struct {
		name      string
		draw      func(ctx *Context) bool
		x, y      int
		wantEdit  bool
		wantValue func() bool
	}{
		{"Checkbox", func(ctx *Context) bool { return ctx.Checkbox("On", &on) }, 1, 0, true, func() bool { return on }},
		{"Button", func(ctx *Context) bool { return ctx.Button("Go") }, 1, 0, false, func() bool { return true }},
		{"TabBar", func(ctx *Context) bool { return ctx.TabBar("t", &tab, []string{"One", "Two"}) }, 9, 0, true, func() bool { return tab == 1 }},
		{"Combo", func(ctx *Context) bool { return ctx.Combo("##c", &sel, []string{"x", "y"}) }, 8, 0, true, func() bool { return sel == 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := New(WithScreenSize(40, 4), WithTheme(HUDTheme()))
			var got lifecycle
			var result bool
			build := func() {
				runFrame(ctx, func() {
					result = tc.draw(ctx)
					got = queryLifecycle(ctx)
				})
			}
			build()
			oneFrameClick(ctx, tc.x, tc.y)
			build()
			if !result || !tc.wantValue() {
				t.Fatalf("one-frame click did not act (result=%v)", result)
			}
			want := lifecycle{activated: true, deactivated: true, edited: tc.wantEdit, afterEdit: tc.wantEdit}
			if got != want {
				t.Fatalf("one-frame click lifecycle = %+v, want %+v", got, want)
			}
			build()
			if got != (lifecycle{}) {
				t.Fatalf("frame after = %+v, want nothing", got)
			}
			// A one-frame click somewhere else reports nothing for this widget.
			oneFrameClick(ctx, 35, 3)
			build()
			if got != (lifecycle{}) {
				t.Fatalf("click elsewhere reported %+v", got)
			}
		})
	}
}

// Pointer events carry their own positions. Motion that arrives after a
// release, or after a press, in the same frame must not move where the
// release or press happened.
func TestReleasePositionIsNotOverwrittenByLaterMotion(t *testing.T) {
	ctx := New(WithScreenSize(101, 6), WithTheme(HUDTheme()))
	val := 0.0
	clicks := 0
	var committed []float64
	build := func() {
		runFrame(ctx, func() {
			ctx.SliderFloat("##s", &val, 0, 100, "")
			if ctx.IsItemDeactivatedAfterEdit() {
				committed = append(committed, val)
			}
			if ctx.ButtonSized("Go", 10, 1) {
				clicks++
			}
		})
	}
	build()
	ctx.ProcessInput(tea.MouseClickMsg{X: 10, Y: 0, Button: tea.MouseLeft})
	build()
	ctx.ProcessInput(tea.MouseMotionMsg{X: 40, Y: 0, Button: tea.MouseLeft})
	ctx.ProcessInput(tea.MouseReleaseMsg{X: 70, Y: 0, Button: tea.MouseLeft})
	ctx.ProcessInput(tea.MouseMotionMsg{X: 95, Y: 3})
	settleFrames(ctx, build)
	if val != 70 || len(committed) != 1 || committed[0] != 70 {
		t.Fatalf("val=%v committed=%v, want 70 and [70]", val, committed)
	}

	// A button released on, with the pointer then moving off before the frame.
	ctx.ProcessInput(tea.MouseClickMsg{X: 2, Y: 1, Button: tea.MouseLeft})
	build()
	ctx.ProcessInput(tea.MouseReleaseMsg{X: 2, Y: 1, Button: tea.MouseLeft})
	ctx.ProcessInput(tea.MouseMotionMsg{X: 60, Y: 4})
	settleFrames(ctx, build)
	if clicks != 1 {
		t.Fatalf("release on the button followed by motion away: clicks=%d, want 1", clicks)
	}
	// And the reverse: released off the button, then moved back onto it.
	ctx.ProcessInput(tea.MouseClickMsg{X: 2, Y: 1, Button: tea.MouseLeft})
	build()
	ctx.ProcessInput(tea.MouseReleaseMsg{X: 60, Y: 4, Button: tea.MouseLeft})
	ctx.ProcessInput(tea.MouseMotionMsg{X: 2, Y: 1})
	settleFrames(ctx, build)
	if clicks != 1 {
		t.Fatalf("release off the button followed by motion onto it: clicks=%d, want still 1", clicks)
	}
	// The next frame hovers where the pointer really is.
	build()
	if ctx.Input.MouseX != 2 || ctx.Input.MouseY != 1 {
		t.Fatalf("pointer position lost: (%d,%d)", ctx.Input.MouseX, ctx.Input.MouseY)
	}
}

func TestPressPositionIsNotOverwrittenByLaterMotion(t *testing.T) {
	ctx := New(WithScreenSize(101, 6), WithTheme(HUDTheme()))
	a, b := 0.0, 0.0
	clicks := 0
	build := func() {
		runFrame(ctx, func() {
			ctx.SliderFloat("##a", &a, 0, 100, "")
			ctx.SliderFloat("##b", &b, 0, 100, "")
			if ctx.ButtonSized("Go", 10, 1) {
				clicks++
			}
		})
	}
	build()
	// Press on slider a, then drag down across slider b before the frame.
	ctx.ProcessInput(tea.MouseClickMsg{X: 10, Y: 0, Button: tea.MouseLeft})
	ctx.ProcessInput(tea.MouseMotionMsg{X: 60, Y: 1, Button: tea.MouseLeft})
	settleFrames(ctx, build)
	if a != 60 || b != 0 {
		t.Fatalf("press on the first slider then motion: a=%v b=%v, want 60 and 0", a, b)
	}
	ctx.ProcessInput(tea.MouseReleaseMsg{X: 60, Y: 1, Button: tea.MouseLeft})
	build()

	// A whole click on the button followed by motion away, in one frame.
	ctx.ProcessInput(tea.MouseClickMsg{X: 2, Y: 2, Button: tea.MouseLeft})
	ctx.ProcessInput(tea.MouseReleaseMsg{X: 2, Y: 2, Button: tea.MouseLeft})
	ctx.ProcessInput(tea.MouseMotionMsg{X: 80, Y: 5})
	settleFrames(ctx, build)
	if clicks != 1 {
		t.Fatalf("click then motion away in one batch: clicks=%d, want 1", clicks)
	}

	// Hosts that set the fields directly have no event positions: current position is used.
	press(ctx, 20, 1)
	build()
	release(ctx, 30, 1)
	build()
	if b != 30 {
		t.Fatalf("directly written input: b=%v, want 30", b)
	}
}

func TestPixelReleasePositionIsKept(t *testing.T) {
	ctx := New(WithScreenSize(21, 2))
	ctx.SetPixelMouse(10, 20)
	val := 0.0
	build := func() {
		runFrame(ctx, func() { ctx.SliderFloat("##g", &val, 0, 1, "") })
	}
	build()
	ctx.ProcessInput(tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseLeft})
	build()
	ctx.ProcessInput(tea.MouseReleaseMsg{X: 107, Y: 5, Button: tea.MouseLeft})
	ctx.ProcessInput(tea.MouseMotionMsg{X: 190, Y: 30})
	settleFrames(ctx, build)
	if !near(val, 0.51) {
		t.Fatalf("pixel release at x=107 then motion: val=%v, want 0.51", val)
	}
}

func TestBatchedNavCommandsKeepTheirMeaningAcrossFrames(t *testing.T) {
	ctx := New(WithScreenSize(40, 8), WithTheme(HUDTheme()))
	focused := ""
	build := func() {
		focused = ""
		runFrame(ctx, func() {
			for _, name := range []string{"A", "B", "C"} {
				ctx.Button(name)
				if ctx.IsItemFocused() {
					focused = name
				}
			}
		})
	}
	settle := func() {
		for i := 0; i < 10; i++ {
			build()
			if !ctx.HasPendingInput() {
				break
			}
		}
		build()
	}
	build()
	ctx.Nav(NavNext)
	ctx.Nav(NavDown)
	settle()
	if focused != "B" {
		t.Fatalf("NavNext then NavDown: focus on %q, want B", focused)
	}
	ctx.Nav(NavPrev)
	ctx.Nav(NavDown)
	ctx.Nav(NavDown)
	settle()
	if focused != "C" {
		t.Fatalf("NavPrev, NavDown, NavDown: focus on %q, want C", focused)
	}
	// A plain Down key queued behind a Tab does not turn into navigation.
	ctx.ClearFocus()
	ctx.Input.AddKey(KeyTab)
	ctx.Input.AddKey(KeyDown)
	settle()
	if focused != "A" {
		t.Fatalf("Tab then a plain Down key: focus on %q, want A", focused)
	}
}

func TestHasPendingInputCoversFocusChangesAtEndFrame(t *testing.T) {
	ctx := New(WithScreenSize(40, 6))
	var a string
	commits := 0
	build := func() {
		runFrame(ctx, func() {
			ctx.TextInput("##a", &a, 20)
			if ctx.IsItemDeactivatedAfterEdit() {
				commits++
			}
			ctx.Button("Next")
		})
	}
	build()
	_, id := ctx.GetID("##a")
	ctx.SetFocus(id)
	build()
	if ctx.HasPendingInput() {
		t.Fatalf("idle context reports pending input")
	}
	ctx.ProcessInput(tea.KeyPressMsg{Code: 'A', Text: "A"})
	ctx.ProcessInput(tea.KeyPressMsg{Code: tea.KeyTab})
	frames := 0
	for {
		build()
		frames++
		if !ctx.HasPendingInput() || frames > 5 {
			break
		}
	}
	if a != "A" || commits != 1 || frames != 2 {
		t.Fatalf("A then Tab: value=%q commits=%d frames=%d, want A, 1 and 2", a, commits, frames)
	}
	// Escape also moves focus at the end of the frame.
	ctx.SetFocus(id)
	build()
	ctx.ProcessInput(tea.KeyPressMsg{Code: 'B', Text: "B"})
	build()
	if ctx.HasPendingInput() {
		t.Fatalf("typing alone reports pending input")
	}
}

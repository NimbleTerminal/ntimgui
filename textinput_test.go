// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"image"
	"image/color"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// textUI is one frame of a single focused TextInput.
type textUI struct {
	ctx     *Context
	value   string
	width   int
	rect    Rect
	curEnd  int // last column of the cursor found by cursorCol
	changed bool
	commit  bool
}

func newTextUI(value string, width int) *textUI {
	u := &textUI{ctx: New(WithScreenSize(40, 4)), value: value, width: width}
	u.build()
	_, id := u.ctx.GetID("##name")
	u.ctx.SetFocus(id)
	u.build()
	return u
}

func (u *textUI) build() {
	runFrame(u.ctx, func() {
		u.changed = u.ctx.TextInput("##name", &u.value, u.width)
		u.rect = u.ctx.LastWidgetRect
		u.commit = u.ctx.IsItemDeactivatedAfterEdit()
		u.ctx.Button("Other")
	})
}

func (u *textUI) keys(ks ...KeyCode) {
	for _, k := range ks {
		u.ctx.Input.Keys = append(u.ctx.Input.Keys, k)
		u.build()
	}
}

func (u *textUI) typ(s string) {
	u.ctx.Input.Text += s
	u.build()
}

// cursorCol returns the screen column of the cursor cell in both backends.
func (u *textUI) cursorCol(t *testing.T) int {
	t.Helper()
	u.build()
	style := u.ctx.Theme.InputFocus
	glyph := NewGlyphBackend(40, 4)
	glyph.Render(u.ctx.DrawList)
	img := NewRasterBackend(8, 16).RenderToImage(40, 4, u.ctx.DrawList)
	col := -1
	for x := u.rect.X; x < u.rect.Right(); x++ {
		inGlyph := glyph.Grid().Cell(image.Pt(x, u.rect.Y)).Style.Background == style.FG.CanvasColor()
		inRaster := img.RGBAAt(x*8, u.rect.Y*16+1) == color.RGBA(style.FG)
		if inGlyph != inRaster {
			t.Fatalf("cursor at column %d: glyph=%v raster=%v", x, inGlyph, inRaster)
		}
		if inGlyph {
			// A cursor on a wide rune covers its two cells.
			if col >= 0 && x != u.curEnd+1 {
				t.Fatalf("cursor cells are not adjacent (%d and %d)", col, x)
			}
			if col < 0 {
				col = x
			}
			u.curEnd = x
		}
	}
	return col
}

func (u *textUI) visible() string {
	glyph := NewGlyphBackend(40, 4)
	glyph.Render(u.ctx.DrawList)
	return glyphCells(glyph, u.rect.Y, u.rect.X+1, u.rect.X+u.width-1)
}

func TestTextInputEditing(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(u *textUI)
		want string
	}{
		{"type appends at end", func(u *textUI) { u.typ("!") }, "hello world!"},
		{"left then type inserts", func(u *textUI) { u.keys(KeyLeft, KeyLeft); u.typ("X") }, "hello worXld"},
		{"home then type", func(u *textUI) { u.keys(KeyHome); u.typ(">") }, ">hello world"},
		{"home end round trip", func(u *textUI) { u.keys(KeyHome, KeyEnd); u.typ("!") }, "hello world!"},
		{"right stops at end", func(u *textUI) { u.keys(KeyRight, KeyRight); u.typ("!") }, "hello world!"},
		{"left stops at start", func(u *textUI) {
			for range 20 {
				u.keys(KeyLeft)
			}
			u.typ("<")
		}, "<hello world"},
		{"backspace at cursor", func(u *textUI) { u.keys(KeyLeft, KeyBackspace) }, "hello word"},
		{"backspace at start is a no-op", func(u *textUI) { u.keys(KeyHome, KeyBackspace) }, "hello world"},
		{"delete at cursor", func(u *textUI) { u.keys(KeyHome, KeyDelete) }, "ello world"},
		{"delete at end is a no-op", func(u *textUI) { u.keys(KeyDelete) }, "hello world"},
		{"kill to end", func(u *textUI) { u.keys(KeyHome, KeyRight, KeyRight, KeyKillToEnd) }, "he"},
		{"kill to start", func(u *textUI) { u.keys(KeyLeft, KeyLeft, KeyKillToStart) }, "ld"},
		{"kill word", func(u *textUI) { u.keys(KeyKillWord) }, "hello "},
		{"kill word skips trailing spaces", func(u *textUI) { u.typ("  "); u.keys(KeyKillWord) }, "hello "},
		{"kill word mid-word", func(u *textUI) { u.keys(KeyLeft, KeyLeft, KeyKillWord) }, "hello ld"},
		{"multi-rune insert", func(u *textUI) { u.keys(KeyHome); u.typ("héllo→ ") }, "héllo→ hello world"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := newTextUI("hello world", 30)
			tc.do(u)
			if u.value != tc.want {
				t.Fatalf("value = %q, want %q", u.value, tc.want)
			}
		})
	}
}

func TestTextInputCursorRendersInBothBackends(t *testing.T) {
	u := newTextUI("hello", 20)
	// Field text starts one cell inside the field.
	if got := u.cursorCol(t); got != u.rect.X+1+5 {
		t.Fatalf("cursor column at end = %d, want %d", got, u.rect.X+6)
	}
	u.keys(KeyLeft, KeyLeft)
	if got := u.cursorCol(t); got != u.rect.X+1+3 {
		t.Fatalf("cursor column after two Lefts = %d, want %d", got, u.rect.X+4)
	}
	if got := u.visible()[:5]; got != "hello" {
		t.Fatalf("text shifted by the cursor: %q", got)
	}
	u.keys(KeyHome)
	if got := u.cursorCol(t); got != u.rect.X+1 {
		t.Fatalf("cursor column at home = %d, want %d", got, u.rect.X+1)
	}
	// Wide runes advance the cursor by two cells.
	w := newTextUI("日本", 20)
	if got := w.cursorCol(t); got != w.rect.X+1+4 {
		t.Fatalf("cursor column after two wide runes = %d, want %d", got, w.rect.X+5)
	}
	// Without focus there is no cursor.
	u.ctx.ClearFocus()
	if got := u.cursorCol(t); got != -1 {
		t.Fatalf("unfocused field shows a cursor at column %d", got)
	}
}

func TestTextInputScrollsToKeepCursorVisible(t *testing.T) {
	u := newTextUI("", 10) // 8 visible cells
	u.typ("abcdefghijklmnop")
	if got := u.visible(); got != "jklmnop " {
		t.Fatalf("at end the field shows %q, want %q", got, "jklmnop ")
	}
	if got := u.cursorCol(t); got != u.rect.X+1+7 {
		t.Fatalf("cursor column = %d, want the last visible cell %d", got, u.rect.X+8)
	}
	u.keys(KeyHome)
	if got := u.visible(); got != "abcdefgh" {
		t.Fatalf("at home the field shows %q", got)
	}
	for range 9 {
		u.keys(KeyRight)
	}
	if got := u.visible(); got != "cdefghij" {
		t.Fatalf("after moving right past the edge the field shows %q", got)
	}
	if got := u.cursorCol(t); got != u.rect.X+1+7 {
		t.Fatalf("cursor column = %d, want %d", got, u.rect.X+8)
	}
}

func TestTextInputClickPositionsCursor(t *testing.T) {
	u := newTextUI("hello world", 30)
	click(u.ctx, u.rect.X+1+2, u.rect.Y, u.build)
	u.typ("X")
	if u.value != "heXllo world" {
		t.Fatalf("after clicking the third cell, value = %q", u.value)
	}
	click(u.ctx, u.rect.X+25, u.rect.Y, u.build)
	u.typ("!")
	if u.value != "heXllo world!" {
		t.Fatalf("after clicking past the text, value = %q", u.value)
	}
}

func TestTextInputPasteAndControlKeysFromBubbleTea(t *testing.T) {
	u := newTextUI("ab", 30)
	u.ctx.ProcessInput(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	u.build()
	u.ctx.ProcessInput(tea.PasteMsg{Content: "one\r\ntwo\tthree"})
	u.build()
	if u.value != "one two threeab" {
		t.Fatalf("after Ctrl+A and paste, value = %q", u.value)
	}
	u.ctx.ProcessInput(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl})
	u.build()
	if u.value != "one two three" {
		t.Fatalf("after Ctrl+K, value = %q", u.value)
	}
	u.ctx.ProcessInput(tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl})
	u.build()
	if u.value != "one two " {
		t.Fatalf("after Ctrl+W, value = %q", u.value)
	}
	u.ctx.ProcessInput(tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
	u.ctx.ProcessInput(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	settleFrames(u.ctx, u.build)
	if u.value != "" {
		t.Fatalf("after Ctrl+E Ctrl+U, value = %q", u.value)
	}
}

func TestTextInputCommitsWhenFocusLeaves(t *testing.T) {
	u := newTextUI("abc", 20)
	u.typ("d")
	if !u.changed || u.commit {
		t.Fatalf("typing: changed=%v commit=%v, want changed without commit", u.changed, u.commit)
	}
	u.keys(KeyLeft)
	if u.commit {
		t.Fatalf("moving the cursor committed the edit")
	}
	u.keys(KeyEnter)
	if !u.commit {
		t.Fatalf("Enter did not report IsItemDeactivatedAfterEdit")
	}
	u.build()
	if u.commit {
		t.Fatalf("commit reported twice")
	}

	// Focus taken by Tab, without an edit: no commit.
	v := newTextUI("abc", 20)
	v.keys(KeyTab)
	v.build()
	if v.commit {
		t.Fatalf("leaving an unedited field reported a commit")
	}
	// Focus taken by Tab after an edit: one commit.
	e := newTextUI("abc", 20)
	e.typ("d")
	e.keys(KeyTab)
	commits := 0
	for range 3 {
		if e.commit {
			commits++
		}
		e.build()
	}
	if commits != 1 {
		t.Fatalf("edited field left by Tab reported %d commits, want 1", commits)
	}
}

func TestTextInputFollowsExternalValueChanges(t *testing.T) {
	u := newTextUI("a long value", 30)
	u.value = "x"
	u.build()
	u.typ("y")
	if u.value != "xy" {
		t.Fatalf("after the host shortened the value, typing gave %q", u.value)
	}
}

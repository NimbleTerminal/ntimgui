// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// boundaryWorld is a small UI whose whole observable outcome (values,
// actions, commit notifications, focus) is recorded, so that the same input
// can be replayed with different frame boundaries and compared.
type boundaryWorld struct {
	ctx     *Context
	f       float64
	n       int
	check   bool
	clicks  int
	a, b    string
	sel     int
	log     []string
	focused string
}

func newBoundaryWorld() *boundaryWorld {
	return &boundaryWorld{ctx: New(WithScreenSize(101, 14), WithTheme(HUDTheme())), a: "old"}
}

func (w *boundaryWorld) build() {
	ctx := w.ctx
	w.focused = ""
	note := func(name string, value any) {
		if ctx.IsItemActivated() {
			w.log = append(w.log, "activate "+name)
		}
		if ctx.IsItemDeactivatedAfterEdit() {
			w.log = append(w.log, fmt.Sprintf("commit %s=%v", name, value))
		}
		if ctx.IsItemFocused() {
			w.focused = name
		}
	}
	ctx.BeginFrame()
	ctx.SliderFloat("##f", &w.f, 0, 100, "") // row 0
	note("f", w.f)
	ctx.SliderInt("##n", &w.n, 0, 10) // row 1
	note("n", w.n)
	ctx.Checkbox("Check", &w.check) // row 2
	note("check", w.check)
	if ctx.ButtonSized("Go", 10, 1) { // row 3
		w.clicks++
		w.log = append(w.log, "click")
	}
	note("go", w.clicks)
	ctx.TextInput("##a", &w.a, 20) // row 4
	note("a", w.a)
	ctx.TextInput("##b", &w.b, 20) // row 5
	note("b", w.b)
	ctx.ListBox("List", &w.sel, []string{"p", "q", "r", "s"}, 6) // rows 6..11
	note("list", w.sel)
	ctx.EndFrame()
}

// settle builds frames for as long as the context asks for more.
func (w *boundaryWorld) settle(t *testing.T) {
	t.Helper()
	for i := 0; ; i++ {
		w.build()
		if !w.ctx.HasPendingInput() {
			return
		}
		if i > 200 {
			t.Fatalf("input never settled")
		}
	}
}

func (w *boundaryWorld) outcome() string {
	return fmt.Sprintf("f=%v n=%d check=%v clicks=%d a=%q b=%q sel=%d focus=%q\n  %s",
		w.f, w.n, w.check, w.clicks, w.a, w.b, w.sel, w.focused, strings.Join(w.log, "\n  "))
}

// play feeds msgs, building frames after each index in cuts (and at the end).
func playBoundaries(t *testing.T, msgs []tea.Msg, cuts map[int]bool) string {
	t.Helper()
	w := newBoundaryWorld()
	w.build()
	for i, m := range msgs {
		w.ctx.ProcessInput(m)
		if cuts[i] {
			w.settle(t)
		}
	}
	w.settle(t)
	w.build()
	return w.outcome()
}

func TestSameInputGivesSameResultWhateverTheFrameBoundaries(t *testing.T) {
	const L = tea.MouseLeft
	down := func(x, y int) tea.Msg { return tea.MouseClickMsg{X: x, Y: y, Button: L} }
	up := func(x, y int) tea.Msg { return tea.MouseReleaseMsg{X: x, Y: y, Button: L} }
	drag := func(x, y int) tea.Msg { return tea.MouseMotionMsg{X: x, Y: y, Button: L} }
	move := func(x, y int) tea.Msg { return tea.MouseMotionMsg{X: x, Y: y} }
	shiftDrag := func(x, y int) tea.Msg { return tea.MouseMotionMsg{X: x, Y: y, Button: L, Mod: tea.ModShift} }
	shiftUp := func(x, y int) tea.Msg { return tea.MouseReleaseMsg{X: x, Y: y, Button: L, Mod: tea.ModShift} }
	wheel := func(x, y int, b tea.MouseButton) tea.Msg { return tea.MouseWheelMsg{X: x, Y: y, Button: b} }
	typ := func(s string) []tea.Msg {
		var out []tea.Msg
		for _, r := range s {
			out = append(out, tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		return out
	}
	k := func(code rune) tea.Msg { return tea.KeyPressMsg{Code: code} }
	shiftTab := tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	paste := func(s string) tea.Msg { return tea.PasteMsg{Content: s} }
	seq := func(parts ...any) []tea.Msg {
		var out []tea.Msg
		for _, p := range parts {
			switch v := p.(type) {
			case []tea.Msg:
				out = append(out, v...)
			case tea.Msg:
				out = append(out, v)
			}
		}
		return out
	}

	scenarios := []struct {
		name string
		msgs []tea.Msg
		want string // a fragment the outcome must contain, as a sanity check
	}{
		{"button click", seq(down(2, 3), up(2, 3)), "clicks=1"},
		{"press on button, release off", seq(down(2, 3), up(50, 9)), "clicks=0"},
		{"press off button, release on", seq(down(50, 9), up(2, 3)), "clicks=0"},
		{"click then pointer leaves", seq(down(2, 3), up(2, 3), move(80, 12)), "clicks=1"},
		{"two clicks", seq(down(2, 3), up(2, 3), down(3, 3), up(3, 3)), "clicks=2"},
		{"slider drag with late motion", seq(down(10, 0), drag(40, 0), up(70, 0), move(95, 0)), "commit f=70"},
		{"slider release carries the position", seq(down(10, 0), up(70, 0)), "commit f=70"},
		{"press on one slider, drag over another", seq(down(10, 0), drag(60, 1), up(60, 1)), "commit f=60"},
		{"shift fine drag then plain motion", seq(down(10, 0), shiftDrag(70, 0), shiftUp(70, 0), move(95, 0)), "commit f=16"},
		{"drag, then Shift goes down mid-drag", seq(down(10, 0), drag(60, 0), shiftDrag(70, 0), shiftUp(70, 0)), "commit f=61"},
		{"drag, then release with Shift", seq(down(10, 0), drag(60, 0), shiftUp(70, 0)), "commit f=61"},
		{"Shift on and off again mid-drag", seq(down(10, 0), drag(40, 0), shiftDrag(60, 0), drag(60, 0), shiftDrag(80, 0), shiftUp(80, 0)), "commit f=62"},
		{"Shift released before the button", seq(down(10, 0), shiftDrag(70, 0), drag(80, 0), up(80, 0)), "commit f=80"},
		{"back to back drags", seq(down(10, 0), up(10, 0), down(30, 0), up(30, 0)), "commit f=10\n  activate f\n  commit f=30"},
		{"checkbox twice", seq(down(1, 2), up(1, 2), down(1, 2), up(1, 2)), "check=false"},
		{"checkbox once", seq(down(1, 2), up(1, 2)), "commit check=true"},
		{"type, Tab, type", seq(down(18, 4), up(18, 4), typ("AB"), k(tea.KeyTab), typ("CD")), `a="oldAB" b="CD"`},
		{"type then click the next field and type", seq(down(18, 4), up(18, 4), typ("A"), down(3, 5), up(3, 5), typ("B")), "commit a=oldA"},
		{"paste, Backspace, Enter, Backspace", seq(down(18, 4), up(18, 4), paste("XY"), k(tea.KeyBackspace), k(tea.KeyEnter), k(tea.KeyBackspace)), `a="oldX"`},
		{"edit keys in a burst", seq(down(18, 4), up(18, 4), k(tea.KeyHome), typ("<"), k(tea.KeyEnd), k(tea.KeyBackspace), k(tea.KeyBackspace), typ(">")), `a="<o>"`},
		{"repeated arrow keys on a slider", seq(k(tea.KeyTab), k(tea.KeyTab), k(tea.KeyRight), k(tea.KeyRight), k(tea.KeyRight), k(tea.KeyLeft)), "n=2"},
		{"tab through and toggle", seq(k(tea.KeyTab), k(tea.KeyTab), k(tea.KeyTab), k(tea.KeySpace), k(tea.KeyTab), k(tea.KeyEnter)), "check=true clicks=1"},
		{"list selection by keys", seq(down(5, 8), up(5, 8), k(tea.KeyDown), k(tea.KeyDown), k(tea.KeyUp)), "sel=2"},
		{"wheel on a focused slider", seq(down(50, 0), up(50, 0), wheel(50, 0, tea.MouseWheelUp), wheel(50, 0, tea.MouseWheelUp), wheel(50, 0, tea.MouseWheelDown), wheel(50, 0, tea.MouseWheelUp)), "f=52"},
		{"space types and activates", seq(down(18, 4), up(18, 4), typ("a"), k(tea.KeySpace), typ("b"), k(tea.KeyTab), shiftTab, shiftTab, k(tea.KeySpace)), `clicks=1 a="olda b"`},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			// Reference: a frame after every single event.
			each := map[int]bool{}
			for i := range sc.msgs {
				each[i] = true
			}
			want := playBoundaries(t, sc.msgs, each)
			if !strings.Contains(want, sc.want) {
				t.Fatalf("one frame per event gives an unexpected result, want it to contain %q:\n%s", sc.want, want)
			}

			check := func(label string, cuts map[int]bool) {
				t.Helper()
				if got := playBoundaries(t, sc.msgs, cuts); got != want {
					t.Errorf("%s differs from one frame per event\n got: %s\nwant: %s", label, got, want)
				}
			}
			check("everything in one batch", nil)
			for i := range sc.msgs {
				check(fmt.Sprintf("a single frame after event %d", i), map[int]bool{i: true})
				without := map[int]bool{}
				for j := range sc.msgs {
					without[j] = j != i
				}
				check(fmt.Sprintf("no frame after event %d only", i), without)
			}
			rng := rand.New(rand.NewSource(1))
			for trial := range 25 {
				cuts := map[int]bool{}
				for i := range sc.msgs {
					cuts[i] = rng.Intn(3) == 0
				}
				check(fmt.Sprintf("random boundaries %d %v", trial, cuts), cuts)
			}
		})
	}
}

// A large backlog drains one key per frame; each frame must only look at the
// event it takes, not at everything still waiting.
func TestLargeBacklogDrainsInOrderWithoutRescanning(t *testing.T) {
	ctx := New(WithScreenSize(40, 4))
	text := ""
	build := func() {
		ctx.BeginFrame()
		ctx.TextInput("##t", &text, 30)
		ctx.EndFrame()
	}
	ctx.ProcessInput(tea.MouseClickMsg{X: 2, Y: 0, Button: tea.MouseLeft})
	ctx.ProcessInput(tea.MouseReleaseMsg{X: 2, Y: 0, Button: tea.MouseLeft})
	const n = 4000
	for i := range n {
		ctx.ProcessInput(tea.KeyPressMsg{Code: 'x', Text: "x"})
		if i%2 == 1 {
			ctx.ProcessInput(tea.KeyPressMsg{Code: tea.KeyBackspace})
		}
	}
	for frames := 0; ctx.HasPendingInput(); frames++ {
		build()
		if frames > 3*n {
			t.Fatalf("backlog never drained")
		}
	}
	build()
	if want := strings.Repeat("x", n/2); text != want {
		t.Fatalf("text has %d characters, want %d", len(text), len(want))
	}
	if cap(ctx.Input.held) > 4*n {
		t.Fatalf("queue grew to %d slots for %d events", cap(ctx.Input.held), 2*n)
	}
}

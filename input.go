// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	tea "charm.land/bubbletea/v2"
)

// KeyCode represents abstract navigation and editing keys handled by widgets.
type KeyCode uint8

const (
	KeyNone KeyCode = iota
	KeyTab
	KeyShiftTab
	KeyEnter
	KeySpace
	KeyEscape
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyBackspace
	KeyDelete
	KeyPageUp
	KeyPageDown
	// KeyKillToEnd deletes from the cursor to the end of a text field (Ctrl+K).
	KeyKillToEnd
	// KeyKillToStart deletes from the start of a text field to the cursor (Ctrl+U).
	KeyKillToStart
	// KeyKillWord deletes the word before the cursor (Ctrl+W).
	KeyKillWord
)

// InputState holds both continuous cursor state and per-frame edge events.
type InputState struct {
	// MouseX and MouseY are the current cursor coordinates in terminal cells.
	MouseX, MouseY int
	// MousePixelX and MousePixelY are optional sub-cell pixel coordinates.
	// When HasPixelPos is false, they are derived from MouseX/MouseY during hit-testing.
	MousePixelX, MousePixelY int
	HasPixelPos              bool
	// CellPixelW and CellPixelH are the cell size given with the pixel position.
	CellPixelW, CellPixelH int

	// Shift is true while the Shift modifier is held, as last reported by a
	// mouse event. Dragging a slider with Shift held moves it ten times finer.
	Shift bool

	// MouseDown is true while the primary mouse button is held down.
	MouseDown bool
	// MousePressed is true during the frame the primary mouse button was pressed.
	MousePressed bool
	// MouseReleased is true during the frame the primary mouse button was released.
	MouseReleased bool

	// WheelX and WheelY record scroll wheel ticks accumulated for this frame.
	WheelX, WheelY int

	// Keys contains navigation/action keys pressed since the last EndFrame.
	Keys []KeyCode
	// Text contains printable characters typed since the last EndFrame.
	Text string

	// OffsetX and OffsetY subtract a host viewport origin from incoming mouse coordinates.
	OffsetX, OffsetY int

	// events is this frame's keys and text in arrival order, for input that
	// came through AddKey, AddText, Nav or ProcessInput. Keys and Text alone
	// cannot say whether a Backspace came before or after a paste.
	events            []inputEvent
	evKeys, evTextLen int

	// Input is applied one step at a time. A frame takes any amount of
	// pointer motion and text, but at most one button press or release, one
	// key or one wheel tick, and nothing after it. Once a frame's input is
	// sealed that way, later events wait in held and are applied, in order,
	// for the frames that follow. The result is the same as if the host had
	// built a frame after every event, however it actually batches them.
	sealed   bool
	held     []inputEvent
	heldHead int  // held[heldHead:] is still waiting
	carried  bool // the next frame's input came out of held
	dragged  bool // this frame already has motion with the button down
}

type eventKind uint8

const (
	evKey eventKind = iota
	evText
	evMotion
	evPress
	evRelease
	evWheel
)

// inputEvent is one unit of input in arrival order.
type inputEvent struct {
	kind eventKind
	key  KeyCode
	text string
	nav  bool // key added by Context.Nav: an unused Up/Down moves focus

	// Pointer events.
	x, y         int  // cells, or pixels when cellW > 0
	cellW, cellH int  // pixel size of a cell, for pixel coordinates
	shift        bool // Shift was held
	held         bool // motion with the button down, or a release that counts
	dx, dy       int  // wheel ticks
}

// AddKey records a key press, after any input already added. ProcessInput
// and Nav use it; hosts that feed input themselves should too, so that keys
// and text are applied in the order they arrived.
func (in *InputState) AddKey(k KeyCode) {
	in.enqueue(inputEvent{kind: evKey, key: k})
}

// AddText records typed or pasted text, after any input already added.
func (in *InputState) AddText(s string) {
	if s != "" {
		in.enqueue(inputEvent{kind: evText, text: s})
	}
}

// enqueue applies ev to the input for the next frame, or holds it for a
// later one if that frame's input is already complete.
func (in *InputState) enqueue(ev inputEvent) {
	if in.sealed || in.pending() > 0 || !in.apply(ev) {
		in.held = append(in.held, ev)
	}
}

// pending is the number of events waiting for a later frame.
func (in *InputState) pending() int { return len(in.held) - in.heldHead }

// apply adds ev to this frame's input. It reports false, and seals the
// frame, when ev has to wait for the next one.
func (in *InputState) apply(ev inputEvent) bool {
	// A press ends whatever was being typed: the text goes to the widget
	// that has focus now, the press to the frame after.
	if ev.kind == evPress && in.evTextLen > 0 {
		in.sealed = true
		return false
	}
	// Shift changing in the middle of a drag switches a slider between
	// coarse and fine movement, measured from where the pointer was at that
	// moment. Motion on either side of the change must not be merged.
	if (ev.kind == evMotion || ev.kind == evRelease) && in.dragged && ev.shift != in.Shift {
		in.sealed = true
		return false
	}
	switch ev.kind {
	case evKey:
		in.Keys = append(in.Keys, ev.key)
		in.evKeys++
		in.events = append(in.events, ev)
		in.sealed = true
	case evText:
		in.Text += ev.text
		in.evTextLen += len(ev.text)
		in.events = append(in.events, ev)
	case evMotion:
		in.setPointer(ev)
		if ev.held {
			in.MouseDown = true
		}
		if in.MouseDown {
			in.dragged = true
		}
	case evPress:
		in.setPointer(ev)
		in.MousePressed = true
		in.MouseDown = true
		in.sealed = true
	case evRelease:
		in.setPointer(ev)
		if ev.held || in.MouseDown {
			in.MouseReleased = true
			in.MouseDown = false
			in.sealed = true
		}
	case evWheel:
		in.setPointer(ev)
		in.WheelX += ev.dx
		in.WheelY += ev.dy
		// One tick per frame: a wheel step on a slider is an edit with its
		// own commit, and an up and a down must not cancel unseen.
		in.sealed = true
	}
	return true
}

func (in *InputState) setPointer(ev inputEvent) {
	in.Shift = ev.shift
	if ev.cellW > 0 && ev.cellH > 0 {
		in.SetMousePixelPos(ev.x, ev.y, ev.cellW, ev.cellH)
		return
	}
	in.SetMousePos(ev.x, ev.y)
}

// ordered returns this frame's keys and text in arrival order. It reports
// false when Keys or Text were also written directly, in which case the
// order is unknown and callers fall back to keys first, then text.
func (in *InputState) ordered() ([]inputEvent, bool) {
	return in.events, in.evKeys == len(in.Keys) && in.evTextLen == len(in.Text)
}

// ResetFrame clears one-shot per-frame edge transitions while preserving
// continuous cursor position and button-down state, then applies as much
// held input as the next frame can take.
func (in *InputState) ResetFrame() {
	in.MousePressed = false
	in.MouseReleased = false
	in.WheelX = 0
	in.WheelY = 0
	in.Keys = in.Keys[:0]
	in.Text = ""
	in.events = in.events[:0]
	in.evKeys, in.evTextLen = 0, 0
	in.sealed = false
	in.dragged = false

	in.carried = in.pending() > 0
	for in.pending() > 0 && !in.sealed && in.apply(in.held[in.heldHead]) {
		in.held[in.heldHead] = inputEvent{} // drop the text reference
		in.heldHead++
	}
	switch {
	case in.pending() == 0:
		in.held, in.heldHead = in.held[:0], 0
	case in.heldHead > len(in.held)/2:
		// Keep the backing array from growing while a host feeds events
		// faster than frames use them.
		n := copy(in.held, in.held[in.heldHead:])
		clear(in.held[n:])
		in.held, in.heldHead = in.held[:n], 0
	}
}

// navQueued reports whether this frame's input includes a Nav Up/Down.
func (in *InputState) navQueued() bool {
	for _, ev := range in.events {
		if ev.nav {
			return true
		}
	}
	return false
}

// KeyPressed reports whether k was pressed during the current frame.
func (in *InputState) KeyPressed(k KeyCode) bool {
	for _, pressed := range in.Keys {
		if pressed == k {
			return true
		}
	}
	return false
}

// SetMousePos updates the cursor position in terminal cell coordinates.
func (in *InputState) SetMousePos(x, y int) {
	in.MouseX = x - in.OffsetX
	in.MouseY = y - in.OffsetY
	in.HasPixelPos = false
}

// dragCellX returns the pointer X position in fractional cells: sub-cell
// precise when a pixel position is known, otherwise the centre of the cell.
func (in *InputState) dragCellX() float64 {
	if in.HasPixelPos && in.CellPixelW > 0 {
		return float64(in.MousePixelX)/float64(in.CellPixelW) - float64(in.OffsetX)
	}
	return float64(in.MouseX) + 0.5
}

// hitPos and dragPos return the pointer cell. A frame holds at most one
// button press or release, and no motion after it, so the current position
// is where that press or release happened.
func (in *InputState) hitPos() (x, y int)  { return in.MouseX, in.MouseY }
func (in *InputState) dragPos() (x, y int) { return in.MouseX, in.MouseY }

// SetMousePixelPos updates the cursor from pixel coordinates and the pixel size
// of one cell. Layout and hit-testing still use the derived cell coordinates;
// continuous widgets such as SliderFloat use the sub-cell position while
// dragging. A later SetMousePos call returns to whole-cell precision.
func (in *InputState) SetMousePixelPos(px, py, cellW, cellH int) {
	in.MousePixelX = px
	in.MousePixelY = py
	in.CellPixelW, in.CellPixelH = cellW, cellH
	in.HasPixelPos = cellW > 0 && cellH > 0
	if cellW > 0 && cellH > 0 {
		in.MouseX = px/cellW - in.OffsetX
		in.MouseY = py/cellH - in.OffsetY
	}
}

// SetPixelMouse tells ProcessInput that Bubble Tea mouse events carry pixel
// coordinates (SGR-pixel mouse mode, or a host window) for cells of
// (cellW, cellH) pixels. Pass zero to return to cell coordinates.
func (ctx *Context) SetPixelMouse(cellW, cellH int) {
	ctx.pixelMouseW, ctx.pixelMouseH = max(0, cellW), max(0, cellH)
}

// pointerEvent builds an input event from a Bubble Tea mouse event.
func (ctx *Context) pointerEvent(kind eventKind, ev tea.Mouse) inputEvent {
	return inputEvent{
		kind:  kind,
		x:     ev.X,
		y:     ev.Y,
		cellW: ctx.pixelMouseW,
		cellH: ctx.pixelMouseH,
		shift: ev.Mod&tea.ModShift != 0,
	}
}

// NavAction is a device-neutral navigation command. Hosts translate whatever
// they have (a gamepad, a remote, a custom key map) into NavActions with
// Context.Nav, so ntimgui needs no knowledge of the device.
type NavAction uint8

const (
	// NavNext and NavPrev move focus through the widgets, wrapping around.
	NavNext NavAction = iota
	NavPrev
	// NavUp and NavDown act inside the focused widget when it uses them (a
	// ListBox selection), and otherwise move focus to the previous or next
	// widget. With nothing focused they focus the last or first widget.
	NavUp
	NavDown
	// NavLeft and NavRight adjust the focused widget (sliders, selectors,
	// the text cursor).
	NavLeft
	NavRight
	// NavActivate presses the focused widget.
	NavActivate
	// NavCancel closes the topmost popup, or clears focus.
	NavCancel
)

// Nav queues a navigation command for the next frame. A gamepad typically
// maps the D-pad to NavUp/NavDown/NavLeft/NavRight, A to NavActivate and B to
// NavCancel.
func (ctx *Context) Nav(action NavAction) {
	var k KeyCode
	switch action {
	case NavNext:
		k = KeyTab
	case NavPrev:
		k = KeyShiftTab
	case NavUp:
		ctx.Input.enqueue(inputEvent{kind: evKey, key: KeyUp, nav: true})
		return
	case NavDown:
		ctx.Input.enqueue(inputEvent{kind: evKey, key: KeyDown, nav: true})
		return
	case NavLeft:
		k = KeyLeft
	case NavRight:
		k = KeyRight
	case NavActivate:
		k = KeyEnter
	case NavCancel:
		k = KeyEscape
	default:
		return
	}
	ctx.Input.AddKey(k)
}

// SetArrowKeyNavigation controls whether Up and Down arrow keys that the
// focused widget does not use move keyboard focus to the previous or next
// widget. It is off by default, because hosts often use the arrow keys for
// their own controls; it is always on inside popups and for Nav commands.
func (ctx *Context) SetArrowKeyNavigation(on bool) {
	ctx.arrowNav = on
}

// ProcessInput translates a Bubble Tea v2 message into InputState mutations.
// It returns true if msg was a recognized input or window-size event.
func (ctx *Context) ProcessInput(msg tea.Msg) bool {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		if m.Width > 0 && m.Height > 0 {
			ctx.SetScreenSize(m.Width, m.Height)
		}
		return true

	case tea.MouseClickMsg:
		ev := m.Mouse()
		if ev.Button == tea.MouseLeft {
			ctx.Input.enqueue(ctx.pointerEvent(evPress, ev))
		} else {
			ctx.Input.enqueue(ctx.pointerEvent(evMotion, ev))
		}
		return true

	case tea.MouseMotionMsg:
		ev := m.Mouse()
		e := ctx.pointerEvent(evMotion, ev)
		e.held = ev.Button == tea.MouseLeft
		ctx.Input.enqueue(e)
		return true

	case tea.MouseReleaseMsg:
		ev := m.Mouse()
		e := ctx.pointerEvent(evRelease, ev)
		// Some terminals report a release without naming the button.
		e.held = ev.Button == tea.MouseLeft || ev.Button == tea.MouseNone
		ctx.Input.enqueue(e)
		return true

	case tea.MouseWheelMsg:
		ev := m.Mouse()
		e := ctx.pointerEvent(evWheel, ev)
		switch ev.Button {
		case tea.MouseWheelUp:
			e.dy = -1
		case tea.MouseWheelDown:
			e.dy = 1
		case tea.MouseWheelLeft:
			e.dx = -1
		case tea.MouseWheelRight:
			e.dx = 1
		}
		ctx.Input.enqueue(e)
		return true

	case tea.PasteMsg:
		ctx.Input.AddText(m.Content)
		return true

	case tea.KeyPressMsg:
		if m.Mod == tea.ModCtrl {
			// Readline-style editing keys for TextInput.
			switch m.Code {
			case 'a':
				ctx.Input.AddKey(KeyHome)
				return true
			case 'e':
				ctx.Input.AddKey(KeyEnd)
				return true
			case 'k':
				ctx.Input.AddKey(KeyKillToEnd)
				return true
			case 'u':
				ctx.Input.AddKey(KeyKillToStart)
				return true
			case 'w':
				ctx.Input.AddKey(KeyKillWord)
				return true
			}
		}
		switch m.Code {
		case tea.KeyTab:
			if m.Mod&tea.ModShift != 0 {
				ctx.Input.AddKey(KeyShiftTab)
			} else {
				ctx.Input.AddKey(KeyTab)
			}
		case tea.KeyEnter:
			ctx.Input.AddKey(KeyEnter)
		case tea.KeySpace:
			// The text first: the key completes the frame's input.
			ctx.Input.AddText(" ")
			ctx.Input.AddKey(KeySpace)
		case tea.KeyEscape:
			ctx.Input.AddKey(KeyEscape)
		case tea.KeyUp:
			ctx.Input.AddKey(KeyUp)
		case tea.KeyDown:
			ctx.Input.AddKey(KeyDown)
		case tea.KeyLeft:
			ctx.Input.AddKey(KeyLeft)
		case tea.KeyRight:
			ctx.Input.AddKey(KeyRight)
		case tea.KeyHome:
			ctx.Input.AddKey(KeyHome)
		case tea.KeyEnd:
			ctx.Input.AddKey(KeyEnd)
		case tea.KeyBackspace:
			ctx.Input.AddKey(KeyBackspace)
		case tea.KeyDelete:
			ctx.Input.AddKey(KeyDelete)
		case tea.KeyPgUp:
			ctx.Input.AddKey(KeyPageUp)
		case tea.KeyPgDown:
			ctx.Input.AddKey(KeyPageDown)
		default:
			if m.Text != "" {
				ctx.Input.AddText(m.Text)
			} else if m.Code >= 32 && m.Code != 127 && m.Mod == 0 {
				ctx.Input.AddText(string(m.Code))
			}
		}
		return true
	}
	return false
}

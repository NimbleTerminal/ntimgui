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

	// events records keys and text in arrival order when they are added with
	// AddKey and AddText. Keys and Text alone cannot say whether a Backspace
	// came before or after a paste in the same frame.
	events            []inputEvent
	evKeys, evTextLen int
	// held is input that arrived after a Tab in the same frame. It is queued
	// again for the next frame, when the newly focused widget can take it.
	held    []inputEvent
	carried bool // the current queue holds input carried over from held

	// pressAt and releaseAt are set by ProcessInput for this frame's press
	// and release. Hosts that write the mouse fields directly leave them
	// unset, and the current position is used instead.
	pressAt, releaseAt pointerMark
}

type inputEvent struct {
	key  KeyCode
	text string
	nav  bool // added by Context.Nav: an unused Up/Down moves focus
}

// pointerMark is the pointer position captured with a press or release
// event. Motion that arrives later in the same frame moves the pointer, but
// not where the button went down or came up.
type pointerMark struct {
	set      bool
	x, y     int
	px, py   int
	hasPixel bool
}

func (in *InputState) mark() pointerMark {
	return pointerMark{set: true, x: in.MouseX, y: in.MouseY, px: in.MousePixelX, py: in.MousePixelY, hasPixel: in.HasPixelPos}
}

// hitPos returns the cell that hit-testing uses this frame: where the button
// was pressed or released if either happened this frame and its position is
// known, otherwise where the pointer is now.
func (in *InputState) hitPos() (x, y int) {
	switch {
	case in.MousePressed && in.pressAt.set:
		return in.pressAt.x, in.pressAt.y
	case in.MouseReleased && in.releaseAt.set:
		return in.releaseAt.x, in.releaseAt.y
	}
	return in.MouseX, in.MouseY
}

// dragPos returns the cell a drag has reached this frame: where the button
// was released, if it was, otherwise where the pointer is now.
func (in *InputState) dragPos() (x, y int) {
	if in.MouseReleased && in.releaseAt.set {
		return in.releaseAt.x, in.releaseAt.y
	}
	return in.MouseX, in.MouseY
}

// AddKey records a key press for the next frame, after any input already
// added. ProcessInput and Nav use it; hosts that feed input themselves should
// too, so that keys and text arriving in one frame are applied in order.
func (in *InputState) AddKey(k KeyCode) {
	in.addEvent(inputEvent{key: k})
}

func (in *InputState) addEvent(ev inputEvent) {
	if ev.text != "" {
		in.Text += ev.text
		in.evTextLen += len(ev.text)
	} else {
		in.Keys = append(in.Keys, ev.key)
		in.evKeys++
	}
	in.events = append(in.events, ev)
}

// AddText records typed or pasted text for the next frame, after any input
// already added.
func (in *InputState) AddText(s string) {
	if s == "" {
		return
	}
	in.addEvent(inputEvent{text: s})
}

// ordered returns this frame's keys and text in arrival order. It reports
// false when Keys or Text were also written directly, in which case the
// order is unknown and callers fall back to keys first, then text.
func (in *InputState) ordered() ([]inputEvent, bool) {
	return in.events, in.evKeys == len(in.Keys) && in.evTextLen == len(in.Text)
}

// ResetFrame clears one-shot per-frame edge transitions while preserving
// continuous cursor position and button-down state.
func (in *InputState) ResetFrame() {
	in.MousePressed = false
	in.MouseReleased = false
	in.WheelX = 0
	in.WheelY = 0
	in.Keys = in.Keys[:0]
	in.Text = ""
	in.events = in.events[:0]
	in.evKeys, in.evTextLen = 0, 0

	// Input held back behind a focus move becomes the next frame's input.
	in.carried = len(in.held) > 0
	for _, ev := range in.held {
		in.addEvent(ev)
	}
	in.held = in.held[:0]
	in.pressAt, in.releaseAt = pointerMark{}, pointerMark{}
}

// holdAfterFocusMove sets aside the input that follows the first event of
// the frame that can move keyboard focus: Tab, Shift+Tab, a Nav Up/Down, or
// a plain Up/Down when arrows is set. Focus moves at the end of the frame,
// so what follows is meant for the widget focused next, and each such event
// gets a frame of its own. It only applies when the arrival order is known.
func (in *InputState) holdAfterFocusMove(arrows bool) {
	events, ok := in.ordered()
	if !ok {
		return
	}
	keys, textLen := 0, 0
	for i, ev := range events {
		if ev.text != "" {
			textLen += len(ev.text)
			continue
		}
		keys++
		moves := ev.key == KeyTab || ev.key == KeyShiftTab ||
			(ev.key == KeyUp || ev.key == KeyDown) && (ev.nav || arrows)
		if moves && i+1 < len(events) {
			in.held = append(in.held[:0], events[i+1:]...)
			in.events = events[:i+1]
			in.Keys = in.Keys[:keys]
			in.Text = in.Text[:textLen]
			in.evKeys, in.evTextLen = keys, textLen
			return
		}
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

// dragCellX returns the X position a drag has reached, in fractional cells:
// sub-cell precise when a pixel position is known, otherwise the centre of
// the cell. On a release frame it is where the button came up.
func (in *InputState) dragCellX() float64 {
	px, hasPixel, x := in.MousePixelX, in.HasPixelPos, in.MouseX
	if in.MouseReleased && in.releaseAt.set {
		px, hasPixel, x = in.releaseAt.px, in.releaseAt.hasPixel, in.releaseAt.x
	}
	if hasPixel && in.CellPixelW > 0 {
		return float64(px)/float64(in.CellPixelW) - float64(in.OffsetX)
	}
	return float64(x) + 0.5
}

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

func (ctx *Context) setMouse(ev tea.Mouse) {
	ctx.Input.Shift = ev.Mod&tea.ModShift != 0
	if ctx.pixelMouseW > 0 && ctx.pixelMouseH > 0 {
		ctx.Input.SetMousePixelPos(ev.X, ev.Y, ctx.pixelMouseW, ctx.pixelMouseH)
		return
	}
	ctx.Input.SetMousePos(ev.X, ev.Y)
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
		ctx.Input.addEvent(inputEvent{key: KeyUp, nav: true})
		return
	case NavDown:
		ctx.Input.addEvent(inputEvent{key: KeyDown, nav: true})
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
		ctx.setMouse(ev)
		if ev.Button == tea.MouseLeft {
			if !ctx.Input.MousePressed {
				ctx.Input.pressAt = ctx.Input.mark()
			}
			ctx.Input.MousePressed = true
			ctx.Input.MouseDown = true
		}
		return true

	case tea.MouseMotionMsg:
		ev := m.Mouse()
		ctx.setMouse(ev)
		if ev.Button == tea.MouseLeft {
			ctx.Input.MouseDown = true
		}
		return true

	case tea.MouseReleaseMsg:
		ev := m.Mouse()
		ctx.setMouse(ev)
		if ev.Button == tea.MouseLeft || ev.Button == tea.MouseNone || ctx.Input.MouseDown {
			ctx.Input.releaseAt = ctx.Input.mark()
			ctx.Input.MouseReleased = true
			ctx.Input.MouseDown = false
		}
		return true

	case tea.MouseWheelMsg:
		ev := m.Mouse()
		ctx.setMouse(ev)
		switch ev.Button {
		case tea.MouseWheelUp:
			ctx.Input.WheelY--
		case tea.MouseWheelDown:
			ctx.Input.WheelY++
		case tea.MouseWheelLeft:
			ctx.Input.WheelX--
		case tea.MouseWheelRight:
			ctx.Input.WheelX++
		}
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
			ctx.Input.AddKey(KeySpace)
			ctx.Input.AddText(" ")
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

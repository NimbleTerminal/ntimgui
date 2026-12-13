// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import "slices"

// Option configures a Context at construction time.
type Option func(*Context)

// WithScreenSize sets the initial terminal grid dimensions in cells.
func WithScreenSize(width, height int) Option {
	return func(ctx *Context) {
		ctx.SetScreenSize(width, height)
	}
}

// WithTheme configures the visual Theme for the Context.
func WithTheme(theme Theme) Option {
	return func(ctx *Context) {
		ctx.Theme = theme
	}
}

// Context manages immediate-mode UI state, layout evaluation, and DrawList generation.
type Context struct {
	Input    InputState
	Theme    Theme
	DrawList *DrawList
	Storage  *Storage

	// Hot is the ID of the widget under the cursor during the current frame.
	Hot ID
	// Active is the ID of the widget currently being interacted with across frames.
	Active ID
	// Focus is the ID of the widget currently receiving keyboard focus.
	Focus ID

	// LastWidgetID and LastWidgetRect describe the most recently evaluated widget.
	LastWidgetID   ID
	LastWidgetRect Rect

	screenW, screenH int
	inFrame          bool
	idStack          []ID
	layoutStack      []LayoutScope
	panelStack       []panelFrame
	childStack       []childFrame
	hitRegions       []Rect
	focusOrder       []ID
	editingText      bool

	// Item lifecycle tracking for IsItemActivated and friends.
	lastFrameActive        ID   // Active as the previous frame's widgets left it
	activeEdited           ID   // the Active widget, once it has been edited during this activation
	prevEdited             bool // lastFrameActive was edited during its activation
	editedThisFrame        ID   // widget whose value changed this frame
	commitThisFrame        ID   // widget forcing IsItemDeactivatedAfterEdit this frame
	noAutoCommit           ID   // widget whose edit this frame is committed later (TextInput)
	mouseMoved             bool // the cursor changed cell since the previous frame
	prevMouseX, prevMouseY int

	strCache      map[strKey]strVal // strings reused across frames
	panelCfg      PanelConfig       // scratch, so options do not force an allocation
	staticHovered bool              // mouse is over the last non-interactive widget

	// Popups.
	frame          uint64
	openPopups     []popupState
	popupStack     []popupFrame
	popupDismissed bool // a press outside dismissed the popups this frame
	escapeUsed     bool // a widget consumed this frame's Escape
	cancelActive   bool // a popup opened: end any drag at the next BeginFrame
	grabFocus      bool // the next focusable widget takes keyboard focus
	inMenuBar      bool
	menuBarRect    Rect

	// Scrolling.
	wheelUsed                bool // a scroll region or list consumed this frame's wheel
	pageKeyUsed              bool // a scroll region consumed this frame's PageUp/PageDown
	upDownUsed               bool // a widget consumed this frame's Up/Down
	navArrows                bool // this frame's input has a Nav Up/Down: unused Up/Down move focus
	focusMoved               bool // keyboard focus changed during the last frame
	focusAtBegin             ID
	arrowNav                 bool // SetArrowKeyNavigation
	pixelMouseW, pixelMouseH int  // SetPixelMouse
	focusIndex               int  // index in focusOrder of the focused widget, or -1
	focusRect                Rect // rectangle of the focused widget this frame
	revealFocus              bool // focus moved by keyboard last frame; scroll it into view
	focusByKey               bool // set at EndFrame to request revealFocus next frame
}

// New constructs a new immediate-mode UI Context.
func New(opts ...Option) *Context {
	ctx := &Context{
		Theme:   DefaultTheme(),
		Storage: newStorage(),
		screenW: 80,
		screenH: 24,
	}
	ctx.DrawList = NewDrawList(ctx)
	for _, opt := range opts {
		if opt != nil {
			opt(ctx)
		}
	}
	return ctx
}

// Bounds returns the root screen rectangle in terminal cell units.
func (ctx *Context) Bounds() Rect {
	return Rect{X: 0, Y: 0, W: ctx.screenW, H: ctx.screenH}
}

// SetScreenSize updates the root screen dimensions in terminal cell units.
func (ctx *Context) SetScreenSize(width, height int) {
	if width > 0 {
		ctx.screenW = width
	}
	if height > 0 {
		ctx.screenH = height
	}
}

// ScreenSize returns the current screen dimensions in terminal cell units.
func (ctx *Context) ScreenSize() (width, height int) {
	return ctx.screenW, ctx.screenH
}

// BeginFrame resets per-frame layout, DrawList, and Hot state before widget declarations.
func (ctx *Context) BeginFrame() {
	ctx.inFrame = true
	ctx.frame++
	ctx.navArrows = ctx.Input.navQueued()
	ctx.focusAtBegin = ctx.Focus
	ctx.escapeUsed = false
	ctx.grabFocus = false
	ctx.inMenuBar = false
	ctx.beginFramePopups()
	ctx.Hot = 0
	ctx.LastWidgetID = 0
	ctx.LastWidgetRect = Rect{}
	ctx.editingText = false
	ctx.editedThisFrame = 0
	ctx.commitThisFrame = 0
	ctx.noAutoCommit = 0
	ctx.mouseMoved = ctx.frame > 1 && (ctx.Input.MouseX != ctx.prevMouseX || ctx.Input.MouseY != ctx.prevMouseY)
	ctx.staticHovered = false
	ctx.wheelUsed = false
	ctx.pageKeyUsed = false
	ctx.upDownUsed = false
	ctx.focusIndex = -1
	ctx.focusRect = Rect{}
	ctx.revealFocus = ctx.focusByKey
	ctx.focusByKey = false
	ctx.childStack = ctx.childStack[:0]
	ctx.idStack = append(ctx.idStack[:0], ID(fnvOffset64))
	ctx.layoutStack = ctx.layoutStack[:0]
	ctx.panelStack = ctx.panelStack[:0]
	ctx.hitRegions = ctx.hitRegions[:0]
	ctx.focusOrder = ctx.focusOrder[:0]

	root := ctx.Bounds()
	ctx.DrawList.Reset(root)
	ctx.PushLayout(root, FlowVertical, 1, 0)
}

// EndFrame finalizes focus navigation, clears released active states, and resets
// one-shot input edge flags for the next frame.
func (ctx *Context) EndFrame() {
	if !ctx.inFrame {
		return
	}
	ctx.inFrame = false

	// Close any unclosed child regions and panels gracefully.
	for len(ctx.childStack) > 0 {
		ctx.EndChild()
	}
	for len(ctx.panelStack) > 0 {
		ctx.EndPanel()
	}

	// Handle Tab / Shift+Tab focus cycling across focusable widgets declared this frame.
	if ctx.inMenuBar {
		ctx.EndMainMenuBar()
	}
	if len(ctx.focusOrder) > 0 {
		before := ctx.Focus
		defer func() { ctx.focusByKey = ctx.focusByKey || ctx.Focus != before && ctx.Focus != 0 }()
		if ctx.Input.KeyPressed(KeyTab) {
			idx := slices.Index(ctx.focusOrder, ctx.Focus)
			if idx < 0 || idx+1 >= len(ctx.focusOrder) {
				ctx.Focus = ctx.focusOrder[0]
			} else {
				ctx.Focus = ctx.focusOrder[idx+1]
			}
		} else if ctx.Input.KeyPressed(KeyShiftTab) {
			idx := slices.Index(ctx.focusOrder, ctx.Focus)
			if idx <= 0 {
				ctx.Focus = ctx.focusOrder[len(ctx.focusOrder)-1]
			} else {
				ctx.Focus = ctx.focusOrder[idx-1]
			}
		} else if ctx.arrowsMoveFocus() && !ctx.upDownUsed {
			// Up/Down that no widget used walk the focus order without wrapping.
			idx := slices.Index(ctx.focusOrder, ctx.Focus)
			last := len(ctx.focusOrder) - 1
			if ctx.Input.KeyPressed(KeyDown) {
				ctx.Focus = ctx.focusOrder[min(idx+1, last)]
			} else if ctx.Input.KeyPressed(KeyUp) {
				if idx < 0 {
					idx = last + 1
				}
				ctx.Focus = ctx.focusOrder[max(idx-1, 0)]
			}
		}
	}
	if ctx.Input.KeyPressed(KeyEscape) || (ctx.Input.MousePressed && ctx.Hot == 0) {
		ctx.Focus = 0
		ctx.editingText = false
	}
	ctx.endFramePopups()

	// A released widget reported its deactivation during this frame, while
	// it was still Active. Anything left Active carries into the next frame.
	if ctx.activeEdited != ctx.Active {
		ctx.activeEdited = 0
	}
	if ctx.activeEnds() {
		ctx.Active = 0
		ctx.activeEdited = 0
	}
	ctx.lastFrameActive = ctx.Active
	ctx.prevEdited = ctx.Active != 0 && ctx.activeEdited == ctx.Active
	ctx.prevMouseX, ctx.prevMouseY = ctx.Input.MouseX, ctx.Input.MouseY

	// Focus that moved during the frame (a click) or at its end (Tab) is
	// drawn, and reported by the widget that lost it, on the next frame.
	ctx.focusMoved = ctx.Focus != ctx.focusAtBegin
	ctx.Input.ResetFrame()
}

// PushID hashes s with the current ID seed and pushes it onto the ID stack.
func (ctx *Context) PushID(s string) {
	seed := ctx.currentSeed()
	ctx.idStack = append(ctx.idStack, hashString(seed, s))
}

// PushIDInt hashes i with the current ID seed and pushes it onto the ID stack.
func (ctx *Context) PushIDInt(i int) {
	seed := ctx.currentSeed()
	ctx.idStack = append(ctx.idStack, hashInt(seed, i))
}

// PopID removes the top seed from the ID stack.
func (ctx *Context) PopID() {
	if len(ctx.idStack) > 1 {
		ctx.idStack = ctx.idStack[:len(ctx.idStack)-1]
	}
}

func (ctx *Context) currentSeed() ID {
	if len(ctx.idStack) == 0 {
		return ID(fnvOffset64)
	}
	return ctx.idStack[len(ctx.idStack)-1]
}

// GetID computes a widget ID for label within the current ID stack scope and
// returns both the stripped display label and the hashed ID.
func (ctx *Context) GetID(label string) (display string, id ID) {
	display, hashKey := ParseLabel(label)
	return display, hashString(ctx.currentSeed(), hashKey)
}

// SetFocus explicitly assigns keyboard focus to id.
func (ctx *Context) SetFocus(id ID) {
	ctx.Focus = id
}

// ClearFocus removes keyboard focus from all widgets.
func (ctx *Context) ClearFocus() {
	ctx.Focus = 0
}

// IsItemHovered reports whether the mouse is over the most recently declared
// widget. Interactive widgets are hovered while Hot; non-interactive widgets
// (Label, Separator, ProgressBar, KeyValue, TableRow, plots) are hovered while
// the mouse is inside their rectangle and no other widget is Active.
func (ctx *Context) IsItemHovered() bool {
	if ctx.LastWidgetID == 0 {
		return ctx.staticHovered
	}
	return ctx.Hot == ctx.LastWidgetID
}

// IsItemActivated reports whether the most recently declared widget became
// Active this frame (the mouse button went down on it).
func (ctx *Context) IsItemActivated() bool {
	id := ctx.LastWidgetID
	return id != 0 && ctx.lastFrameActive != id && (ctx.Active == id || ctx.clickedWithinFrame(id))
}

// clickedWithinFrame reports whether widget id was pressed and released in
// this one frame and has already cleared Active itself, as click widgets do.
// A widget is only Hot on a press frame if it took the press.
func (ctx *Context) clickedWithinFrame(id ID) bool {
	in := &ctx.Input
	return in.MousePressed && in.MouseReleased && ctx.Hot == id && ctx.Active != id
}

// IsItemDeactivated reports whether the most recently declared widget stopped
// being Active. It is true for exactly one frame per interaction: the frame
// in which the mouse button is released, so the widget's value can be read
// before anything else changes it. (A drag ended by a popup opening is
// reported on the following frame.)
func (ctx *Context) IsItemDeactivated() bool {
	id := ctx.LastWidgetID
	if id == 0 {
		return false
	}
	if ctx.Active == id {
		// Still marked Active, but the button is up: EndFrame will clear it.
		return ctx.activeEnds()
	}
	// A click widget clears Active itself on release; a cancelled drag was
	// cleared before this frame began.
	return ctx.lastFrameActive == id || ctx.clickedWithinFrame(id)
}

// activeEnds reports whether EndFrame will clear Active this frame.
func (ctx *Context) activeEnds() bool {
	return ctx.Input.MouseReleased || !ctx.Input.MouseDown
}

// IsItemEdited reports whether the most recently declared widget changed its
// value this frame.
func (ctx *Context) IsItemEdited() bool {
	return ctx.LastWidgetID != 0 && ctx.editedThisFrame == ctx.LastWidgetID
}

// IsItemDeactivatedAfterEdit reports whether the most recently declared widget
// finished an interaction that changed its value. Use it to commit or settle
// work that is too heavy to redo on every frame of a drag: it is true once
// when a dragged slider is released, on the release frame of a click widget,
// on each keyboard edit, and when an edited TextInput loses focus.
func (ctx *Context) IsItemDeactivatedAfterEdit() bool {
	id := ctx.LastWidgetID
	if id == 0 {
		return false
	}
	if ctx.commitThisFrame == id {
		return true
	}
	if ctx.IsItemDeactivated() {
		if ctx.Active == id {
			return ctx.activeEdited == id
		}
		if ctx.lastFrameActive == id {
			return ctx.prevEdited
		}
		// Pressed and released within this frame: only this frame's edit counts.
		return ctx.editedThisFrame == id
	}
	// An edit made without a mouse activation (keyboard) is complete at once.
	return ctx.editedThisFrame == id && ctx.Active != id && ctx.noAutoCommit != id
}

// IsItemActive reports whether the most recently declared widget is Active:
// the mouse button is held on it. It is false on the frame the button is
// released, when IsItemDeactivated reports true instead.
func (ctx *Context) IsItemActive() bool {
	return ctx.LastWidgetID != 0 && ctx.Active == ctx.LastWidgetID && !ctx.activeEnds()
}

// IsItemFocused reports whether the most recently declared widget has keyboard focus.
func (ctx *Context) IsItemFocused() bool {
	return ctx.LastWidgetID != 0 && ctx.Focus == ctx.LastWidgetID
}

// WantCaptureMouse reports whether the UI is currently interacting with or
// hovering over a widget or panel. Host applications (such as nt3d viewports)
// can check this to avoid orbiting or picking when clicking on a UI overlay.
func (ctx *Context) WantCaptureMouse() bool {
	if ctx.Hot != 0 || ctx.Active != 0 || ctx.popupDismissed {
		return true
	}
	for i := range ctx.openPopups {
		if ctx.openPopups[i].modal {
			return true
		}
	}
	mx, my := ctx.Input.MouseX, ctx.Input.MouseY
	for _, r := range ctx.hitRegions {
		if r.Contains(mx, my) {
			return true
		}
	}
	return false
}

// WantCaptureKeyboard reports whether a text input widget is actively editing
// text, or a popup, modal or menu is open. Other widgets only use navigation
// keys (Tab, Space/Enter, Arrows) and do not block single-letter application
// shortcuts (like 'q' or 'g').
func (ctx *Context) WantCaptureKeyboard() bool {
	return ctx.editingText || len(ctx.openPopups) > 0
}

// HasPendingInput reports whether another frame is needed to finish handling
// the input received so far.
//
// Input is applied as if a frame were built after every event: each frame
// takes at most one button press or release and one key, and whatever
// arrived after it waits for the following frames. That keeps clicks, drags,
// commits and focus the same however a host batches its events. A frame that
// moved keyboard focus also needs a successor, where the new focus is drawn
// and an edited field that lost focus reports IsItemDeactivatedAfterEdit.
//
// A host that builds a frame per event, or renders continuously, can ignore
// this. A host that collects several events and then builds one frame should
// keep building frames while it is true.
func (ctx *Context) HasPendingInput() bool {
	return ctx.Input.carried || len(ctx.Input.held) > 0 || ctx.focusMoved
}

// arrowsMoveFocus reports whether unused Up/Down keys move keyboard focus.
func (ctx *Context) arrowsMoveFocus() bool {
	return len(ctx.openPopups) > 0 || ctx.navArrows || ctx.arrowNav
}

// markEdited records that the widget id changed its value this frame.
func (ctx *Context) markEdited(id ID) {
	ctx.editedThisFrame = id
	switch {
	case ctx.Active == id:
		ctx.activeEdited = id
	case ctx.lastFrameActive == id:
		// Edited on its release frame (a click widget).
		ctx.prevEdited = true
	}
}

// dragging reports whether widget id is being dragged this frame. A popup
// that opened earlier in the frame ends the drag at once; Active itself is
// cleared at the next BeginFrame so the widget sees a normal deactivation.
func (ctx *Context) dragging(id ID) bool {
	// The release frame counts: the pointer may have moved since the last
	// frame, and that final position is where the drag ended.
	in := &ctx.Input
	return ctx.Active == id && !ctx.cancelActive && (in.MouseDown || in.MousePressed || in.MouseReleased)
}

func (ctx *Context) registerFocusable(id ID) {
	if ctx.keyboardBlocked() {
		// A popup above this widget owns the keyboard.
		if id == ctx.Focus {
			ctx.Focus = 0
		}
		return
	}
	if ctx.grabFocus {
		ctx.grabFocus = false
		ctx.Focus = id
	}
	if id == ctx.Focus {
		ctx.focusIndex = len(ctx.focusOrder)
	}
	ctx.focusOrder = append(ctx.focusOrder, id)
}

func (ctx *Context) isMouseInRect(bounds Rect) bool {
	if ctx.mouseBlocked() {
		return false
	}
	clipped := bounds.Intersect(ctx.DrawList.CurrentClip())
	return clipped.Contains(ctx.Input.hitPos())
}

func (ctx *Context) widgetStyleFor(id ID) WidgetStyle {
	switch {
	case ctx.Active == id:
		return ctx.Theme.Active
	case ctx.Hot == id:
		return ctx.Theme.Hover
	case ctx.Focus == id:
		return ctx.Theme.Focus
	default:
		return ctx.Theme.Normal
	}
}

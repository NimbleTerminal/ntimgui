// Copyright (c) 2026 Neomantra Corp.

package ntimgui

// popupState is an open popup. Open popups form a stack that persists across
// frames: level 0 was opened from ordinary widgets, level 1 from inside the
// level 0 popup (a submenu), and so on.
type popupState struct {
	id          ID
	anchor      Point // requested top-left corner
	owner       Rect  // widget that toggles the popup; clicks on it do not dismiss
	rect        Rect  // rectangle drawn last frame
	hasRect     bool
	contentW    int // widest content seen while open
	minW        int
	modal       bool
	menu        bool // opened from the main menu bar
	closing     bool // close at EndFrame
	focusFirst  bool // opened by keyboard: focus the first widget inside
	returnFocus ID   // focus to restore when the popup closes
	openedFrame uint64
	seenFrame   uint64
	titleFrame  uint64 // frame in which a menu title was last drawn as open
	titleLayer  Layer  // that title's draw commands
	titleStart  int
	titleEnd    int
	titleInBar  bool
	drawnFrame  uint64 // frame in which EndPopup last ran
	cmdStart    int    // its command range in LayerPopup that frame
	cmdEnd      int
}

// popupFrame is a popup between its Begin and End calls.
type popupFrame struct {
	level     int
	prevLayer Layer
	boxIdx    int   // index of the popup's box command in LayerPopup
	pos       Point // corner used to lay out this frame
	wantPos   Point // corner before clamping to the screen
	center    bool
	fixedW    int
	fixedH    int
	clipped   bool
	bounds    Rect     // layout bounds
	skip      [][2]int // command ranges of nested popups
	ownerID   ID       // widget to restore as the last item at EndPopup
	ownerRect Rect
}

// PopupConfig configures a popup created with BeginPopup or BeginPopupModal.
type PopupConfig struct {
	Pos    Point
	HasPos bool
	Width  int
	Height int
	Title  string
}

// PopupOption modifies a PopupConfig.
type PopupOption func(*PopupConfig)

// WithPopupPos places the popup's top-left corner at p instead of under the
// widget that opened it (or, for a modal, the center of the screen).
func WithPopupPos(p Point) PopupOption {
	return func(cfg *PopupConfig) {
		cfg.Pos, cfg.HasPos = p, true
	}
}

// WithPopupSize fixes the popup's outer size in cells, border included. A
// dimension <= 0 is sized to fit the content.
func WithPopupSize(width, height int) PopupOption {
	return func(cfg *PopupConfig) {
		cfg.Width, cfg.Height = width, height
	}
}

// WithPopupTitle draws title in the popup's top border.
func WithPopupTitle(title string) PopupOption {
	return func(cfg *PopupConfig) {
		cfg.Title = title
	}
}

const popupMinContentW = 12

// popupClip is the clip rectangle in force while a popup's content is
// declared. A popup is laid out before its size is known and moved onto the
// screen at EndPopup, so its commands must not be culled against the screen
// where they are first placed. EndPopup replaces it with the screen.
var popupClip = Rect{X: -1 << 20, Y: -1 << 20, W: 1 << 21, H: 1 << 21}

// OpenPopup opens the popup that a later BeginPopup or BeginPopupModal call
// with the same name, in the same ID scope, will draw. The popup appears under
// the most recently declared widget, or at the mouse cursor when there is
// none. Opening a popup that is already open does nothing.
func (ctx *Context) OpenPopup(name string) {
	_, id := ctx.GetID(name)
	anchor := Point{X: ctx.Input.MouseX, Y: ctx.Input.MouseY}
	if r := ctx.LastWidgetRect; !r.Empty() {
		anchor = Point{X: r.X, Y: r.Bottom()}
	}
	ctx.openPopupAt(id, anchor, Rect{}, 0, false)
}

// IsPopupOpen reports whether the popup called name in the current ID scope is open.
func (ctx *Context) IsPopupOpen(name string) bool {
	_, id := ctx.GetID(name)
	return ctx.popupOpenAt(id) >= 0
}

// CloseCurrentPopup closes the popup being declared, and any popups opened
// from inside it, at the end of the frame.
func (ctx *Context) CloseCurrentPopup() {
	if n := len(ctx.popupStack); n > 0 {
		ctx.markPopupsClosing(ctx.popupStack[n-1].level)
	}
}

// CloseAllPopups closes every open popup at the end of the frame.
func (ctx *Context) CloseAllPopups() {
	ctx.markPopupsClosing(0)
}

func (ctx *Context) popupOpenAt(id ID) int {
	for i := range ctx.openPopups {
		if ctx.openPopups[i].id == id && !ctx.openPopups[i].closing {
			return i
		}
	}
	return -1
}

func (ctx *Context) markPopupsClosing(level int) {
	for i := max(0, level); i < len(ctx.openPopups); i++ {
		ctx.openPopups[i].closing = true
	}
}

// openPopupAt opens popup id at the nesting level of the code that is running.
func (ctx *Context) openPopupAt(id ID, anchor Point, owner Rect, minW int, menu bool) {
	level := len(ctx.popupStack)
	returnFocus := ctx.Focus
	if level < len(ctx.openPopups) {
		cur := &ctx.openPopups[level]
		if cur.id == id && !cur.closing {
			return
		}
		// Replacing a sibling (switching menus) keeps the original opener.
		returnFocus = cur.returnFocus
		// The sibling may already have been drawn this frame, if it was
		// declared before the menu that replaces it. Take it back out, so
		// the two are never on screen together.
		for i := level; i < len(ctx.openPopups); i++ {
			p := &ctx.openPopups[i]
			if p.drawnFrame == ctx.frame {
				ctx.DrawList.hide(LayerPopup, p.cmdStart, p.cmdEnd)
			}
			if p.titleFrame == ctx.frame {
				// Its title was drawn highlighted as open; draw it closed.
				if p.titleInBar {
					ctx.DrawList.restyle(p.titleLayer, p.titleStart, p.titleEnd, ctx.Theme.PanelTitle, false)
				} else {
					ctx.DrawList.restyle(p.titleLayer, p.titleStart, p.titleEnd, ctx.Theme.Text, true)
				}
			}
		}
		ctx.openPopups = ctx.openPopups[:level]
	}
	byMouse := ctx.Input.MousePressed || ctx.Input.MouseReleased || ctx.Input.MouseDown
	ctx.openPopups = append(ctx.openPopups, popupState{
		id:          id,
		anchor:      anchor,
		owner:       owner,
		minW:        minW,
		menu:        menu,
		focusFirst:  !byMouse,
		returnFocus: returnFocus,
		openedFrame: ctx.frame,
		seenFrame:   ctx.frame,
	})
	ctx.Focus = 0
	ctx.cancelActive = ctx.Active != 0
}

// closePopupsFrom removes open popups from level upward.
func (ctx *Context) closePopupsFrom(level int, restoreFocus bool) {
	if level < 0 || level >= len(ctx.openPopups) {
		return
	}
	returnFocus := ctx.openPopups[level].returnFocus
	ctx.openPopups = ctx.openPopups[:level]
	if restoreFocus {
		ctx.Focus = returnFocus
	}
}

// beginFramePopups dismisses popups for a mouse press that lands outside them.
func (ctx *Context) beginFramePopups() {
	ctx.popupStack = ctx.popupStack[:0]
	ctx.popupDismissed = false
	if ctx.cancelActive {
		// A popup opened last frame. Whatever was being dragged beneath it
		// stops here, before any widget runs, so that widget sees an ordinary
		// deactivation and reports IsItemDeactivatedAfterEdit.
		ctx.cancelActive = false
		ctx.Active = 0
	}
	if !ctx.Input.MousePressed || len(ctx.openPopups) == 0 {
		return
	}
	mx, my := ctx.Input.MouseX, ctx.Input.MouseY
	for i := len(ctx.openPopups) - 1; i >= 0; i-- {
		p := &ctx.openPopups[i]
		if p.modal || !p.hasRect || p.rect.Contains(mx, my) || p.owner.Contains(mx, my) {
			return
		}
		ctx.closePopupsFrom(i, false)
	}
	// Every popup closed. The press that dismissed them does nothing else,
	// so it cannot also click whatever was under the cursor.
	ctx.popupDismissed = true
	ctx.Input.MousePressed = false
}

// endFramePopups closes popups that asked to close, that were not declared
// this frame, or that Escape dismisses.
func (ctx *Context) endFramePopups() {
	for len(ctx.popupStack) > 0 {
		ctx.EndPopup()
	}
	for i := range ctx.openPopups {
		p := &ctx.openPopups[i]
		if p.closing {
			ctx.closePopupsFrom(i, true)
			break
		}
		if p.seenFrame != ctx.frame && p.openedFrame != ctx.frame {
			ctx.closePopupsFrom(i, false)
			break
		}
	}
	if n := len(ctx.openPopups); n > 0 && ctx.Input.KeyPressed(KeyEscape) && !ctx.escapeUsed {
		ctx.closePopupsFrom(n-1, true)
	}
}

// mouseBlocked reports whether the mouse is unavailable to the widget being
// declared because a popup above it covers the cursor, or a modal is open.
func (ctx *Context) mouseBlocked() bool {
	mx, my := ctx.Input.MouseX, ctx.Input.MouseY
	for i := len(ctx.popupStack); i < len(ctx.openPopups); i++ {
		p := &ctx.openPopups[i]
		if p.modal || (p.hasRect && p.rect.Contains(mx, my)) {
			return true
		}
	}
	return false
}

// keyboardBlocked reports whether a popup above the widget being declared is
// open. Keyboard focus belongs to the topmost popup.
func (ctx *Context) keyboardBlocked() bool {
	return len(ctx.openPopups) > len(ctx.popupStack)
}

// BeginPopup starts the popup called name if OpenPopup opened it, and returns
// whether it is open. Declare the popup's widgets and call EndPopup only when
// it returns true:
//
//	if ctx.Button("Options") {
//		ctx.OpenPopup("options")
//	}
//	if ctx.BeginPopup("options") {
//		if ctx.MenuItem("Reset", "") { ... }
//		ctx.EndPopup()
//	}
//
// A popup is drawn above all panels and widgets, whatever the declaration
// order, and is sized to its content. Widgets beneath it do not react to the
// mouse while the cursor is over it, and keyboard focus stays inside it. It
// closes on Escape, on a click outside it, or through CloseCurrentPopup.
func (ctx *Context) BeginPopup(name string, opts ...PopupOption) bool {
	_, id := ctx.GetID(name)
	return ctx.beginPopup(id, popupConfig(opts), false)
}

// BeginPopupModal is BeginPopup for a dialog that blocks everything beneath
// it: no widget outside the modal reacts to the mouse or keyboard, and
// WantCaptureMouse and WantCaptureKeyboard report true, until it closes. A
// modal is centered on the screen, shows name as its title, and closes on
// Escape or CloseCurrentPopup, but not on a click outside it.
func (ctx *Context) BeginPopupModal(name string, opts ...PopupOption) bool {
	display, id := ctx.GetID(name)
	cfg := popupConfig(opts)
	if cfg.Title == "" {
		cfg.Title = display
	}
	return ctx.beginPopup(id, cfg, true)
}

func popupConfig(opts []PopupOption) PopupConfig {
	var cfg PopupConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

func (ctx *Context) beginPopup(id ID, cfg PopupConfig, modal bool) bool {
	level := len(ctx.popupStack)
	if level >= len(ctx.openPopups) {
		return false
	}
	st := &ctx.openPopups[level]
	if st.id != id || st.closing {
		return false
	}
	st.modal = modal
	st.seenFrame = ctx.frame

	contentW := max(popupMinContentW, st.minW, st.contentW, displayWidth(cfg.Title))
	if cfg.Width > 0 {
		contentW = max(1, cfg.Width-4)
	}
	// Estimate the outer size from last frame to place this frame's layout.
	w, h := contentW+4, 3
	if st.hasRect {
		w, h = st.rect.W, st.rect.H
	}
	if cfg.Width > 0 {
		w = cfg.Width
	}
	if cfg.Height > 0 {
		h = cfg.Height
	}
	pf := popupFrame{
		level:     level,
		prevLayer: ctx.DrawList.Layer(),
		wantPos:   st.anchor,
		center:    modal && !cfg.HasPos,
		fixedW:    cfg.Width,
		fixedH:    cfg.Height,
	}
	if cfg.HasPos {
		pf.wantPos = cfg.Pos
	}
	pf.pos = ctx.placePopup(pf, w, h)

	screen := ctx.Bounds()
	ctx.DrawList.SetLayer(LayerPopup)
	ctx.DrawList.PushClipRectUnclipped(popupClip)
	pf.boxIdx = ctx.DrawList.reserve(DrawCmd{
		Kind:   CmdBox,
		Bounds: Rect{X: pf.pos.X, Y: pf.pos.Y, W: w, H: h},
		Border: ctx.Theme.Border,
		Text:   cfg.Title,
		Style:  ctx.Theme.Tooltip,
	})
	if cfg.Width > 0 || cfg.Height > 0 {
		// A fixed size can be smaller than the content.
		clipW, clipH := screen.W, screen.H
		if cfg.Width > 0 {
			clipW = cfg.Width - 2
		}
		if cfg.Height > 0 {
			clipH = cfg.Height - 2
		}
		ctx.DrawList.PushClipRect(Rect{X: pf.pos.X + 1, Y: pf.pos.Y + 1, W: clipW, H: clipH})
		pf.clipped = true
	}

	pf.bounds = Rect{X: pf.pos.X + 2, Y: pf.pos.Y + 1, W: contentW, H: max(1, screen.H-pf.pos.Y-1)}
	ctx.PushLayout(pf.bounds, FlowVertical, 1, 0)
	ctx.idStack = append(ctx.idStack, id)
	ctx.popupStack = append(ctx.popupStack, pf)

	// A popup opened from the keyboard hands focus to its first widget, one
	// frame late so the key that opened it cannot also activate that widget.
	if st.focusFirst && ctx.frame > st.openedFrame {
		st.focusFirst = false
		ctx.grabFocus = true
	}
	return true
}

// placePopup returns the top-left corner for a popup of (w, h) cells: centered
// or at its requested corner, moved as needed to stay on the screen.
func (ctx *Context) placePopup(pf popupFrame, w, h int) Point {
	p := pf.wantPos
	if pf.center {
		p = Point{X: (ctx.screenW - w) / 2, Y: (ctx.screenH - h) / 2}
	}
	p.X = max(0, min(p.X, ctx.screenW-w))
	p.Y = max(0, min(p.Y, ctx.screenH-h))
	return p
}

// EndPopup closes the popup started by a BeginPopup or BeginPopupModal call
// that returned true. Afterwards LastWidgetRect is the popup's rectangle.
func (ctx *Context) EndPopup() {
	n := len(ctx.popupStack)
	if n == 0 {
		return
	}
	pf := ctx.popupStack[n-1]
	ctx.popupStack = ctx.popupStack[:n-1]
	child := ctx.PopLayout()
	ctx.grabFocus = false

	contentW := max(pf.bounds.W, child.MaxX-pf.bounds.X)
	contentH := max(1, child.MaxY-pf.bounds.Y)
	w, h := contentW+4, contentH+2
	if pf.fixedW > 0 {
		w = pf.fixedW
	}
	if pf.fixedH > 0 {
		h = pf.fixedH
	}
	w, h = min(w, ctx.screenW), min(h, ctx.screenH)

	// The size is only known now. If it moves the popup (first frame, or the
	// content changed size), move what was already drawn rather than show one
	// frame in the wrong place.
	final := ctx.placePopup(pf, w, h)
	end := ctx.DrawList.layerLen(LayerPopup)
	ctx.DrawList.settle(LayerPopup, pf.boxIdx, end, pf.skip, final.X-pf.pos.X, final.Y-pf.pos.Y, popupClip, ctx.Bounds())
	rect := Rect{X: final.X, Y: final.Y, W: w, H: h}
	ctx.DrawList.patchBounds(LayerPopup, pf.boxIdx, rect)
	// Rows were laid out to the width known when the popup began. If the
	// content turned out wider (the first frame), widen them to match, so
	// highlights and right-aligned shortcuts are in place from the start.
	if contentW > pf.bounds.W {
		ctx.DrawList.widenRows(LayerPopup, pf.boxIdx, end, pf.skip, contentW)
	}

	if pf.level < len(ctx.openPopups) {
		st := &ctx.openPopups[pf.level]
		st.rect, st.hasRect = rect, true
		st.drawnFrame, st.cmdStart, st.cmdEnd = ctx.frame, pf.boxIdx, end
		if pf.fixedW <= 0 {
			st.contentW = contentW
		}
	}
	ctx.hitRegions = append(ctx.hitRegions, rect)
	if n >= 2 {
		parent := &ctx.popupStack[n-2]
		parent.skip = append(parent.skip, [2]int{pf.boxIdx, end})
	}

	if pf.clipped {
		ctx.DrawList.PopClipRect()
	}
	ctx.DrawList.PopClipRect()
	ctx.DrawList.SetLayer(pf.prevLayer)
	ctx.PopID()
	if pf.ownerID != 0 {
		recordWidget(ctx, pf.ownerID, pf.ownerRect)
	} else {
		recordStatic(ctx, rect)
		ctx.staticHovered = false
	}
}

// rowBehavior resolves hover, focus and activation for a one-row selectable.
func (ctx *Context) rowBehavior(id ID, bounds Rect) (clicked bool) {
	ctx.registerFocusable(id)
	recordWidget(ctx, id, bounds)
	if ctx.isMouseInRect(bounds) {
		if ctx.Active == 0 || ctx.Active == id {
			ctx.Hot = id
			if ctx.Input.MousePressed {
				ctx.Active = id
				ctx.Focus = id
			}
		}
	}
	if ctx.Input.MouseReleased && ctx.Hot == id && ctx.Active == id {
		clicked = true
		ctx.Active = 0
	}
	if ctx.Focus == id && (ctx.Input.KeyPressed(KeyEnter) || ctx.Input.KeyPressed(KeySpace)) {
		clicked = true
	}
	return clicked
}

// rowStyle returns the style of a selectable row and whether to fill it.
func (ctx *Context) rowStyle(id ID, selected bool) (style WidgetStyle, fill bool) {
	switch {
	case ctx.Active == id || selected:
		return ctx.Theme.Active, true
	case ctx.Hot == id:
		return ctx.Theme.Hover, true
	case ctx.Focus == id:
		return ctx.Theme.Focus, true
	}
	return ctx.Theme.Text, false
}

// hovering reports whether the mouse has just moved onto or within widget id.
// Menus open, switch and close on hover; a cursor that is merely resting where
// a menu appears must not do that, or it fights keyboard navigation.
func (ctx *Context) hovering(id ID) bool {
	return ctx.Hot == id && ctx.mouseMoved
}

// closeSiblingSubmenu closes a submenu left open beside the hovered row id.
func (ctx *Context) closeSiblingSubmenu(id ID, own ID) {
	level := len(ctx.popupStack)
	if ctx.hovering(id) && level < len(ctx.openPopups) && ctx.openPopups[level].id != own {
		ctx.markPopupsClosing(level)
	}
}

// MenuItem evaluates a selectable menu row with an optional right-aligned
// shortcut hint, and returns true on the frame it is chosen. Choosing an item
// inside a popup or menu closes all open popups. The shortcut text is only
// displayed; the host handles the key itself.
func (ctx *Context) MenuItem(label, shortcut string) bool {
	return ctx.menuItem(label, shortcut, nil)
}

// MenuItemChecked is MenuItem with a check mark bound to *checked, which it
// toggles when chosen.
func (ctx *Context) MenuItemChecked(label, shortcut string, checked *bool) bool {
	on := false
	if checked != nil {
		on = *checked
	}
	if !ctx.menuItem(label, shortcut, &on) {
		return false
	}
	if checked != nil {
		*checked = on
	}
	return true
}

func (ctx *Context) menuItem(label, shortcut string, checked *bool) bool {
	display, id := ctx.GetID(label)
	natural := displayWidth(display) + 2
	if checked != nil {
		natural += 2
	}
	if shortcut != "" {
		natural += displayWidth(shortcut) + 2
	}
	bounds := ctx.AllocateRect(max(natural, ctx.AvailableWidth()), 1)
	clicked := ctx.rowBehavior(id, bounds)
	ctx.closeSiblingSubmenu(id, 0)
	if clicked {
		if checked != nil {
			*checked = !*checked
		}
		ctx.markEdited(id)
		if len(ctx.popupStack) > 0 {
			ctx.CloseAllPopups()
		}
	}

	text := display
	if checked != nil {
		if *checked {
			text = ctx.cat(id, slotText, "✓ ", display, "")
		} else {
			text = ctx.cat(id, slotText, "  ", display, "")
		}
	}
	rowStart := ctx.DrawList.layerLen(ctx.DrawList.Layer())
	style, fill := ctx.rowStyle(id, false)
	if fill {
		ctx.DrawList.AddRect(bounds, style)
	}
	inner := bounds.Inset(1, 0)
	ctx.DrawList.AddText(inner, text, AlignLeft, style)
	if shortcut != "" {
		hint := ctx.Theme.Muted
		if fill {
			hint = style
		}
		ctx.DrawList.AddText(inner, shortcut, AlignRight, hint)
	}
	ctx.DrawList.markRows(rowStart, bounds.W)
	return clicked
}

// BeginMainMenuBar starts a menu bar across the top row of the screen. Declare
// its menus with BeginMenu and call EndMainMenuBar only when it returns true.
// Widgets declared after the bar in the root layout start below it.
func (ctx *Context) BeginMainMenuBar() bool {
	rect := Rect{X: 0, Y: 0, W: ctx.screenW, H: 1}
	ctx.DrawList.AddRect(rect, ctx.Theme.PanelTitle)
	ctx.hitRegions = append(ctx.hitRegions, rect)
	ctx.PushID("##MainMenuBar")
	ctx.PushLayout(rect, FlowHorizontal, 0, 0)
	ctx.currentLayout().SpacingX = 0
	ctx.inMenuBar = true
	ctx.menuBarRect = rect
	return true
}

// EndMainMenuBar closes the bar started by BeginMainMenuBar.
func (ctx *Context) EndMainMenuBar() {
	if !ctx.inMenuBar {
		return
	}
	ctx.inMenuBar = false
	ctx.PopLayout()
	ctx.PopID()
	if l := ctx.currentLayout(); l.Cursor.Y < ctx.menuBarRect.Bottom() {
		l.Cursor.Y = ctx.menuBarRect.Bottom()
		l.LineHeight = 0
	}
}

// BeginMenu declares a menu and returns whether it is open. Inside a main menu
// bar it is a title that opens a menu beneath it; inside another menu or popup
// it is a row that opens a submenu beside it. Declare the menu's items and
// call EndMenu only when it returns true.
func (ctx *Context) BeginMenu(label string) bool {
	display, id := ctx.GetID(label)
	popupID := hashString(id, "##menu")
	level := len(ctx.popupStack)
	open := level < len(ctx.openPopups) && ctx.openPopups[level].id == popupID && !ctx.openPopups[level].closing

	var bounds Rect
	var titleStart, titleEnd int // the title's draw commands
	inBar := ctx.inMenuBar && level == 0
	if inBar {
		bounds = ctx.AllocateRect(displayWidth(display)+2, 1)
		clicked := ctx.rowBehavior(id, bounds)
		if ctx.Focus == id && ctx.Input.KeyPressed(KeyDown) {
			clicked = true
		}
		anchor := Point{X: bounds.X, Y: bounds.Bottom()}
		switch {
		case clicked && open:
			ctx.markPopupsClosing(level)
			open = false
		case clicked:
			ctx.openPopupAt(popupID, anchor, ctx.menuBarRect, 0, true)
			open = true
		case ctx.hovering(id) && !open && len(ctx.openPopups) > 0 && ctx.openPopups[0].menu:
			// Another menu is open: moving along the bar switches menus.
			// Opened by hovering, so keyboard focus stays where it was.
			ctx.openPopupAt(popupID, anchor, ctx.menuBarRect, 0, true)
			ctx.openPopups[level].focusFirst = false
			open = true
		}
		style := ctx.Theme.PanelTitle
		if s, fill := ctx.rowStyle(id, open); fill {
			style = s
		}
		titleStart = ctx.DrawList.layerLen(ctx.DrawList.Layer())
		ctx.DrawList.AddRect(bounds, style)
		ctx.DrawList.AddText(bounds, display, AlignCenter, style)
		titleEnd = ctx.DrawList.layerLen(ctx.DrawList.Layer())
	} else {
		natural := displayWidth(display) + 4
		bounds = ctx.AllocateRect(max(natural, ctx.AvailableWidth()), 1)
		trigger := ctx.rowBehavior(id, bounds)
		if ctx.Focus == id && ctx.Input.KeyPressed(KeyRight) {
			trigger = true
		}
		ctx.closeSiblingSubmenu(id, popupID)
		if !open && (trigger || ctx.hovering(id)) {
			ctx.openPopupAt(popupID, Point{X: bounds.Right() + 1, Y: bounds.Y - 1}, bounds, 0, false)
			if !trigger {
				// Opened by hovering: leave keyboard focus where it was.
				ctx.openPopups[level].focusFirst = false
			}
			open = true
		}
		rowStart := ctx.DrawList.layerLen(ctx.DrawList.Layer())
		style, fill := ctx.rowStyle(id, open)
		if fill {
			ctx.DrawList.AddRect(bounds, style)
		}
		inner := bounds.Inset(1, 0)
		ctx.DrawList.AddText(inner, display, AlignLeft, style)
		ctx.DrawList.AddText(inner, "▸", AlignRight, style)
		ctx.DrawList.markRows(rowStart, bounds.W)
		titleStart, titleEnd = rowStart, ctx.DrawList.layerLen(ctx.DrawList.Layer())
	}

	if !open || !ctx.beginPopup(popupID, PopupConfig{}, false) {
		return false
	}
	pf := &ctx.popupStack[len(ctx.popupStack)-1]
	pf.ownerID, pf.ownerRect = id, bounds
	// Remember how the title was drawn as open, in case a sibling declared
	// later replaces this menu in the same frame.
	st := &ctx.openPopups[level]
	st.titleLayer, st.titleStart, st.titleEnd, st.titleInBar = pf.prevLayer, titleStart, titleEnd, inBar
	st.titleFrame = ctx.frame
	return true
}

// EndMenu closes the menu started by a BeginMenu call that returned true.
// Afterwards the last item is the menu's title, as it is when BeginMenu
// returns false.
func (ctx *Context) EndMenu() {
	ctx.EndPopup()
}

const dropdownMaxRows = 8

// Dropdown evaluates a drop-down selector: a box showing the selected item
// that opens a list of all items in a popup over the widgets below it. It
// returns true when the selected index changes, by choosing from the list or
// with the Left/Right arrow keys while focused.
func (ctx *Context) Dropdown(label string, selected *int, items []string) bool {
	display, id := ctx.GetID(label)
	if len(items) == 0 {
		return false
	}
	idx := 0
	if selected != nil {
		idx = max(0, min(len(items)-1, *selected))
	}

	maxItemW := 6
	for _, it := range items {
		maxItemW = max(maxItemW, displayWidth(it))
	}
	boxW := maxItemW + 4
	labelW := displayWidth(display)
	totalW := boxW
	if labelW > 0 {
		totalW += 1 + labelW
	}
	bounds := ctx.AllocateRect(totalW, 1)
	boxRect := Rect{X: bounds.X, Y: bounds.Y, W: boxW, H: 1}

	popupID := hashString(id, "##dropdown")
	level := len(ctx.popupStack)
	open := level < len(ctx.openPopups) && ctx.openPopups[level].id == popupID && !ctx.openPopups[level].closing

	clicked := ctx.rowBehavior(id, boxRect)
	recordWidget(ctx, id, bounds)
	changed := false
	if ctx.Focus == id {
		if ctx.Input.KeyPressed(KeyLeft) && idx > 0 {
			idx--
			changed = true
		} else if ctx.Input.KeyPressed(KeyRight) && idx+1 < len(items) {
			idx++
			changed = true
		}
	}
	focusSelected := false
	switch {
	case clicked && open:
		ctx.markPopupsClosing(level)
		open = false
	case clicked:
		ctx.openPopupAt(popupID, Point{X: boxRect.X, Y: boxRect.Bottom()}, boxRect, boxW-4, false)
		open = true
	case open:
		st := &ctx.openPopups[level]
		if st.focusFirst && ctx.frame > st.openedFrame {
			st.focusFirst = false
			focusSelected = true
		}
	}

	style := ctx.widgetStyleFor(id)
	if open {
		style = ctx.Theme.Active
	}
	ctx.DrawList.AddRect(boxRect, style)
	ctx.DrawList.AddText(boxRect.Inset(1, 0), ctx.cat(id, slotValue, items[idx], " ▾", ""), AlignLeft, style)
	if labelW > 0 {
		lblRect := Rect{X: boxRect.Right() + 1, Y: bounds.Y, W: labelW, H: 1}
		ctx.DrawList.AddText(lblRect, display, AlignLeft, ctx.Theme.Text)
	}

	if open && ctx.beginPopup(popupID, PopupConfig{}, false) {
		seed := ctx.currentSeed()
		if focusSelected {
			ctx.Focus = hashInt(seed, idx)
			ctx.revealFocus = true
		}
		scrolls := len(items) > dropdownMaxRows
		if scrolls {
			ctx.BeginChild("##items", ctx.AvailableWidth(), dropdownMaxRows, WithChildBorder(false))
		}
		for i, it := range items {
			itemID := hashInt(seed, i)
			row := ctx.AllocateRect(max(displayWidth(it)+2, ctx.AvailableWidth()), 1)
			picked := ctx.rowBehavior(itemID, row)
			st, fill := ctx.rowStyle(itemID, i == idx)
			if fill {
				ctx.DrawList.AddRect(row, st)
			}
			ctx.DrawList.AddText(row.Inset(1, 0), it, AlignLeft, st)
			if picked {
				if i != idx {
					idx = i
					changed = true
				}
				ctx.markPopupsClosing(level)
			}
		}
		if scrolls {
			ctx.EndChild()
		}
		pf := &ctx.popupStack[len(ctx.popupStack)-1]
		pf.ownerID, pf.ownerRect = id, bounds
		ctx.EndPopup()
	}

	if changed {
		ctx.markEdited(id)
		if selected != nil {
			*selected = idx
		}
	}
	return changed
}

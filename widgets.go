// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"math"

	"github.com/mattn/go-runewidth"
)

func displayWidth(s string) int {
	return runewidth.StringWidth(s)
}

func recordWidget(ctx *Context, id ID, bounds Rect) {
	ctx.LastWidgetID = id
	ctx.LastWidgetRect = bounds
	ctx.staticHovered = false
	if id == ctx.Focus {
		ctx.focusRect = bounds
	}
}

// recordStatic records a non-interactive widget so that LastWidgetRect,
// IsItemHovered and Tooltip work on it. It never becomes Hot, so hovering it
// does not capture the mouse.
func recordStatic(ctx *Context, bounds Rect) {
	ctx.LastWidgetID = 0
	ctx.LastWidgetRect = bounds
	ctx.staticHovered = ctx.Active == 0 && ctx.isMouseInRect(bounds)
}

// Label renders static left-aligned text at the current layout cursor.
func (ctx *Context) Label(text string) {
	ctx.LabelStyled(text, ctx.Theme.Text)
}

// LabelMuted renders dimmed static text at the current layout cursor.
func (ctx *Context) LabelMuted(text string) {
	ctx.LabelStyled(text, ctx.Theme.Muted)
}

// LabelStyled renders single-line text with an explicit WidgetStyle.
func (ctx *Context) LabelStyled(text string, style WidgetStyle) {
	w := max(1, displayWidth(text))
	bounds := ctx.AllocateRect(w, 1)
	recordStatic(ctx, bounds)
	ctx.DrawList.AddText(bounds, text, AlignLeft, style)
}

// Text formats and renders static text at the current layout cursor.
func (ctx *Context) Text(format string, args ...any) {
	// Keyed by format and position: Text has no label to identify it.
	cur := ctx.currentLayout().Cursor
	id := hashInt(hashString(ctx.currentSeed(), format), cur.Y<<16^cur.X)
	ctx.Label(ctx.sprintf(id, slotText, format, args))
}

// Separator draws a horizontal dividing line across the available layout width.
func (ctx *Context) Separator() {
	w := ctx.AvailableWidth()
	bounds := ctx.AllocateRect(w, 1)
	recordStatic(ctx, bounds)
	ctx.DrawList.AddLine(bounds, ctx.Theme.Muted)
}

// Button evaluates an immediate-mode push button and returns true on the frame
// it is activated (mouse click-and-release while Hot, or Space/Enter when focused).
func (ctx *Context) Button(label string) bool {
	display, _ := ParseLabel(label)
	w := displayWidth(display) + 4
	h := 3
	if ctx.Theme.CompactButtons {
		h = 1
	}
	return ctx.ButtonSized(label, w, h)
}

// ButtonSized evaluates an immediate-mode push button with explicit cell dimensions.
func (ctx *Context) ButtonSized(label string, width, height int) bool {
	display, id := ctx.GetID(label)
	if width <= 0 {
		width = displayWidth(display) + 4
	}
	if height <= 0 {
		height = 1
	}
	bounds := ctx.AllocateRect(width, height)
	ctx.registerFocusable(id)
	recordWidget(ctx, id, bounds)

	// State resolution (Hot / Active / Focus).
	if ctx.isMouseInRect(bounds) {
		if ctx.Active == 0 || ctx.Active == id {
			ctx.Hot = id
			if ctx.Input.MousePressed {
				ctx.Active = id
				ctx.Focus = id
			}
		}
	}

	clicked := false
	if ctx.Input.MouseReleased && ctx.Hot == id && ctx.Active == id {
		clicked = true
		ctx.Active = 0
	}
	if ctx.Focus == id && (ctx.Input.KeyPressed(KeyEnter) || ctx.Input.KeyPressed(KeySpace)) {
		clicked = true
	}

	style := ctx.widgetStyleFor(id)
	if height >= 3 {
		ctx.DrawList.AddBox(bounds, ctx.Theme.Border, "", style)
		textRect := Rect{X: bounds.X + 1, Y: bounds.Y + height/2, W: max(1, bounds.W-2), H: 1}
		ctx.DrawList.AddText(textRect, display, AlignCenter, style)
	} else {
		ctx.DrawList.AddRect(bounds, style)
		ctx.DrawList.AddText(bounds, ctx.cat(id, slotText, "[ ", display, " ]"), AlignCenter, style)
	}

	return clicked
}

// Checkbox evaluates a boolean checkbox widget and returns true on the frame its value changes.
func (ctx *Context) Checkbox(label string, checked *bool) bool {
	display, id := ctx.GetID(label)
	val := false
	if checked != nil {
		val = *checked
	}

	w := displayWidth(display) + 4
	bounds := ctx.AllocateRect(w, 1)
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

	changed := false
	if ctx.Input.MouseReleased && ctx.Hot == id && ctx.Active == id {
		val = !val
		changed = true
		ctx.Active = 0
	}
	if ctx.Focus == id && (ctx.Input.KeyPressed(KeyEnter) || ctx.Input.KeyPressed(KeySpace)) {
		val = !val
		changed = true
	}
	if changed {
		ctx.markEdited(id)
		if checked != nil {
			*checked = val
		}
	}

	mark := "[ ] "
	if val {
		mark = "[x] "
	}
	style := ctx.Theme.Text
	if ctx.Active == id {
		style = ctx.Theme.Active
	} else if ctx.Hot == id {
		style = ctx.Theme.Hover
	} else if ctx.Focus == id {
		style = ctx.Theme.Focus
	}
	if style.BG.A > 0 {
		ctx.DrawList.AddRect(bounds, style)
	}
	ctx.DrawList.AddText(bounds, ctx.cat(id, slotText, mark, display, ""), AlignLeft, style)
	return changed
}

// Toggle evaluates a pill/switch toggle widget and returns true when flipped.
func (ctx *Context) Toggle(label string, value *bool) bool {
	display, id := ctx.GetID(label)
	val := false
	if value != nil {
		val = *value
	}

	w := displayWidth(display) + 6
	bounds := ctx.AllocateRect(w, 1)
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

	changed := false
	if ctx.Input.MouseReleased && ctx.Hot == id && ctx.Active == id {
		val = !val
		changed = true
		ctx.Active = 0
	}
	if ctx.Focus == id && (ctx.Input.KeyPressed(KeyEnter) || ctx.Input.KeyPressed(KeySpace)) {
		val = !val
		changed = true
	}
	if changed {
		ctx.markEdited(id)
		if value != nil {
			*value = val
		}
	}

	pill := "(○─) "
	if val {
		pill = "(─●) "
	}
	style := ctx.Theme.Text
	if ctx.Active == id {
		style = ctx.Theme.Active
	} else if ctx.Hot == id {
		style = ctx.Theme.Hover
	} else if ctx.Focus == id {
		style = ctx.Theme.Focus
	}
	if style.BG.A > 0 {
		ctx.DrawList.AddRect(bounds, style)
	}
	ctx.DrawList.AddText(bounds, ctx.cat(id, slotText, pill, display, ""), AlignLeft, style)
	return changed
}

// RadioButton evaluates a single radio option and returns true when selected.
func (ctx *Context) RadioButton(label string, active bool) bool {
	display, id := ctx.GetID(label)
	w := displayWidth(display) + 4
	bounds := ctx.AllocateRect(w, 1)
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

	clicked := false
	if ctx.Input.MouseReleased && ctx.Hot == id && ctx.Active == id {
		clicked = true
		ctx.Active = 0
	}
	if ctx.Focus == id && (ctx.Input.KeyPressed(KeyEnter) || ctx.Input.KeyPressed(KeySpace)) {
		clicked = true
	}
	if clicked && !active {
		ctx.markEdited(id)
	}

	prefix := "( ) "
	if active {
		prefix = "(◉) "
	}
	style := ctx.Theme.Text
	if ctx.Active == id {
		style = ctx.Theme.Active
	} else if ctx.Hot == id {
		style = ctx.Theme.Hover
	} else if ctx.Focus == id {
		style = ctx.Theme.Focus
	}
	if style.BG.A > 0 {
		ctx.DrawList.AddRect(bounds, style)
	}
	ctx.DrawList.AddText(bounds, ctx.cat(id, slotText, prefix, display, ""), AlignLeft, style)
	return clicked
}

// RadioButtonInt binds a RadioButton to an integer state variable.
func (ctx *Context) RadioButtonInt(label string, current *int, buttonValue int) bool {
	active := current != nil && *current == buttonValue
	if ctx.RadioButton(label, active) {
		if current != nil {
			*current = buttonValue
		}
		return true
	}
	return false
}

// SliderFloat evaluates a horizontal floating-point slider and returns true when modified.
//
// Dragging sets the value from the mouse position, with sub-cell precision
// when the host supplies pixel coordinates (InputState.SetMousePixelPos or
// Context.SetPixelMouse). Holding Shift while dragging moves the value ten
// times finer. Left/Right step a focused slider by a twentieth of its range,
// and the mouse wheel steps a slider that is both focused and hovered by a
// hundredth.
func (ctx *Context) SliderFloat(label string, value *float64, minVal, maxVal float64, format string) bool {
	return ctx.slider(label, value, minVal, maxVal, format, 0)
}

// slider implements SliderFloat and SliderInt. A unit > 0 snaps the value to
// multiples of unit above minVal, and is the smallest keyboard and wheel step.
// It reports a change only when the stored value actually differs.
func (ctx *Context) slider(label string, value *float64, minVal, maxVal float64, format string, unit float64) bool {
	display, id := ctx.GetID(label)
	if format == "" {
		format = "%.2f"
	}
	val := minVal
	if value != nil {
		val = *value
	}
	if maxVal <= minVal {
		maxVal = minVal + 1
	}
	snap := func(v float64) float64 {
		if unit > 0 {
			v = minVal + math.Round((v-minVal)/unit)*unit
		}
		return max(minVal, min(maxVal, v))
	}
	val = snap(val)
	orig := val

	availW := max(14, ctx.AvailableWidth())
	bounds := ctx.AllocateRect(availW, 1)
	ctx.registerFocusable(id)
	recordWidget(ctx, id, bounds)

	labelW := displayWidth(display)
	trackW := availW
	if labelW > 0 && availW > labelW+8 {
		trackW = availW - labelW - 1
	}
	trackRect := Rect{X: bounds.X, Y: bounds.Y, W: trackW, H: 1}

	if ctx.isMouseInRect(bounds) {
		if ctx.Active == 0 || ctx.Active == id {
			ctx.Hot = id
			if ctx.Input.MousePressed {
				ctx.Active = id
				ctx.Focus = id
			}
		}
	}

	if ctx.dragging(id) {
		// The thumb travels between the centres of the first and last cells.
		dragID := hashString(id, "##dragx")
		fineID := hashString(id, "##fine")
		anchorXID := hashString(id, "##finex")
		anchorValID := hashString(id, "##finev")
		fx := ctx.Input.dragCellX()
		span := float64(max(1, trackRect.W-1))
		if ctx.Input.Shift && !ctx.Input.MousePressed {
			// Precision mode: ten times finer, measured from where Shift went
			// down. Working from that fixed anchor, not from the last frame,
			// makes the result the same however many events the movement
			// arrives in, and loses nothing to rounding on integer sliders.
			if !ctx.Storage.Bool(fineID, false) {
				ctx.Storage.SetBool(fineID, true)
				ctx.Storage.SetFloat(anchorXID, ctx.Storage.Float(dragID, fx))
				ctx.Storage.SetFloat(anchorValID, val)
			}
			ax := ctx.Storage.Float(anchorXID, fx)
			val = snap(ctx.Storage.Float(anchorValID, val) + (fx-ax)*(maxVal-minVal)/span/10)
		} else {
			ctx.Storage.SetBool(fineID, false)
			t := 0.0
			if trackRect.W > 1 {
				t = (fx - (float64(trackRect.X) + 0.5)) / span
			}
			val = snap(minVal + max(0, min(1, t))*(maxVal-minVal))
		}
		ctx.Storage.SetFloat(dragID, fx)
	}

	if ctx.Focus == id && ctx.Hot == id && ctx.Input.WheelY != 0 && !ctx.wheelUsed {
		// Only a slider that was deliberately focused takes the wheel, so
		// scrolling a panel past its sliders does not change them.
		ctx.wheelUsed = true
		step := max(unit, (maxVal-minVal)/100)
		if unit > 0 {
			step = unit
		}
		val = snap(val - float64(ctx.Input.WheelY)*step)
	}

	if ctx.Focus == id {
		// A twentieth of the range, but never less than one unit, so a small
		// integer range still moves on every key press.
		step := (maxVal - minVal) / 20.0
		if unit > 0 {
			step = max(unit, math.Round(step/unit)*unit)
		}
		if ctx.Input.KeyPressed(KeyLeft) {
			val = snap(val - step)
		}
		if ctx.Input.KeyPressed(KeyRight) {
			val = snap(val + step)
		}
	}

	// Reaching a limit, or moving by less than one unit, is not an edit. The
	// comparison is exact: a fixed tolerance would swallow every edit on a
	// range smaller than it.
	changed := val != orig
	if changed {
		ctx.markEdited(id)
		if value != nil {
			*value = val
		}
	}

	frac := (val - minVal) / (maxVal - minVal)
	valText := ctx.formatFloat(id, slotValue, format, val)
	style := ctx.widgetStyleFor(id)
	ctx.DrawList.AddGauge(trackRect, frac, true, valText, style)

	if trackW < availW && display != "" {
		lblRect := Rect{X: trackRect.Right() + 1, Y: bounds.Y, W: availW - trackW - 1, H: 1}
		ctx.DrawList.AddText(lblRect, display, AlignLeft, ctx.Theme.Text)
	}
	return changed
}

// SliderInt evaluates a horizontal integer slider and returns true when modified.
func (ctx *Context) SliderInt(label string, value *int, minVal, maxVal int) bool {
	val := minVal
	if value != nil {
		val = *value
	}
	fval := float64(val)
	if ctx.slider(label, &fval, float64(minVal), float64(maxVal), "%.0f", 1) {
		newInt := int(math.Round(fval))
		newInt = max(minVal, min(maxVal, newInt))
		if value != nil && *value != newInt {
			*value = newInt
			return true
		}
	}
	return false
}

// ProgressBar renders a read-only fractional progress bar in [0..1].
func (ctx *Context) ProgressBar(fraction float64, width int, overlay string) {
	if width <= 0 {
		width = ctx.AvailableWidth()
	}
	bounds := ctx.AllocateRect(width, 1)
	recordStatic(ctx, bounds)
	if overlay == "" {
		id := hashInt(hashString(ctx.currentSeed(), "##progress"), bounds.Y<<16^bounds.X)
		overlay = ctx.formatFloat(id, slotValue, "%.0f%%", math.Round(max(0, min(1, fraction))*100))
	}
	ctx.DrawList.AddGauge(bounds, fraction, false, overlay, ctx.Theme.Normal)
}

// CollapsingHeader renders an expandable/collapsible section header and returns
// true when the section is currently expanded.
func (ctx *Context) CollapsingHeader(label string, defaultOpen bool) bool {
	display, id := ctx.GetID(label)
	open := ctx.Storage.Bool(id, defaultOpen)

	w := ctx.AvailableWidth()
	bounds := ctx.AllocateRect(w, 1)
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

	toggled := false
	if ctx.Input.MouseReleased && ctx.Hot == id && ctx.Active == id {
		toggled = true
		ctx.Active = 0
	}
	if ctx.Focus == id && (ctx.Input.KeyPressed(KeyEnter) || ctx.Input.KeyPressed(KeySpace)) {
		toggled = true
	}
	if toggled {
		open = !open
		ctx.Storage.SetBool(id, open)
	}

	arrow := "▸ "
	if open {
		arrow = "▾ "
	}
	style := ctx.widgetStyleFor(id)
	ctx.DrawList.AddRect(bounds, style)
	ctx.DrawList.AddText(bounds, ctx.cat(id, slotText, arrow, display, ""), AlignLeft, style)
	return open
}

// TextInput evaluates a single-line editable text box and returns true when its
// contents are modified.
//
// While focused it is a line editor: typed and pasted text is inserted at the
// cursor, Left/Right/Home/End move the cursor, Backspace and Delete remove the
// rune before and under it, and KeyKillToEnd, KeyKillToStart and KeyKillWord
// (Ctrl+K, Ctrl+U and Ctrl+W through ProcessInput, which also maps Ctrl+A and
// Ctrl+E to Home and End) delete larger spans. Clicking in the field places
// the cursor, and text wider than the field scrolls to keep the cursor in
// view. Enter or Escape ends editing. IsItemDeactivatedAfterEdit reports true
// once when an edited field loses focus.
func (ctx *Context) TextInput(label string, value *string, width int) bool {
	display, id := ctx.GetID(label)
	text := ""
	if value != nil {
		text = *value
	}
	if width <= 0 {
		width = max(12, ctx.AvailableWidth())
	}

	labelW := displayWidth(display)
	fieldW := width
	totalW := width
	if labelW > 0 {
		totalW = fieldW + 1 + labelW
	}
	bounds := ctx.AllocateRect(totalW, 1)
	fieldRect := Rect{X: bounds.X, Y: bounds.Y, W: fieldW, H: 1}
	inner := fieldRect.Inset(1, 0)
	visW := max(1, inner.W)

	ctx.registerFocusable(id)
	recordWidget(ctx, id, bounds)

	runes := []rune(text)
	curID := hashString(id, "##cursor")
	offID := hashString(id, "##offset")
	dirtyID := hashString(id, "##dirty")
	cur := max(0, min(len(runes), ctx.Storage.Int(curID, len(runes))))
	off := max(0, min(cur, ctx.Storage.Int(offID, 0)))

	if ctx.isMouseInRect(fieldRect) {
		if ctx.Active == 0 || ctx.Active == id {
			ctx.Hot = id
			if ctx.Input.MousePressed {
				ctx.Active = id
				ctx.Focus = id
			}
		}
	}
	if ctx.dragging(id) {
		// Place the cursor at the rune under the mouse.
		dragX, _ := ctx.Input.dragPos()
		target := dragX - inner.X
		cur = off
		for x := 0; cur < len(runes); cur++ {
			w := runeCells(runes[cur])
			if x+w > target {
				break
			}
			x += w
		}
	}

	changed := false
	if ctx.Focus == id {
		ctx.editingText = true
		edited, ended := false, false
		// applyKey performs one editing key and reports whether it ends editing.
		applyKey := func(k KeyCode) bool {
			switch k {
			case KeyEnter, KeyEscape:
				return true
			case KeyLeft:
				cur = max(0, cur-1)
			case KeyRight:
				cur = min(len(runes), cur+1)
			case KeyHome:
				cur = 0
			case KeyEnd:
				cur = len(runes)
			case KeyBackspace:
				if cur > 0 {
					runes = append(runes[:cur-1], runes[cur:]...)
					cur--
					edited = true
				}
			case KeyDelete:
				if cur < len(runes) {
					runes = append(runes[:cur], runes[cur+1:]...)
					edited = true
				}
			case KeyKillToEnd:
				edited = edited || cur < len(runes)
				runes = runes[:cur]
			case KeyKillToStart:
				edited = edited || cur > 0
				runes = runes[cur:]
				cur = 0
			case KeyKillWord:
				start := cur
				for start > 0 && runes[start-1] == ' ' {
					start--
				}
				for start > 0 && runes[start-1] != ' ' {
					start--
				}
				edited = edited || start < cur
				runes = append(runes[:start], runes[cur:]...)
				cur = start
			}
			return false
		}
		applyText := func(s string) {
			ins := singleLine(s)
			if len(ins) == 0 {
				return
			}
			joined := make([]rune, 0, len(runes)+len(ins))
			joined = append(joined, runes[:cur]...)
			joined = append(joined, ins...)
			runes = append(joined, runes[cur:]...)
			cur += len(ins)
			edited = true
		}

		if events, ok := ctx.Input.ordered(); ok {
			// Keys and text in the order they arrived. Enter or Escape ends
			// editing there: what was typed before it is kept, and nothing
			// after it touches the submitted text.
			for _, ev := range events {
				if ev.text != "" {
					applyText(ev.text)
				} else if applyKey(ev.key) {
					ended = true
					break
				}
			}
		} else {
			// The host wrote Keys and Text directly, so their relative order
			// is unknown: keys first, then text.
			for _, k := range ctx.Input.Keys {
				if applyKey(k) {
					ended = true
					break
				}
			}
			applyText(ctx.Input.Text)
		}
		changed = edited && string(runes) != text
		if ended {
			ctx.escapeUsed = true
			ctx.Focus = 0
			ctx.editingText = false
		}
	}

	if changed {
		text = string(runes)
		// A text edit is committed when the field loses focus, not per key.
		// The pending commit is kept per field, so editing another field in
		// the meantime cannot lose it.
		ctx.editedThisFrame = id
		ctx.noAutoCommit = id
		ctx.Storage.SetBool(dirtyID, true)
		if value != nil {
			*value = text
		}
	}
	focused := ctx.Focus == id
	if !focused && ctx.Storage.Bool(dirtyID, false) {
		ctx.Storage.SetBool(dirtyID, false)
		ctx.commitThisFrame = id
	}

	// Scroll horizontally so the cursor cell stays inside the field. Walking
	// back from the cursor costs at most the field width, however long the
	// text is. An unfocused field has no cursor and shows its start.
	if !focused {
		off = 0
	} else {
		off = min(off, cur)
		cursorW := 1 // two cells when the cursor sits on a wide rune
		if cur < len(runes) {
			cursorW = max(1, runeCells(runes[cur]))
		}
		first, used := cur, 0
		for first > off && used+runeCells(runes[first-1]) <= visW-cursorW {
			used += runeCells(runes[first-1])
			first--
		}
		off = first

		// After a deletion the text right of the offset may no longer fill
		// the field. Scroll back to show what is to the left, rather than
		// leave the field blank while it still holds text.
		tail, end := 0, off
		for end < len(runes) && tail < visW {
			tail += runeCells(runes[end])
			end++
		}
		if end == len(runes) {
			if cur == len(runes) {
				tail++ // room for the cursor after the last rune
			}
			for off > 0 && tail+runeCells(runes[off-1]) <= visW {
				tail += runeCells(runes[off-1])
				off--
			}
		}
	}
	ctx.Storage.SetInt(curID, cur)
	ctx.Storage.SetInt(offID, off)

	style := ctx.Theme.Input
	if focused {
		style = ctx.Theme.InputFocus
	} else if ctx.Hot == id {
		style = ctx.Theme.Hover
	}
	ctx.DrawList.AddRect(fieldRect, style)

	end, used := off, 0
	for end < len(runes) && used+runeCells(runes[end]) <= visW {
		used += runeCells(runes[end])
		end++
	}
	shown := text
	if off > 0 || end < len(runes) {
		shown = string(runes[off:end])
	}
	ctx.DrawList.AddText(inner, shown, AlignLeft, style)

	if focused {
		// A block cursor: the cell under it is drawn in inverted colors.
		under, cw := " ", 1
		if cur < len(runes) {
			under, cw = string(runes[cur]), max(1, runeCells(runes[cur]))
		}
		cell := Rect{X: inner.X + cellsOf(runes[off:cur]), Y: inner.Y, W: cw, H: 1}.Intersect(inner)
		block, ink := style.FG, style.BG
		block.A, ink.A = 255, 255
		ctx.DrawList.AddRect(cell, WidgetStyle{BG: block})
		ctx.DrawList.AddText(cell, under, AlignLeft, WidgetStyle{FG: ink})
	}

	if labelW > 0 {
		lblRect := Rect{X: fieldRect.Right() + 1, Y: bounds.Y, W: labelW, H: 1}
		ctx.DrawList.AddText(lblRect, display, AlignLeft, ctx.Theme.Text)
	}
	return changed
}

func runeCells(r rune) int {
	return runewidth.RuneWidth(r)
}

func cellsOf(runes []rune) int {
	n := 0
	for _, r := range runes {
		n += runeCells(r)
	}
	return n
}

// singleLine converts typed or pasted text to runes that fit a one-line field:
// line breaks and tabs become spaces, other control characters are dropped.
func singleLine(s string) []rune {
	if s == "" {
		return nil
	}
	out := make([]rune, 0, len(s))
	prevCR := false
	for _, r := range s {
		switch {
		case r == '\n' && prevCR:
			// "\r\n" is one line break.
		case r == '\n' || r == '\r' || r == '\t':
			out = append(out, ' ')
		case r < 0x20 || r == 0x7f:
		default:
			out = append(out, r)
		}
		prevCR = r == '\r'
	}
	return out
}

// Tooltip renders a floating overlay tooltip near the cursor when the immediately
// preceding widget is Hot (hovered).
func (ctx *Context) Tooltip(text string) {
	if text == "" || !ctx.IsItemHovered() {
		return
	}
	w := displayWidth(text) + 4
	h := 3
	x := ctx.Input.MouseX + 2
	y := ctx.Input.MouseY + 1
	if x+w > ctx.screenW {
		x = max(0, ctx.screenW-w)
	}
	if y+h > ctx.screenH {
		y = max(0, ctx.Input.MouseY-h)
	}
	rect := Rect{X: x, Y: y, W: w, H: h}

	prevLayer := ctx.DrawList.Layer()
	ctx.DrawList.SetLayer(LayerOverlay)
	ctx.DrawList.PushClipRectUnclipped(ctx.Bounds())
	ctx.DrawList.AddBox(rect, BorderRounded, "", ctx.Theme.Tooltip)
	ctx.DrawList.AddText(Rect{X: rect.X + 2, Y: rect.Y + 1, W: w - 4, H: 1}, text, AlignLeft, ctx.Theme.Tooltip)
	ctx.DrawList.PopClipRect()
	ctx.DrawList.SetLayer(prevLayer)
}

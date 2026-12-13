// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import "slices"

// Layer orders draw commands from back to front regardless of declaration order.
type Layer uint8

const (
	LayerBackground Layer = iota
	LayerWindow
	// LayerPopup holds popups, modals, menus and dropdown lists.
	LayerPopup
	// LayerOverlay holds tooltips, above everything else.
	LayerOverlay
	layerCount
)

// DrawCmdKind identifies the abstract rendering primitive in a DrawCmd.
type DrawCmdKind uint8

const (
	// CmdRect fills an axis-aligned rectangle.
	CmdRect DrawCmdKind = iota
	// CmdBox draws a bordered rectangle with optional interior fill and header title.
	CmdBox
	// CmdText renders single-line text aligned within Bounds.
	CmdText
	// CmdLine draws a horizontal or vertical line between Bounds.Min() and Bounds.Max().
	CmdLine
	// CmdGauge renders a continuous [0..1] progress or slider track with optional thumb and label.
	CmdGauge
	// CmdSparkline renders a series of normalized [0..1] values as a sparkline or histogram.
	CmdSparkline
)

// DrawCmd is a backend-agnostic rendering instruction emitted during a UI frame.
type DrawCmd struct {
	Kind      DrawCmdKind
	Layer     Layer
	Bounds    Rect
	Clip      Rect
	Text      string
	Align     Align
	Style     WidgetStyle
	Border    BorderStyle
	Fraction  float64
	ShowThumb bool
	Values    []float64
	Histogram bool

	// rowW is non-zero for a command that belongs to a popup row laid out
	// rowW cells wide. Rows are widened to the popup's content width once
	// that is known.
	rowW int
}

// DrawList collects ordered rendering primitives for a single frame.
type DrawList struct {
	layers    [layerCount][]DrawCmd
	clipStack []Rect
	curLayer  Layer
	values    []float64 // per-frame storage for sparkline values
}

// NewDrawList constructs an empty DrawList with a default unbounded clip rect.
func NewDrawList(screen BoundsProvider) *DrawList {
	dl := &DrawList{}
	dl.Reset(Rect{X: 0, Y: 0, W: 1000, H: 1000})
	if screen != nil {
		dl.Reset(screen.Bounds())
	}
	return dl
}

// BoundsProvider supplies a bounding rectangle.
type BoundsProvider interface {
	Bounds() Rect
}

// Reset clears all recorded commands and resets the clip stack to rootClip.
func (dl *DrawList) Reset(rootClip Rect) {
	for i := range dl.layers {
		dl.layers[i] = dl.layers[i][:0]
	}
	dl.values = dl.values[:0]
	dl.clipStack = append(dl.clipStack[:0], rootClip)
	dl.curLayer = LayerWindow
}

// SetLayer sets the active layer for subsequent Add* calls.
func (dl *DrawList) SetLayer(l Layer) {
	if l < layerCount {
		dl.curLayer = l
	}
}

// Layer returns the currently active layer.
func (dl *DrawList) Layer() Layer {
	return dl.curLayer
}

// PushClipRect intersects r with the current clip rectangle and pushes it onto the stack.
func (dl *DrawList) PushClipRect(r Rect) Rect {
	cur := dl.CurrentClip()
	clipped := cur.Intersect(r)
	dl.clipStack = append(dl.clipStack, clipped)
	return clipped
}

// PushClipRectUnclipped pushes r directly onto the clip stack without intersecting the parent clip.
// This is used for floating panels and tooltips that live in screen space.
func (dl *DrawList) PushClipRectUnclipped(r Rect) Rect {
	dl.clipStack = append(dl.clipStack, r)
	return r
}

// PopClipRect restores the previous clip rectangle on the stack.
func (dl *DrawList) PopClipRect() {
	if len(dl.clipStack) > 1 {
		dl.clipStack = dl.clipStack[:len(dl.clipStack)-1]
	}
}

// CurrentClip returns the active clipping rectangle.
func (dl *DrawList) CurrentClip() Rect {
	if len(dl.clipStack) == 0 {
		return Rect{X: 0, Y: 0, W: 1000, H: 1000}
	}
	return dl.clipStack[len(dl.clipStack)-1]
}

func (dl *DrawList) appendCmd(cmd DrawCmd) {
	cmd.Layer = dl.curLayer
	cmd.Clip = dl.CurrentClip()
	if cmd.Clip.Empty() || cmd.Bounds.Intersect(cmd.Clip).Empty() {
		return
	}
	dl.layers[dl.curLayer] = append(dl.layers[dl.curLayer], cmd)
}

// reserve appends cmd without culling it, and returns its index in the current
// layer so that its bounds can be patched once they are known.
func (dl *DrawList) reserve(cmd DrawCmd) int {
	cmd.Layer = dl.curLayer
	cmd.Clip = dl.CurrentClip()
	dl.layers[dl.curLayer] = append(dl.layers[dl.curLayer], cmd)
	return len(dl.layers[dl.curLayer]) - 1
}

func (dl *DrawList) layerLen(l Layer) int {
	return len(dl.layers[l])
}

func (dl *DrawList) patchBounds(l Layer, idx int, bounds Rect) {
	if idx >= 0 && idx < len(dl.layers[l]) {
		dl.layers[l][idx].Bounds = bounds
	}
}

// settle finishes commands [start, end) of layer l that were recorded under
// the placeholder clip open: it moves them by (dx, dy) and clips them to
// screen. Narrower clips (a child region inside a popup) move with their
// commands. The index ranges in skip belong to nested popups, already settled.
func (dl *DrawList) settle(l Layer, start, end int, skip [][2]int, dx, dy int, open, screen Rect) {
	cmds := dl.layers[l]
	for i := max(0, start); i < min(end, len(cmds)); i++ {
		skipped := false
		for _, s := range skip {
			if i >= s[0] && i < s[1] {
				skipped = true
				break
			}
		}
		if skipped {
			continue
		}
		cmds[i].Bounds.X += dx
		cmds[i].Bounds.Y += dy
		if cmds[i].Clip == open {
			cmds[i].Clip = screen
			continue
		}
		cmds[i].Clip.X += dx
		cmds[i].Clip.Y += dy
		cmds[i].Clip = cmds[i].Clip.Intersect(screen)
	}
}

// hide makes commands [start, end) of layer l draw nothing, without moving
// the commands after them.
func (dl *DrawList) hide(l Layer, start, end int) {
	cmds := dl.layers[l]
	for i := max(0, start); i < min(end, len(cmds)); i++ {
		cmds[i].Clip = Rect{}
	}
}

// markRows marks the commands added to the current layer since index start
// as belonging to a popup row laid out rowW cells wide.
func (dl *DrawList) markRows(start, rowW int) {
	cmds := dl.layers[dl.curLayer]
	for i := max(0, start); i < len(cmds); i++ {
		cmds[i].rowW = rowW
	}
}

// widenRows widens the row commands in [start, end) of layer l that were laid
// out narrower than width, leaving the index ranges in skip alone.
func (dl *DrawList) widenRows(l Layer, start, end int, skip [][2]int, width int) {
	cmds := dl.layers[l]
next:
	for i := max(0, start); i < min(end, len(cmds)); i++ {
		for _, s := range skip {
			if i >= s[0] && i < s[1] {
				continue next
			}
		}
		if w := cmds[i].rowW; w > 0 && w < width {
			cmds[i].Bounds.W += width - w
		}
	}
}

// restyle gives commands [start, end) of layer l the style of a closed menu
// title: text takes style, and when dropFill is set the highlight rectangles
// stop drawing.
func (dl *DrawList) restyle(l Layer, start, end int, style WidgetStyle, dropFill bool) {
	cmds := dl.layers[l]
	for i := max(0, start); i < min(end, len(cmds)); i++ {
		if dropFill && cmds[i].Kind == CmdRect {
			cmds[i].Clip = Rect{}
			continue
		}
		cmds[i].Style = style
	}
}

// AddRect emits a filled rectangle primitive.
func (dl *DrawList) AddRect(bounds Rect, style WidgetStyle) {
	dl.appendCmd(DrawCmd{
		Kind:   CmdRect,
		Bounds: bounds,
		Style:  style,
	})
}

// AddBox emits a bordered box primitive with optional title text.
func (dl *DrawList) AddBox(bounds Rect, border BorderStyle, title string, style WidgetStyle) {
	dl.appendCmd(DrawCmd{
		Kind:   CmdBox,
		Bounds: bounds,
		Border: border,
		Text:   title,
		Style:  style,
	})
}

// AddText emits a positioned text primitive aligned within bounds.
func (dl *DrawList) AddText(bounds Rect, text string, align Align, style WidgetStyle) {
	if text == "" || bounds.Empty() {
		return
	}
	dl.appendCmd(DrawCmd{
		Kind:   CmdText,
		Bounds: bounds,
		Text:   text,
		Align:  align,
		Style:  style,
	})
}

// AddTextAt emits left-aligned single-row text starting at p.
func (dl *DrawList) AddTextAt(p Point, width int, text string, style WidgetStyle) {
	if width <= 0 {
		width = len(text)
	}
	dl.AddText(Rect{X: p.X, Y: p.Y, W: width, H: 1}, text, AlignLeft, style)
}

// AddLine emits a horizontal or vertical line primitive occupying bounds.
func (dl *DrawList) AddLine(bounds Rect, style WidgetStyle) {
	dl.appendCmd(DrawCmd{
		Kind:   CmdLine,
		Bounds: bounds,
		Style:  style,
	})
}

// AddGauge emits a fractional [0..1] progress/slider bar primitive.
func (dl *DrawList) AddGauge(bounds Rect, fraction float64, showThumb bool, overlay string, style WidgetStyle) {
	if fraction < 0 {
		fraction = 0
	} else if fraction > 1 {
		fraction = 1
	}
	dl.appendCmd(DrawCmd{
		Kind:      CmdGauge,
		Bounds:    bounds,
		Fraction:  fraction,
		ShowThumb: showThumb,
		Text:      overlay,
		Style:     style,
	})
}

// AddSparkline emits a sparkline or bar-histogram primitive for normalized [0..1] values.
func (dl *DrawList) AddSparkline(bounds Rect, values []float64, histogram bool, overlay string, style WidgetStyle) {
	dl.addSparkline(bounds, values, 0, 1, histogram, overlay, style)
}

// addSparkline emits a sparkline of (values-minV)/span clamped to [0..1]. The
// normalized copy lives in storage that the draw list reuses every frame.
func (dl *DrawList) addSparkline(bounds Rect, values []float64, minV, span float64, histogram bool, overlay string, style WidgetStyle) {
	if bounds.Empty() || len(values) == 0 {
		return
	}
	start := len(dl.values)
	for _, v := range values {
		dl.values = append(dl.values, max(0, min(1, (v-minV)/span)))
	}
	copied := dl.values[start:len(dl.values):len(dl.values)]
	dl.appendCmd(DrawCmd{
		Kind:      CmdSparkline,
		Bounds:    bounds,
		Values:    copied,
		Histogram: histogram,
		Text:      overlay,
		Style:     style,
	})
}

// Commands returns all recorded DrawCmd items ordered from LayerBackground to LayerOverlay.
// The command structs are copied, but Values slices are shared with the draw
// list, which reuses their storage on the next Reset or BeginFrame. Use
// Snapshot to keep a frame beyond that, or to publish it to another goroutine.
func (dl *DrawList) Commands() []DrawCmd {
	total := 0
	for i := range dl.layers {
		total += len(dl.layers[i])
	}
	out := make([]DrawCmd, 0, total)
	for i := range dl.layers {
		out = append(out, dl.layers[i]...)
	}
	return out
}

// Snapshot returns commands in layer order with independently owned mutable
// data. Call on the DrawList's owner goroutine after completing the frame.
// The result survives Reset, BeginFrame, and mutations through Commands.
// Strings and other immutable values are shared without additional copying.
// After publication, treat the returned slice and its Values slices as read-only
// until all consumers have finished; a snapshot is not a synchronization primitive.
func (dl *DrawList) Snapshot() []DrawCmd {
	return cloneValues(dl.Commands())
}

// SnapshotCommands copies an ordered command slice, including mutable Values.
// The source must not be mutated during this call. Publish the result through
// a channel, atomic.Value, or other synchronization and thereafter treat it as
// read-only. The caller's order is preserved; commands are not sorted by Layer.
func SnapshotCommands(commands []DrawCmd) []DrawCmd {
	return cloneValues(slices.Clone(commands))
}

func cloneValues(commands []DrawCmd) []DrawCmd {
	for i := range commands {
		commands[i].Values = slices.Clone(commands[i].Values)
	}
	return commands
}

// Len returns the total number of draw commands recorded across all layers.
func (dl *DrawList) Len() int {
	total := 0
	for i := range dl.layers {
		total += len(dl.layers[i])
	}
	return total
}

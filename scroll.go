// Copyright (c) 2026 Neomantra Corp.

package ntimgui

// scrollRegion is the state shared by scrollable panels and child regions
// between their Begin and End calls.
type scrollRegion struct {
	id         ID   // Storage key of the scroll offset
	view       Rect // visible content rectangle
	bar        Rect // one-cell-wide scrollbar track
	scrollY    int  // offset used to lay out this frame
	enabled    bool // responds to input and draws a scrollbar
	hovered    bool // mouse is over the region and not occluded
	focusStart int  // len(focusOrder) at Begin, to find the focused widget
}

// beginScrollRegion pushes the clip rectangle and layout scope for a region
// whose content is offset vertically by its stored scroll position. hover is
// the rectangle (in the parent's clip) that receives wheel and page keys.
func (ctx *Context) beginScrollRegion(id ID, hover, view, bar Rect, enabled bool, spacingY int) scrollRegion {
	r := scrollRegion{
		id:         id,
		view:       view,
		bar:        bar,
		enabled:    enabled,
		focusStart: len(ctx.focusOrder),
	}
	if enabled {
		r.scrollY = max(0, ctx.Storage.Int(id, 0))
		r.hovered = ctx.isMouseInRect(hover)
	}
	ctx.DrawList.PushClipRect(view)
	bounds := view
	bounds.Y -= r.scrollY
	bounds.H += r.scrollY
	ctx.PushLayout(bounds, FlowVertical, 1, spacingY)
	ctx.currentLayout().ScrollY = r.scrollY
	return r
}

// endScrollRegion pops the region's layout and clip, applies wheel, page-key,
// focus-reveal and scrollbar-drag input for the next frame, and draws the
// scrollbar when the content overflows. It returns the content height.
func (ctx *Context) endScrollRegion(r scrollRegion) int {
	child := ctx.PopLayout()
	ctx.DrawList.PopClipRect()
	contentH := max(0, child.MaxY-child.Bounds.Y)
	if !r.enabled {
		return contentH
	}
	maxScroll := max(0, contentH-r.view.H)
	scroll := r.scrollY

	focusInside := ctx.focusIndex >= r.focusStart && ctx.focusIndex < len(ctx.focusOrder)
	if maxScroll > 0 {
		if r.hovered && ctx.Input.WheelY != 0 && !ctx.wheelUsed {
			scroll += ctx.Input.WheelY
			ctx.wheelUsed = true
		}
		if (r.hovered || focusInside) && !ctx.pageKeyUsed {
			page := max(1, r.view.H-1)
			for _, k := range ctx.Input.Keys {
				switch k {
				case KeyPageDown:
					scroll += page
					ctx.pageKeyUsed = true
				case KeyPageUp:
					scroll -= page
					ctx.pageKeyUsed = true
				}
			}
		}
		// Keep a widget that just received keyboard focus inside the view.
		if ctx.revealFocus && focusInside && !ctx.focusRect.Empty() {
			if ctx.focusRect.Y < r.view.Y {
				scroll -= r.view.Y - ctx.focusRect.Y
			} else if ctx.focusRect.Bottom() > r.view.Bottom() {
				scroll += ctx.focusRect.Bottom() - r.view.Bottom()
			}
		}

		thumbH := max(1, r.view.H*r.view.H/max(1, contentH))
		thumbH = min(thumbH, r.bar.H)
		travel := max(0, r.bar.H-thumbH)
		barID := hashString(r.id, "##bar")
		if ctx.isMouseInRect(r.bar) && (ctx.Active == 0 || ctx.Active == barID) {
			ctx.Hot = barID
			if ctx.Input.MousePressed {
				ctx.Active = barID
			}
		}
		if ctx.Active == barID && (ctx.Input.MouseDown || ctx.Input.MousePressed) {
			if travel > 0 {
				pos := max(0, min(travel, ctx.Input.MouseY-r.bar.Y-thumbH/2))
				// Round to nearest so the ends of the track reach the ends of the content.
				scroll = (pos*maxScroll + travel/2) / travel
			}
		}

		thumbY := r.bar.Y
		if travel > 0 {
			thumbY += travel * min(r.scrollY, maxScroll) / maxScroll
		}
		style := ctx.scrollbarStyle(ctx.Active == barID || ctx.Hot == barID)
		for y := thumbY; y < thumbY+thumbH; y++ {
			ctx.DrawList.AddText(Rect{X: r.bar.X, Y: y, W: 1, H: 1}, "█", AlignLeft, style)
		}
	}

	scroll = max(0, min(maxScroll, scroll))
	if scroll != r.scrollY || ctx.Storage.Int(r.id, 0) != scroll {
		ctx.Storage.SetInt(r.id, scroll)
	}
	ctx.Storage.SetInt(hashString(r.id, "##max"), maxScroll)
	return contentH
}

// scrollbarStyle returns the style of a scrollbar thumb.
func (ctx *Context) scrollbarStyle(engaged bool) WidgetStyle {
	src := ctx.Theme.Normal
	if engaged {
		src = ctx.Theme.Active
	}
	fg := src.Accent
	if fg.IsZero() {
		fg = src.FG
	}
	fg.A = 255
	return WidgetStyle{FG: fg}
}

// ChildConfig configures a scrollable child region created with BeginChild.
type ChildConfig struct {
	Border   bool
	SpacingY int
}

// ChildOption modifies a ChildConfig.
type ChildOption func(*ChildConfig)

// WithChildBorder enables or disables the border drawn around a child region.
func WithChildBorder(border bool) ChildOption {
	return func(cfg *ChildConfig) {
		cfg.Border = border
	}
}

// WithChildSpacing sets the vertical spacing between widgets inside a child region.
func WithChildSpacing(spacingY int) ChildOption {
	return func(cfg *ChildConfig) {
		cfg.SpacingY = max(0, spacingY)
	}
}

type childFrame struct {
	bounds Rect
	region scrollRegion
}

// BeginChild starts a scrollable region of (width, height) cells at the layout
// cursor. Widgets declared until the matching EndChild are laid out inside it,
// clipped to it, and scroll vertically with the mouse wheel, PageUp/PageDown,
// keyboard focus, or by dragging the scrollbar that appears when the content
// overflows. A width or height <= 0 uses the space remaining in the parent.
//
// It returns false when no part of the region is visible, so callers may skip
// expensive content. Callers must always call EndChild, whatever it returns.
func (ctx *Context) BeginChild(name string, width, height int, opts ...ChildOption) bool {
	cfg := ChildConfig{Border: true}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if width <= 0 {
		width = ctx.AvailableWidth()
	}
	if height <= 0 {
		height = ctx.AvailableHeight()
	}
	_, id := ctx.GetID(name)
	bounds := ctx.AllocateRect(width, height)
	recordStatic(ctx, bounds)
	scrollID := hashString(id, "##scroll")

	view := bounds
	bar := Rect{X: bounds.Right() - 1, Y: bounds.Y, W: 1, H: bounds.H}
	if cfg.Border {
		ctx.DrawList.AddBox(bounds, ctx.Theme.Border, "", ctx.Theme.Input)
		view = bounds.Inset(1, 1)
		bar.Y, bar.H = view.Y, view.H
	} else if ctx.Storage.Int(hashString(scrollID, "##max"), 0) > 0 {
		view.W = max(0, view.W-1) // keep content clear of the scrollbar column
	}

	ctx.PushID(name)
	region := ctx.beginScrollRegion(scrollID, bounds, view, bar, true, cfg.SpacingY)
	ctx.childStack = append(ctx.childStack, childFrame{bounds: bounds, region: region})
	return !view.Intersect(ctx.DrawList.CurrentClip()).Empty()
}

// EndChild closes the region started by the matching BeginChild. Afterwards
// LastWidgetRect is the rectangle of the whole child region.
func (ctx *Context) EndChild() {
	if len(ctx.childStack) == 0 {
		return
	}
	cf := ctx.childStack[len(ctx.childStack)-1]
	ctx.childStack = ctx.childStack[:len(ctx.childStack)-1]
	ctx.endScrollRegion(cf.region)
	ctx.PopID()
	recordStatic(ctx, cf.bounds)
}

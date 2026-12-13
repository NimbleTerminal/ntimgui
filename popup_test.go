// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"image"
	"strings"
	"testing"
)

// click runs a press frame and a release frame at (x, y).
func click(ctx *Context, x, y int, build func()) {
	press(ctx, x, y)
	build()
	release(ctx, x, y)
	build()
}

func key(ctx *Context, k KeyCode, build func()) {
	ctx.Input.Keys = append(ctx.Input.Keys, k)
	build()
}

func renderGlyph(ctx *Context) string {
	w, h := ctx.ScreenSize()
	g := NewGlyphBackend(w, h)
	g.Render(ctx.DrawList)
	var sb strings.Builder
	for y := 0; y < h; y++ {
		sb.WriteString(strings.TrimRight(glyphRow(g, y), " "))
		sb.WriteByte('\n')
	}
	return sb.String()
}

func renderRaster(ctx *Context) *image.RGBA {
	w, h := ctx.ScreenSize()
	return NewRasterBackend(8, 16).RenderToImage(w, h, ctx.DrawList)
}

// popupUI is a small screen: an opener button, a popup with two items, and a
// wide button declared after the popup that lies underneath it.
type popupUI struct {
	ctx                       *Context
	alpha, beta, under, far   int
	openRect, underRect, farR Rect
	popupOpen                 bool
	underHot                  bool
}

func newPopupUI() *popupUI {
	return &popupUI{ctx: New(WithScreenSize(40, 12), WithTheme(HUDTheme()))}
}

func (u *popupUI) build() {
	ctx := u.ctx
	runFrame(ctx, func() {
		if ctx.Button("Open") {
			ctx.OpenPopup("actions")
		}
		u.openRect = ctx.LastWidgetRect
		u.popupOpen = false
		if ctx.BeginPopup("actions") {
			u.popupOpen = true
			if ctx.MenuItem("Alpha", "") {
				u.alpha++
			}
			if ctx.MenuItem("Beta", "Ctrl+B") {
				u.beta++
			}
			ctx.EndPopup()
		}
		ctx.Dummy(1, 1)
		if ctx.ButtonSized("Under the popup", 30, 1) {
			u.under++
		}
		u.underRect = ctx.LastWidgetRect
		u.underHot = ctx.IsItemHovered()
		ctx.SetCursorPos(Pt(0, 10))
		if ctx.Button("Far") {
			u.far++
		}
		u.farR = ctx.LastWidgetRect
	})
}

func (u *popupUI) open(t *testing.T) {
	t.Helper()
	u.build()
	click(u.ctx, u.openRect.X+1, u.openRect.Y, u.build)
	u.build()
	if !u.popupOpen {
		t.Fatalf("popup did not open")
	}
}

func TestPopupDrawsAboveLaterWidgetsOnBothBackends(t *testing.T) {
	u := newPopupUI()
	u.build()
	closedGlyph, closedImg := renderGlyph(u.ctx), renderRaster(u.ctx)
	if !strings.Contains(closedGlyph, "Under the popup") || strings.Contains(closedGlyph, "Alpha") {
		t.Fatalf("closed frame:\n%s", closedGlyph)
	}
	u.open(t)
	got := renderGlyph(u.ctx)
	// The popup opens under the button: a box whose first item sits on the
	// row of the wide button declared after it.
	for _, want := range []string{"╭", "Alpha", "Beta", "Ctrl+B", "╯"} {
		if !strings.Contains(got, want) {
			t.Fatalf("open popup is missing %q:\n%s", want, got)
		}
	}
	if u.underRect.Y != 2 {
		t.Fatalf("test layout changed: underRect = %+v", u.underRect)
	}
	rows := strings.Split(got, "\n")
	if !strings.HasPrefix(rows[1], "╭") || !strings.Contains(rows[2], "Alpha") || strings.Contains(rows[2], "Under") && strings.Index(rows[2], "Under") < 8 {
		t.Fatalf("popup is not drawn over the widget beneath it:\n%s", got)
	}
	// Raster: the cell holding the popup's top-left border changed.
	img := renderRaster(u.ctx)
	changed := false
	for py := 16; py < 32 && !changed; py++ {
		for px := 0; px < 16; px++ {
			if img.RGBAAt(px, py) != closedImg.RGBAAt(px, py) {
				changed = true
				break
			}
		}
	}
	if !changed {
		t.Fatalf("raster frame did not change where the popup opened")
	}
	// Popup commands come last, whatever the declaration order.
	cmds := u.ctx.DrawList.Commands()
	lastUnder, firstPopup := -1, -1
	for i, c := range cmds {
		if c.Text == "[ Under the popup ]" {
			lastUnder = i
		}
		if c.Layer == LayerPopup && firstPopup < 0 {
			firstPopup = i
		}
	}
	if lastUnder < 0 || firstPopup < lastUnder {
		t.Fatalf("popup commands (first at %d) do not follow the widget beneath (%d)", firstPopup, lastUnder)
	}
}

func TestPopupOccludesWidgetsBeneathIt(t *testing.T) {
	u := newPopupUI()
	u.open(t)
	// Hover the first item: this cell is also inside "Under the popup".
	x, y := u.underRect.X+3, u.underRect.Y
	drag(u.ctx, x, y)
	u.build()
	if u.underHot {
		t.Fatalf("widget beneath the popup became Hot")
	}
	if !u.ctx.WantCaptureMouse() || !u.ctx.WantCaptureKeyboard() {
		t.Fatalf("open popup must capture mouse (over it) and keyboard")
	}
	click(u.ctx, x, y, u.build)
	if u.alpha != 1 || u.under != 0 {
		t.Fatalf("click on popup item: alpha=%d under=%d, want 1 and 0", u.alpha, u.under)
	}
	u.build()
	if u.popupOpen {
		t.Fatalf("popup stayed open after choosing an item")
	}
	// With the popup closed the same click reaches the widget beneath.
	click(u.ctx, x, y, u.build)
	if u.under != 1 {
		t.Fatalf("widget beneath did not receive the click after the popup closed")
	}
}

func TestPopupClosesOnOutsideClickAndSwallowsIt(t *testing.T) {
	u := newPopupUI()
	u.open(t)
	press(u.ctx, u.farR.X+1, u.farR.Y)
	u.build()
	if u.popupOpen {
		t.Fatalf("popup stayed open after a click outside it")
	}
	if !u.ctx.WantCaptureMouse() {
		t.Fatalf("the dismissing click must be reported as captured")
	}
	release(u.ctx, u.farR.X+1, u.farR.Y)
	u.build()
	if u.far != 0 {
		t.Fatalf("the dismissing click also activated the widget under it")
	}
	click(u.ctx, u.farR.X+1, u.farR.Y, u.build)
	if u.far != 1 {
		t.Fatalf("widget did not work after the popup was dismissed")
	}
}

func TestPopupClosesOnEscapeAndRestoresFocus(t *testing.T) {
	u := newPopupUI()
	u.open(t)
	_, openID := u.ctx.GetID("Open")
	key(u.ctx, KeyEscape, u.build)
	u.build()
	if u.popupOpen {
		t.Fatalf("popup stayed open after Escape")
	}
	if u.ctx.Focus != openID {
		t.Fatalf("focus was not returned to the widget that opened the popup")
	}
	if u.ctx.WantCaptureKeyboard() {
		t.Fatalf("keyboard still captured after the popup closed")
	}
}

func TestPopupKeyboardNavigation(t *testing.T) {
	u := newPopupUI()
	u.build()
	// Tab to the opener and press Enter.
	key(u.ctx, KeyTab, u.build)
	key(u.ctx, KeyEnter, u.build)
	u.build()
	if !u.popupOpen || u.alpha != 0 {
		t.Fatalf("Enter on the opener: open=%v alpha=%d", u.popupOpen, u.alpha)
	}
	// Focus starts on the first item; Down moves to the second; Enter picks it.
	key(u.ctx, KeyDown, u.build)
	key(u.ctx, KeyEnter, u.build)
	if u.beta != 1 || u.alpha != 0 || u.under != 0 {
		t.Fatalf("keyboard pick: alpha=%d beta=%d under=%d", u.alpha, u.beta, u.under)
	}
	u.build()
	if u.popupOpen {
		t.Fatalf("popup stayed open after a keyboard pick")
	}
}

func TestModalBlocksInputBeneath(t *testing.T) {
	ctx := New(WithScreenSize(40, 12), WithTheme(HUDTheme()))
	var outside, ok int
	var outsideRect, okRect Rect
	var open, outsideHot bool
	build := func() {
		runFrame(ctx, func() {
			if ctx.Button("Delete…") {
				ctx.OpenPopup("Confirm")
			}
			if ctx.Button("Outside") {
				outside++
			}
			outsideRect = ctx.LastWidgetRect
			outsideHot = ctx.IsItemHovered()
			open = false
			if ctx.BeginPopupModal("Confirm") {
				open = true
				ctx.Label("Delete the mesh?")
				if ctx.Button("OK") {
					ok++
					ctx.CloseCurrentPopup()
				}
				okRect = ctx.LastWidgetRect
				ctx.SameLine()
				ctx.Button("Cancel")
				ctx.EndPopup()
			}
		})
	}
	build()
	click(ctx, 1, 0, build)
	build()
	if !open {
		t.Fatalf("modal did not open")
	}
	got := renderGlyph(ctx)
	if !strings.Contains(got, "Confirm") || !strings.Contains(got, "Delete the mesh?") {
		t.Fatalf("modal not drawn:\n%s", got)
	}
	// Centered: the content sits around the middle of the 40x12 screen.
	if okRect.Y < 3 || okRect.Y > 8 || okRect.X < 8 || okRect.X > 24 {
		t.Fatalf("modal is not centered: OK button at %+v", okRect)
	}
	if img := renderRaster(ctx); img.RGBAAt(okRect.X*8+4, (okRect.Y-1)*16+8).A == 0 {
		t.Fatalf("raster did not draw the modal")
	}

	// Everything outside the modal is inert, and the click does not dismiss it.
	drag(ctx, outsideRect.X+1, outsideRect.Y)
	build()
	if outsideHot {
		t.Fatalf("widget outside the modal became Hot")
	}
	if !ctx.WantCaptureMouse() || !ctx.WantCaptureKeyboard() {
		t.Fatalf("modal must capture mouse and keyboard everywhere")
	}
	click(ctx, outsideRect.X+1, outsideRect.Y, build)
	build()
	if outside != 0 || !open {
		t.Fatalf("click outside modal: outside=%d open=%v", outside, open)
	}

	// Tab only reaches widgets inside the modal.
	_, outsideID := ctx.GetID("Outside")
	for range 5 {
		key(ctx, KeyTab, build)
		if ctx.Focus == outsideID || ctx.Focus == 0 {
			t.Fatalf("Tab left the modal (focus=%d)", ctx.Focus)
		}
	}

	click(ctx, okRect.X+1, okRect.Y, build)
	build()
	if ok != 1 || open {
		t.Fatalf("OK click: ok=%d open=%v", ok, open)
	}
	click(ctx, outsideRect.X+1, outsideRect.Y, build)
	if outside != 1 {
		t.Fatalf("widgets stayed blocked after the modal closed")
	}
}

type menuUI struct {
	ctx                     *Context
	picked                  string
	grid                    bool
	fileRect, editRect      Rect
	fileOpen, editOpen, sub bool
	bodyY                   int
}

func (u *menuUI) build() {
	ctx := u.ctx
	runFrame(ctx, func() {
		u.fileOpen, u.editOpen, u.sub = false, false, false
		if ctx.BeginMainMenuBar() {
			if ctx.BeginMenu("File") {
				u.fileOpen = true
				if ctx.MenuItem("New", "Ctrl+N") {
					u.picked = "New"
				}
				if ctx.BeginMenu("Export") {
					u.sub = true
					if ctx.MenuItem("PNG", "") {
						u.picked = "PNG"
					}
					ctx.EndMenu()
				}
				if ctx.MenuItem("Quit", "") {
					u.picked = "Quit"
				}
				ctx.EndMenu()
			}
			u.fileRect = ctx.LastWidgetRect
			if ctx.BeginMenu("Edit") {
				u.editOpen = true
				if ctx.MenuItemChecked("Grid", "", &u.grid) {
					u.picked = "Grid"
				}
				ctx.EndMenu()
			}
			u.editRect = ctx.LastWidgetRect
			ctx.EndMainMenuBar()
		}
		ctx.Label("body")
		u.bodyY = ctx.LastWidgetRect.Y
	})
}

func TestMenuBar(t *testing.T) {
	u := &menuUI{ctx: New(WithScreenSize(40, 12))}
	u.build()
	if got := renderGlyph(u.ctx); !strings.HasPrefix(got, " File  Edit") {
		t.Fatalf("menu bar row:\n%s", got)
	}
	if u.bodyY != 1 {
		t.Fatalf("content after the menu bar starts on row %d, want 1", u.bodyY)
	}
	if img := renderRaster(u.ctx); img.RGBAAt(39*8+4, 8).A == 0 {
		t.Fatalf("raster menu bar does not span the screen")
	}

	click(u.ctx, u.fileRect.X+1, 0, u.build)
	u.build()
	if !u.fileOpen || u.editOpen {
		t.Fatalf("after clicking File: file=%v edit=%v", u.fileOpen, u.editOpen)
	}
	got := renderGlyph(u.ctx)
	for _, want := range []string{"New", "Ctrl+N", "Export", "▸", "Quit"} {
		if !strings.Contains(got, want) {
			t.Fatalf("File menu is missing %q:\n%s", want, got)
		}
	}

	// Hovering another title while a menu is open switches to it.
	drag(u.ctx, u.editRect.X+1, 0)
	u.build()
	u.build()
	if u.fileOpen || !u.editOpen {
		t.Fatalf("hover switch: file=%v edit=%v", u.fileOpen, u.editOpen)
	}
	if got := renderGlyph(u.ctx); !strings.Contains(got, "Grid") || strings.Contains(got, "Quit") {
		t.Fatalf("Edit menu not shown alone:\n%s", got)
	}
	// A checked item toggles and closes the menu.
	click(u.ctx, u.editRect.X+2, 2, u.build)
	u.build()
	if !u.grid || u.picked != "Grid" || u.editOpen {
		t.Fatalf("checked item: grid=%v picked=%q open=%v", u.grid, u.picked, u.editOpen)
	}
	click(u.ctx, u.editRect.X+1, 0, u.build)
	u.build()
	if got := renderGlyph(u.ctx); !strings.Contains(got, "✓ Grid") {
		t.Fatalf("checked item has no check mark:\n%s", got)
	}
	// Clicking the open menu's title closes it.
	click(u.ctx, u.editRect.X+1, 0, u.build)
	u.build()
	if u.editOpen {
		t.Fatalf("clicking an open menu title did not close it")
	}
}

func TestSubmenu(t *testing.T) {
	u := &menuUI{ctx: New(WithScreenSize(40, 12))}
	u.build()
	click(u.ctx, u.fileRect.X+1, 0, u.build)
	u.build()
	// Rows: 1 border, 2 New, 3 Export, 4 Quit.
	drag(u.ctx, u.fileRect.X+3, 3)
	u.build()
	u.build()
	if !u.sub {
		t.Fatalf("hovering a submenu item did not open it:\n%s", renderGlyph(u.ctx))
	}
	got := renderGlyph(u.ctx)
	row := -1
	for i, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "PNG") {
			row = i
		}
	}
	if row < 0 {
		t.Fatalf("submenu not drawn:\n%s", got)
	}
	col := []rune(strings.Split(got, "\n")[row])
	x := strings.Index(string(col), "PNG")
	x = len([]rune(string(col)[:x]))
	click(u.ctx, x+1, row, u.build)
	u.build()
	if u.picked != "PNG" || u.fileOpen || u.sub {
		t.Fatalf("submenu pick: picked=%q file=%v sub=%v", u.picked, u.fileOpen, u.sub)
	}
}

func TestDropdownOpensOverWidgetsBelow(t *testing.T) {
	ctx := New(WithScreenSize(40, 14), WithTheme(HUDTheme()))
	quality, mesh, tab := 0, 0, 0
	var ddRect, listRect Rect
	var changed bool
	items := []string{"Low", "Medium", "High", "Ultra"}
	build := func() {
		runFrame(ctx, func() {
			changed = ctx.Dropdown("Quality", &quality, items) || changed
			ddRect = ctx.LastWidgetRect
			ctx.TabBar("tabs", &tab, []string{"One", "Two", "Three"})
			ctx.ListBox("Meshes", &mesh, []string{"a", "b", "c", "d"}, 6)
			listRect = ctx.LastWidgetRect
		})
	}
	build()
	if got := renderGlyph(ctx); !strings.Contains(got, "Low ▾") || !strings.Contains(got, "Quality") {
		t.Fatalf("closed dropdown:\n%s", got)
	}
	click(ctx, ddRect.X+2, ddRect.Y, build)
	build()
	got := renderGlyph(ctx)
	for _, it := range items {
		if !strings.Contains(got, it) {
			t.Fatalf("open dropdown is missing %q:\n%s", it, got)
		}
	}
	// "High" is the third item: rows are border, Low, Medium, High. Those
	// rows overlap the TabBar and the ListBox declared after the dropdown.
	y := ddRect.Bottom() + 3
	if y < listRect.Y {
		t.Fatalf("test layout changed: item row %d is above the list %+v", y, listRect)
	}
	click(ctx, ddRect.X+3, y, build)
	build()
	if quality != 2 || !changed {
		t.Fatalf("dropdown pick: quality=%d changed=%v", quality, changed)
	}
	if mesh != 0 || tab != 0 {
		t.Fatalf("widgets under the dropdown were clicked: mesh=%d tab=%d", mesh, tab)
	}
	if got := renderGlyph(ctx); strings.Contains(got, "Ultra") || !strings.Contains(got, "High ▾") {
		t.Fatalf("dropdown did not close on pick:\n%s", got)
	}
	// Left/Right change the selection without opening the list.
	_, id := ctx.GetID("Quality")
	ctx.SetFocus(id)
	key(ctx, KeyRight, build)
	if quality != 3 {
		t.Fatalf("Right arrow: quality=%d, want 3", quality)
	}
}

func TestPopupAutoSizesAndStaysOnScreen(t *testing.T) {
	ctx := New(WithScreenSize(30, 8), WithTheme(HUDTheme()))
	var rect Rect
	build := func() {
		runFrame(ctx, func() {
			ctx.SetCursorPos(Pt(22, 6))
			if ctx.Button("Menu") {
				ctx.OpenPopup("m")
			}
			if ctx.BeginPopup("m") {
				ctx.MenuItem("A fairly long item", "")
				ctx.MenuItem("Short", "")
				ctx.MenuItem("Third", "")
				ctx.EndPopup()
				rect = ctx.LastWidgetRect
			}
		})
	}
	build()
	click(ctx, 23, 6, build)
	build()
	build()
	if rect.W != displayWidth("A fairly long item")+2+4 || rect.H != 5 {
		t.Fatalf("popup rect %+v does not fit its content", rect)
	}
	if rect.X < 0 || rect.Y < 0 || rect.Right() > 30 || rect.Bottom() > 8 {
		t.Fatalf("popup rect %+v leaves the 30x8 screen", rect)
	}
}

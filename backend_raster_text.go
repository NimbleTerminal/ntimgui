// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"image"
	"image/draw"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// glyphScale returns the whole-number factor by which the built-in 7x13 font
// is enlarged to suit the cell size, so text stays legible on HiDPI cells
// (2x at 18x36) and every font pixel stays a crisp square. A font supplied
// with WithFontFace is drawn at its own size.
func (b *RasterBackend) glyphScale() int {
	if b.face != font.Face(basicfont.Face7x13) {
		return 1
	}
	return max(1, min(b.cellW/7, b.cellH/13))
}

// drawRasterText draws one row of text. Every rune is placed on the cell grid:
// a single-width rune occupies cellW pixels and a wide rune 2*cellW, whatever
// the font's own advance, so columns match GlyphBackend and hit-test
// rectangles at any cell size.
func (b *RasterBackend) drawRasterText(dst draw.Image, pxBounds, pxClip image.Rectangle, text string, align Align, fg RGBA) {
	if text == "" || fg.A == 0 {
		return
	}
	vis := pxBounds.Intersect(pxClip)
	if vis.Empty() {
		return
	}

	cells := displayWidth(text)
	x := pxBounds.Min.X
	switch align {
	case AlignCenter:
		if pxBounds.Dx()%b.cellW == 0 {
			// Whole cells: round exactly as GlyphBackend does.
			x += (pxBounds.Dx()/b.cellW - cells) / 2 * b.cellW
		} else {
			x += (pxBounds.Dx() - cells*b.cellW) / 2
		}
	case AlignRight:
		x = pxBounds.Max.X - cells*b.cellW
	}
	top := pxBounds.Min.Y + (pxBounds.Dy()-b.cellH)/2

	for _, r := range text {
		w := runeCells(r)
		if w <= 0 {
			continue
		}
		cell := image.Rect(x, top, x+w*b.cellW, top+b.cellH)
		x = cell.Max.X
		if cell.Min.X >= vis.Max.X {
			break
		}
		if r == ' ' || cell.Max.X <= vis.Min.X {
			continue
		}
		if !b.drawSymbol(dst, vis, cell, r, fg) {
			b.drawFontGlyph(dst, vis, cell, r, fg)
		}
	}
}

// drawFontGlyph draws r from the font face, centered in cell and enlarged by
// glyphScale. Runes the face lacks draw its replacement glyph.
func (b *RasterBackend) drawFontGlyph(dst draw.Image, vis, cell image.Rectangle, r rune, fg RGBA) {
	metrics := b.face.Metrics()
	ascent := metrics.Ascent.Ceil()
	fontH := ascent + metrics.Descent.Ceil()
	adv, ok := b.face.GlyphAdvance(r)
	if !ok {
		r = '�'
		adv, _ = b.face.GlyphAdvance(r)
	}
	s := b.glyphScale()
	ox := cell.Min.X + (cell.Dx()-adv.Ceil()*s)/2
	oy := cell.Min.Y + (cell.Dy()-fontH*s)/2

	dr, mask, maskp, _, ok := b.face.Glyph(fixed.P(0, ascent), r)
	if !ok {
		return
	}
	for py := dr.Min.Y; py < dr.Max.Y; py++ {
		for px := dr.Min.X; px < dr.Max.X; px++ {
			_, _, _, a := mask.At(maskp.X+px-dr.Min.X, maskp.Y+py-dr.Min.Y).RGBA()
			if a == 0 {
				continue
			}
			c := fg
			c.A = uint8(uint32(fg.A) * (a >> 8) / 255)
			block := image.Rect(ox+px*s, oy+py*s, ox+(px+1)*s, oy+(py+1)*s)
			fillRectAlpha(dst, block.Intersect(vis), c)
		}
	}
}

// boxArms describes a box-drawing rune by the arms that leave the cell centre.
type boxArms struct {
	up, down, left, right, heavy bool
}

var boxRunes = map[rune]boxArms{
	'─': {left: true, right: true},
	'│': {up: true, down: true},
	'┌': {down: true, right: true},
	'┐': {down: true, left: true},
	'└': {up: true, right: true},
	'┘': {up: true, left: true},
	'╭': {down: true, right: true},
	'╮': {down: true, left: true},
	'╰': {up: true, right: true},
	'╯': {up: true, left: true},
	'├': {up: true, down: true, right: true},
	'┤': {up: true, down: true, left: true},
	'┬': {down: true, left: true, right: true},
	'┴': {up: true, left: true, right: true},
	'┼': {up: true, down: true, left: true, right: true},
	// Heavy and double lines are both drawn as thick lines.
	'━': {left: true, right: true, heavy: true},
	'┃': {up: true, down: true, heavy: true},
	'┏': {down: true, right: true, heavy: true},
	'┓': {down: true, left: true, heavy: true},
	'┗': {up: true, right: true, heavy: true},
	'┛': {up: true, left: true, heavy: true},
	'┣': {up: true, down: true, right: true, heavy: true},
	'┫': {up: true, down: true, left: true, heavy: true},
	'┳': {down: true, left: true, right: true, heavy: true},
	'┻': {up: true, left: true, right: true, heavy: true},
	'╋': {up: true, down: true, left: true, right: true, heavy: true},
	'═': {left: true, right: true, heavy: true},
	'║': {up: true, down: true, heavy: true},
	'╔': {down: true, right: true, heavy: true},
	'╗': {down: true, left: true, heavy: true},
	'╚': {up: true, right: true, heavy: true},
	'╝': {up: true, left: true, heavy: true},
	'╠': {up: true, down: true, right: true, heavy: true},
	'╣': {up: true, down: true, left: true, heavy: true},
	'╦': {down: true, left: true, right: true, heavy: true},
	'╩': {up: true, left: true, right: true, heavy: true},
	'╬': {up: true, down: true, left: true, right: true, heavy: true},
}

// drawSymbol draws r procedurally, scaled to the cell, and reports whether it
// knows the rune. It covers the status glyphs, arrows, block elements and
// box-drawing characters that TUI code uses and bitmap fonts usually lack.
func (b *RasterBackend) drawSymbol(dst draw.Image, vis, cell image.Rectangle, r rune, fg RGBA) bool {
	// Shapes made of pixel-aligned rectangles stay crisp.
	fill := func(x0, y0, x1, y1 int, c RGBA) {
		fillRectAlpha(dst, image.Rect(x0, y0, x1, y1).Intersect(cell).Intersect(vis), c)
	}
	w, h := cell.Dx(), cell.Dy()
	eighthW := func(n int) int { return max(1, w*n/8) }
	eighthH := func(n int) int { return max(1, h*n/8) }
	shade := func(alpha uint32) RGBA {
		c := fg
		c.A = uint8(uint32(fg.A) * alpha / 255)
		return c
	}
	switch r {
	case '█':
		fill(cell.Min.X, cell.Min.Y, cell.Max.X, cell.Max.Y, fg)
		return true
	case '▀':
		fill(cell.Min.X, cell.Min.Y, cell.Max.X, cell.Min.Y+h/2, fg)
		return true
	case '▐':
		fill(cell.Min.X+w/2, cell.Min.Y, cell.Max.X, cell.Max.Y, fg)
		return true
	case '░':
		fill(cell.Min.X, cell.Min.Y, cell.Max.X, cell.Max.Y, shade(64))
		return true
	case '▒':
		fill(cell.Min.X, cell.Min.Y, cell.Max.X, cell.Max.Y, shade(128))
		return true
	case '▓':
		fill(cell.Min.X, cell.Min.Y, cell.Max.X, cell.Max.Y, shade(191))
		return true
	}
	if r >= '▁' && r <= '▇' { // lower one eighth .. seven eighths
		fill(cell.Min.X, cell.Max.Y-eighthH(int(r-'▁')+1), cell.Max.X, cell.Max.Y, fg)
		return true
	}
	if r >= '▉' && r <= '▏' { // left seven eighths .. one eighth
		fill(cell.Min.X, cell.Min.Y, cell.Min.X+eighthW(7-int(r-'▉')), cell.Max.Y, fg)
		return true
	}
	if arms, ok := boxRunes[r]; ok {
		t := max(1, int(math.Round(float64(w)/8)))
		if arms.heavy {
			t = max(2, t*2)
		}
		mx := cell.Min.X + (w-t)/2
		my := cell.Min.Y + (h-t)/2
		if arms.left {
			fill(cell.Min.X, my, mx+t, my+t, fg)
		}
		if arms.right {
			fill(mx, my, cell.Max.X, my+t, fg)
		}
		if arms.up {
			fill(mx, cell.Min.Y, mx+t, my+t, fg)
		}
		if arms.down {
			fill(mx, my, mx+t, cell.Max.Y, fg)
		}
		return true
	}

	// Everything else is an antialiased shape in cell-local pixel coordinates.
	cw, ch := float64(w), float64(h)
	cx, cy := cw/2, ch/2
	R := math.Min(cw*0.42, ch*0.26)
	stroke := math.Max(1, R*0.3)
	pen := math.Max(1.2, cw*0.16)
	dist := func(x, y float64) float64 { return math.Hypot(x-cx, y-cy) }
	segment := func(x, y, x0, y0, x1, y1 float64) float64 {
		dx, dy := x1-x0, y1-y0
		t := ((x-x0)*dx + (y-y0)*dy) / (dx*dx + dy*dy)
		t = math.Max(0, math.Min(1, t))
		return math.Hypot(x-(x0+t*dx), y-(y0+t*dy))
	}
	diamond := func(x, y float64) float64 { return math.Abs(x-cx)/R + math.Abs(y-cy)/(R*1.25) }

	var inside func(x, y float64) bool
	switch r {
	case '●', '◉':
		inside = func(x, y float64) bool { return dist(x, y) <= R }
	case '○':
		inside = func(x, y float64) bool { d := dist(x, y); return d <= R && d >= R-stroke }
	case '◌':
		inside = func(x, y float64) bool {
			d := dist(x, y)
			if d > R || d < R-stroke {
				return false
			}
			ang := math.Atan2(y-cy, x-cx) + 2*math.Pi
			return math.Mod(ang, math.Pi/4) < math.Pi/8
		}
	case '◐':
		inside = func(x, y float64) bool { d := dist(x, y); return d <= R && (d >= R-stroke || x <= cx) }
	case '◑':
		inside = func(x, y float64) bool { d := dist(x, y); return d <= R && (d >= R-stroke || x >= cx) }
	case '◆':
		inside = func(x, y float64) bool { return diamond(x, y) <= 1 }
	case '◇':
		inside = func(x, y float64) bool { d := diamond(x, y); return d <= 1 && d >= 1-1.2*stroke/R }
	case '▲', '▴', '▼', '▾':
		y0, y1 := cy-R, cy+R*0.9
		if r == '▾' || r == '▴' {
			y0, y1 = cy-R*0.6, cy+R*0.6
		}
		down := r == '▼' || r == '▾'
		inside = func(x, y float64) bool {
			if y < y0 || y > y1 {
				return false
			}
			f := (y - y0) / (y1 - y0)
			if down {
				f = 1 - f
			}
			return math.Abs(x-cx) <= R*f
		}
	case '▸', '▶', '◂', '◀':
		x0, x1 := cx-R*0.8, cx+R
		left := r == '◂' || r == '◀'
		if left {
			x0, x1 = cx-R, cx+R*0.8
		}
		inside = func(x, y float64) bool {
			if x < x0 || x > x1 {
				return false
			}
			f := (x1 - x) / (x1 - x0)
			if left {
				f = 1 - f
			}
			return math.Abs(y-cy) <= R*f
		}
	case '…':
		rad := math.Max(0.6, cw*0.11)
		inside = func(x, y float64) bool {
			for k := range 3 {
				if math.Hypot(x-cw*(float64(k)+0.5)/3, y-ch*0.72) <= rad {
					return true
				}
			}
			return false
		}
	case '✓', '✔':
		inside = func(x, y float64) bool {
			return segment(x, y, cw*0.12, ch*0.52, cw*0.40, ch*0.68) <= pen/2 ||
				segment(x, y, cw*0.40, ch*0.68, cw*0.90, ch*0.30) <= pen/2
		}
	case '✕', '✗', '×':
		half := math.Min(cw*0.36, ch*0.2)
		inside = func(x, y float64) bool {
			return segment(x, y, cx-half, cy-half, cx+half, cy+half) <= pen/2 ||
				segment(x, y, cx-half, cy+half, cx+half, cy-half) <= pen/2
		}
	case '°':
		outer := math.Max(1.5, cw*0.24)
		inner := outer - math.Max(0.9, cw*0.1)
		inside = func(x, y float64) bool {
			d := math.Hypot(x-cx, y-ch*0.28)
			return d <= outer && d >= inner
		}
	default:
		return false
	}

	// 4x4 supersampling gives each pixel a coverage in sixteenths.
	const n = 4
	area := cell.Intersect(vis)
	for py := area.Min.Y; py < area.Max.Y; py++ {
		for px := area.Min.X; px < area.Max.X; px++ {
			hits := 0
			for sy := range n {
				for sx := range n {
					x := float64(px-cell.Min.X) + (float64(sx)+0.5)/n
					y := float64(py-cell.Min.Y) + (float64(sy)+0.5)/n
					if inside(x, y) {
						hits++
					}
				}
			}
			if hits > 0 {
				c := fg
				c.A = uint8(uint32(fg.A) * uint32(hits) / (n * n))
				blendPixel(dst, px, py, c)
			}
		}
	}
	return true
}

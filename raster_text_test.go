// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"fmt"
	"image"
	"image/color"
	"testing"
)

var cellSizes = [][2]int{{7, 13}, {9, 18}, {12, 24}, {18, 36}, {20, 40}}

func rasterText(cellW, cellH, cols, rows int, bounds Rect, text string, align Align, fg RGBA) *image.RGBA {
	dl := NewDrawList(nil)
	dl.Reset(Rect{W: cols, H: rows})
	dl.AddText(bounds, text, align, WidgetStyle{FG: fg})
	return NewRasterBackend(cellW, cellH).RenderToImage(cols, rows, dl)
}

// ink returns the bounding box of non-transparent pixels inside r and their summed alpha.
func ink(img *image.RGBA, r image.Rectangle) (box image.Rectangle, sum int) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if a := int(img.RGBAAt(x, y).A); a > 0 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
				sum += a
			}
		}
	}
	return box, sum
}

func cellPx(col, row, cellW, cellH int) image.Rectangle {
	return image.Rect(col*cellW, row*cellH, (col+1)*cellW, (row+1)*cellH)
}

func TestRasterTextIsLockedToTheCellGrid(t *testing.T) {
	const text = "iW.g|M"
	for _, size := range cellSizes {
		cw, ch := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", cw, ch), func(t *testing.T) {
			img := rasterText(cw, ch, 12, 3, Rect{X: 3, Y: 1, W: 8, H: 1}, text, AlignLeft, RGB(255, 255, 255))
			total, _ := ink(img, img.Bounds())
			row := image.Rect(3*cw, ch, (3+len(text))*cw, 2*ch)
			if !total.In(row) {
				t.Fatalf("ink %v escapes the text's cells %v", total, row)
			}
			for i, r := range text {
				cell := cellPx(3+i, 1, cw, ch)
				box, sum := ink(img, cell)
				if sum == 0 {
					t.Fatalf("%q has no ink in its cell %v", r, cell)
				}
				// Each glyph is centered on its own cell, never drifting
				// toward a neighbour as the cell grows.
				slackL, slackR := box.Min.X-cell.Min.X, cell.Max.X-box.Max.X
				if r == 'W' || r == 'M' {
					if d := slackL - slackR; d < -2*max(1, cw/7) || d > 2*max(1, cw/7) {
						t.Errorf("%q is off-centre in its cell: %d px left, %d px right", r, slackL, slackR)
					}
				}
			}
		})
	}
}

func TestRasterTextScalesWithTheCell(t *testing.T) {
	base := rasterText(9, 18, 8, 1, Rect{W: 8, H: 1}, "Wg", AlignLeft, RGB(255, 255, 255))
	big := rasterText(18, 36, 8, 1, Rect{W: 8, H: 1}, "Wg", AlignLeft, RGB(255, 255, 255))
	for col := range 2 {
		b1, _ := ink(base, cellPx(col, 0, 9, 18))
		b2, _ := ink(big, cellPx(col, 0, 18, 36))
		if b2.Dx() != 2*b1.Dx() || b2.Dy() != 2*b1.Dy() {
			t.Fatalf("glyph %d: ink is %dx%d at 9x18 and %dx%d at 18x36, want exactly double", col, b1.Dx(), b1.Dy(), b2.Dx(), b2.Dy())
		}
		// Crisp integer scaling: every source pixel becomes a 2x2 block.
		for y := 0; y < b2.Dy(); y++ {
			for x := 0; x < b2.Dx(); x++ {
				want := base.RGBAAt(b1.Min.X+x/2, b1.Min.Y+y/2)
				if got := big.RGBAAt(b2.Min.X+x, b2.Min.Y+y); got != want {
					t.Fatalf("glyph %d pixel (%d,%d) = %v, want %v from the 1x glyph", col, x, y, got, want)
				}
			}
		}
	}
	// Between integer multiples the glyph keeps the lower scale.
	mid := rasterText(12, 24, 8, 1, Rect{W: 8, H: 1}, "W", AlignLeft, RGB(255, 255, 255))
	b1, _ := ink(base, cellPx(0, 0, 9, 18))
	bm, _ := ink(mid, cellPx(0, 0, 12, 24))
	if bm.Size() != b1.Size() {
		t.Fatalf("12x24 glyph ink %v, want the 1x size %v", bm.Size(), b1.Size())
	}
}

func TestRasterTextAlignmentMatchesGlyphBackend(t *testing.T) {
	for _, size := range cellSizes {
		cw, ch := size[0], size[1]
		for _, tc := range []struct {
			text  string
			align Align
			rect  Rect
		}{
			{"MMM", AlignLeft, Rect{X: 2, Y: 0, W: 10, H: 1}},
			{"MMM", AlignCenter, Rect{X: 2, Y: 0, W: 10, H: 1}},
			{"MMMM", AlignCenter, Rect{X: 2, Y: 0, W: 9, H: 1}},
			{"MMM", AlignRight, Rect{X: 2, Y: 0, W: 10, H: 1}},
			{"M日M", AlignCenter, Rect{X: 1, Y: 0, W: 12, H: 1}},
			{"M日M", AlignRight, Rect{X: 1, Y: 0, W: 12, H: 1}},
			{"MMMMMMMMMMMM", AlignCenter, Rect{X: 4, Y: 0, W: 6, H: 1}},
		} {
			name := fmt.Sprintf("%dx%d/%s/%d/%d", cw, ch, tc.text, tc.align, tc.rect.W)
			t.Run(name, func(t *testing.T) {
				dl := NewDrawList(nil)
				dl.Reset(Rect{W: 16, H: 1})
				dl.AddText(tc.rect, tc.text, tc.align, WidgetStyle{FG: RGB(255, 255, 255)})
				glyph := NewGlyphBackend(16, 1)
				glyph.Render(dl)
				img := NewRasterBackend(cw, ch).RenderToImage(16, 1, dl)
				for col := range 16 {
					cell := glyph.Grid().Cell(image.Pt(col, 0)).Text
					_, sum := ink(img, cellPx(col, 0, cw, ch))
					// The second half of a wide rune is an empty grid cell
					// that the raster glyph may cover; skip it.
					if col > 0 && glyph.Grid().Cell(image.Pt(col-1, 0)).Text == "日" {
						continue
					}
					if (cell == "M" || cell == "日") != (sum > 0) {
						t.Errorf("column %d: glyph cell %q, raster ink %d", col, cell, sum)
					}
				}
			})
		}
	}
}

func TestRasterSymbolsAreDrawnNotMissingGlyphBoxes(t *testing.T) {
	white := RGB(255, 255, 255)
	for _, size := range cellSizes {
		cw, ch := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", cw, ch), func(t *testing.T) {
			render := func(r rune) (*image.RGBA, image.Rectangle) {
				img := rasterText(cw, ch, 3, 3, Rect{X: 1, Y: 1, W: 1, H: 1}, string(r), AlignLeft, white)
				return img, cellPx(1, 1, cw, ch)
			}
			missing, cell := render('ℵ') // not in the font, not a known symbol
			for _, r := range "◆◇◐◑◌…✓✕▲▼▴▾▸◂●○◉°█▌▄░─│┌┐└┘├┤┬┴┼╭╮╰╯═║╔╗╚╝━┃┏┓┗┛" {
				img, _ := render(r)
				box, sum := ink(img, img.Bounds())
				if sum == 0 {
					t.Errorf("%q draws nothing", r)
					continue
				}
				if !box.In(cell) {
					t.Errorf("%q ink %v escapes its cell %v", r, box, cell)
				}
				if string(img.Pix) == string(missing.Pix) {
					t.Errorf("%q renders as the missing-glyph box", r)
				}
			}

			half := func(r rune) (left, right, top, bottom int) {
				img, c := render(r)
				midX, midY := (c.Min.X+c.Max.X)/2, (c.Min.Y+c.Max.Y)/2
				_, left = ink(img, image.Rect(c.Min.X, c.Min.Y, midX, c.Max.Y))
				_, right = ink(img, image.Rect(c.Max.X-(midX-c.Min.X), c.Min.Y, c.Max.X, c.Max.Y))
				_, top = ink(img, image.Rect(c.Min.X, c.Min.Y, c.Max.X, midY))
				_, bottom = ink(img, image.Rect(c.Min.X, midY, c.Max.X, c.Max.Y))
				return
			}
			total := func(r rune) int { l, rr, _, _ := half(r); return l + rr }
			if l, r, _, _ := half('◐'); l <= r {
				t.Errorf("◐ should be heavier on the left: %d vs %d", l, r)
			}
			if l, r, _, _ := half('◑'); r <= l {
				t.Errorf("◑ should be heavier on the right: %d vs %d", l, r)
			}
			if total('◆') <= total('◇') || total('●') <= total('○') || total('○') <= total('◌') {
				t.Errorf("filled, outlined and dotted shapes are not ordered by ink: ◆%d ◇%d ●%d ○%d ◌%d",
					total('◆'), total('◇'), total('●'), total('○'), total('◌'))
			}
			if _, _, top, bottom := half('…'); top != 0 || bottom == 0 {
				t.Errorf("… should sit in the lower half: top %d bottom %d", top, bottom)
			}
			if l, r, _, _ := half('▸'); l <= r {
				t.Errorf("▸ should be heavier on the left: %d vs %d", l, r)
			}
			if l, r, _, _ := half('◂'); r <= l {
				t.Errorf("◂ should be heavier on the right: %d vs %d", l, r)
			}
			for _, tri := range []struct {
				r      rune
				wideAt string
			}{{'▲', "bottom"}, {'▼', "top"}} {
				img, c := render(tri.r)
				box, _ := ink(img, c)
				first, _ := ink(img, image.Rect(c.Min.X, box.Min.Y, c.Max.X, box.Min.Y+1))
				last, _ := ink(img, image.Rect(c.Min.X, box.Max.Y-1, c.Max.X, box.Max.Y))
				if (tri.wideAt == "bottom") != (last.Dx() > first.Dx()) {
					t.Errorf("%q should be widest at the %s: first row %d px, last row %d px", tri.r, tri.wideAt, first.Dx(), last.Dx())
				}
			}

			// Box-drawing lines reach the cell edges so neighbours connect.
			edges := func(r rune) string {
				img, c := render(r)
				box, _ := ink(img, c)
				s := ""
				if box.Min.X == c.Min.X {
					s += "L"
				}
				if box.Max.X == c.Max.X {
					s += "R"
				}
				if box.Min.Y == c.Min.Y {
					s += "T"
				}
				if box.Max.Y == c.Max.Y {
					s += "B"
				}
				return s
			}
			for r, want := range map[rune]string{
				'─': "LR", '│': "TB", '┌': "RB", '┐': "LB", '└': "RT", '┘': "LT",
				'├': "RTB", '┤': "LTB", '┬': "LRB", '┴': "LRT", '┼': "LRTB",
				'╭': "RB", '╯': "LT", '═': "LR", '║': "TB", '━': "LR", '┃': "TB", '█': "LRTB",
			} {
				if got := edges(r); got != want {
					t.Errorf("%q touches cell edges %q, want %q", r, got, want)
				}
			}
			// A horizontal run is one unbroken line across cells.
			img := rasterText(cw, ch, 4, 1, Rect{W: 4, H: 1}, "──┼─", AlignLeft, white)
			y := ch / 2
			for x := 0; x < 4*cw; x++ {
				if img.RGBAAt(x, y).A == 0 && img.RGBAAt(x, y-1).A == 0 {
					t.Fatalf("horizontal line is broken at pixel x=%d", x)
				}
			}
		})
	}
}

func TestRasterSymbolAlphaBlending(t *testing.T) {
	for _, size := range [][2]int{{9, 18}, {18, 36}} {
		cw, ch := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", cw, ch), func(t *testing.T) {
			// Curved shapes are antialiased: some edge pixels are partly covered.
			img := rasterText(cw, ch, 1, 1, Rect{W: 1, H: 1}, "●", AlignLeft, RGB(255, 255, 255))
			partial, full := 0, 0
			for i := 3; i < len(img.Pix); i += 4 {
				switch a := img.Pix[i]; {
				case a == 255:
					full++
				case a > 0:
					partial++
				}
			}
			if partial == 0 || full == 0 {
				t.Fatalf("● has %d solid and %d partly covered pixels, want both", full, partial)
			}

			// A translucent foreground blends over what is already there.
			dst := image.NewRGBA(image.Rect(0, 0, 2*cw, ch))
			for i := 0; i < len(dst.Pix); i += 4 {
				dst.Pix[i+2], dst.Pix[i+3] = 200, 255
			}
			dl := NewDrawList(nil)
			dl.Reset(Rect{W: 2, H: 1})
			dl.AddText(Rect{W: 2, H: 1}, "█A", AlignLeft, WidgetStyle{FG: ColorRGBA(200, 100, 0, 128)})
			NewRasterBackend(cw, ch).RenderOver(dst, dl)
			want := color.RGBA{R: uint8(200 * 128 / 255), G: uint8(100 * 128 / 255), B: uint8(200 * 127 / 255), A: 255}
			if got := dst.RGBAAt(cw/2, ch/2); got != want {
				t.Fatalf("block over blue = %v, want %v", got, want)
			}
			// Font glyph pixels blend the same way.
			blended := false
			for y := 0; y < ch; y++ {
				for x := cw; x < 2*cw; x++ {
					if dst.RGBAAt(x, y) == want {
						blended = true
					}
				}
			}
			if !blended {
				t.Fatalf("no pixel of the letter was blended with the background")
			}
		})
	}
}

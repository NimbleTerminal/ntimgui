// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"image"
	"strings"
	"testing"
)

// benchUI is a representative overlay: one panel of about 30 widgets.
type benchUI struct {
	ctx                 *Context
	gain, fov, exposure float64
	level, mesh, tab    int
	shadows, vsync      bool
	name                string
	tint                RGBA
	wave, hist          []float64
	meshes, tabs        []string
}

func newBenchUI() *benchUI {
	u := &benchUI{
		ctx:  New(WithScreenSize(60, 48), WithTheme(HUDTheme())),
		gain: 0.4, fov: 60, exposure: 1.5, level: 128, shadows: true,
		name: "spot", tint: RGB(100, 150, 200),
		meshes: []string{"cow", "spot", "teapot", "bunny", "dragon", "lucy", "armadillo"},
		tabs:   []string{"Scene", "Camera", "Render"},
	}
	for i := range 64 {
		u.wave = append(u.wave, float64(i%17)/17)
		u.hist = append(u.hist, float64(i%7)/7)
	}
	u.ctx.Input.SetMousePos(59, 47)
	return u
}

func (u *benchUI) frame() {
	ctx := u.ctx
	ctx.BeginFrame()
	if ctx.BeginPanel("Inspector", Rect{X: 0, Y: 0, W: 44, H: 46}) {
		ctx.TabBar("tabs", &u.tab, u.tabs)
		ctx.Label("Renderer: WebGPU")
		ctx.LabelMuted("frame 16.6 ms")
		ctx.Text("triangles %d", 12480)
		ctx.Separator()
		ctx.SliderFloat("Gain", &u.gain, 0, 1, "%.2f")
		ctx.SliderFloat("FOV", &u.fov, 30, 120, "%.0f")
		ctx.SliderFloat("Exposure", &u.exposure, 0, 4, "%.2f")
		ctx.SliderInt("Level", &u.level, 0, 255)
		ctx.Checkbox("Shadows", &u.shadows)
		ctx.Toggle("Vsync", &u.vsync)
		ctx.RadioButton("GPU", true)
		ctx.ProgressBar(0.65, 0, "")
		ctx.PlotLines("Frame", u.wave, 0, 2, "16 ms")
		ctx.PlotHistogram("Passes", u.hist, 0, 2, "")
		ctx.ListBox("Meshes", &u.mesh, u.meshes, 6)
		if ctx.TreeNode("Scene", true) {
			ctx.KeyValue("Triangles", "12,480")
			ctx.KeyValue("Draw calls", "42")
			if ctx.TreeNode("Lights", true) {
				ctx.KeyValue("Sun", "on")
				ctx.KeyValue("Fill", "off")
				ctx.TreePop()
			}
			ctx.TreePop()
		}
		if ctx.CollapsingHeader("Material", true) {
			ctx.ColorEdit("Tint", &u.tint)
			ctx.TextInput("Name", &u.name, 14)
		}
		ctx.Button("Reset")
		ctx.SameLine()
		ctx.Button("Apply")
	}
	ctx.EndPanel()
	ctx.EndFrame()
}

func TestBenchUIHasAboutThirtyWidgets(t *testing.T) {
	u := newBenchUI()
	u.frame()
	if n := u.ctx.DrawList.Len(); n < 50 {
		t.Fatalf("bench frame emitted only %d draw commands", n)
	}
}

func BenchmarkFrameBuild(b *testing.B) {
	u := newBenchUI()
	u.frame()
	b.ReportAllocs()
	for b.Loop() {
		u.frame()
	}
}

func BenchmarkFrameGlyph(b *testing.B) {
	u := newBenchUI()
	glyph := NewGlyphBackend(60, 48)
	u.frame()
	b.ReportAllocs()
	for b.Loop() {
		u.frame()
		glyph.Render(u.ctx.DrawList)
	}
}

func BenchmarkFrameRaster(b *testing.B) {
	u := newBenchUI()
	raster := NewRasterBackend(9, 18)
	img := image.NewRGBA(image.Rect(0, 0, 60*9, 48*18))
	u.frame()
	b.ReportAllocs()
	for b.Loop() {
		u.frame()
		raster.RenderOver(img, u.ctx.DrawList)
	}
}

func TestSteadyFrameDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("allocation counts are not meaningful under the race detector")
	}
	u := newBenchUI()
	raster := NewRasterBackend(9, 18)
	img := image.NewRGBA(image.Rect(0, 0, 60*9, 48*18))
	glyph := NewGlyphBackend(60, 48)
	// Warm up: slices grow and per-widget strings are remembered.
	for range 3 {
		u.frame()
		raster.RenderOver(img, u.ctx.DrawList)
		glyph.Render(u.ctx.DrawList)
	}

	if n := testing.AllocsPerRun(50, u.frame); n != 0 {
		t.Errorf("building a steady frame allocates %v times, want 0", n)
	}
	if n := testing.AllocsPerRun(20, func() { raster.RenderOver(img, u.ctx.DrawList) }); n != 0 {
		t.Errorf("RasterBackend.RenderOver allocates %v times, want 0", n)
	}
	// ntcanvas copies the text of every cell it is given, and a cell under a
	// widget is written more than once (panel fill, then the widget), so the
	// glyph backend cannot reach zero from here. Guard against ntimgui adding
	// to it: at most two allocations per grid cell.
	n := testing.AllocsPerRun(20, func() { glyph.Render(u.ctx.DrawList) })
	if limit := float64(2 * 60 * 48); n > limit {
		t.Errorf("GlyphBackend.Render allocates %v times, want at most two per cell (%v)", n, limit)
	}
	t.Logf("GlyphBackend.Render: %v allocations per frame", n)
}

func TestFrameAllocatesOnlyWhenSomethingChanges(t *testing.T) {
	if raceEnabled {
		t.Skip("allocation counts are not meaningful under the race detector")
	}
	u := newBenchUI()
	for range 3 {
		u.frame()
	}
	// A changed slider value formats one new string, once.
	u.gain = 0.75
	if n := testing.AllocsPerRun(1, u.frame); n > 4 {
		t.Errorf("frame after one value change allocates %v times", n)
	}
	if n := testing.AllocsPerRun(20, u.frame); n != 0 {
		t.Errorf("frames after the change allocate %v times, want 0", n)
	}
}

func TestCachedStringsFollowTheirInputs(t *testing.T) {
	ctx := New(WithScreenSize(40, 6), WithTheme(HUDTheme()))
	label, val, tris := "Apply", 0.25, 10
	on := false
	out := func() string {
		runFrame(ctx, func() {
			ctx.Button(label + "###btn")
			ctx.SliderFloat("##gain", &val, 0, 1, "%.2f")
			ctx.Checkbox("Shadows", &on)
			ctx.Text("%d tris", tris)
			ctx.ProgressBar(val, 10, "")
		})
		return renderGlyph(ctx)
	}
	first := out()
	for _, want := range []string{"[ Apply ]", "0.25", "[ ] Shadows", "10 tris", "25%"} {
		if !strings.Contains(first, want) {
			t.Fatalf("first frame is missing %q:\n%s", want, first)
		}
	}
	label, val, tris, on = "Revert", 0.5, 11, true
	second := out()
	for _, want := range []string{"[ Revert ]", "0.50", "[x] Shadows", "11 tris", "50%"} {
		if !strings.Contains(second, want) {
			t.Fatalf("second frame is missing %q (stale cached text?):\n%s", want, second)
		}
	}
}

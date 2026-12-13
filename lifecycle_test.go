// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import (
	"strings"
	"testing"
)

// runFrame evaluates one frame of widgets.
func runFrame(ctx *Context, fn func()) {
	ctx.BeginFrame()
	fn()
	ctx.EndFrame()
}

// settleFrames builds frames until all the input received has been handled,
// as a host that batches events does.
func settleFrames(ctx *Context, build func()) {
	for i := 0; i < 1000; i++ {
		build()
		if !ctx.HasPendingInput() {
			return
		}
	}
	panic("input never settled")
}

func press(ctx *Context, x, y int) {
	ctx.Input.SetMousePos(x, y)
	ctx.Input.MousePressed = true
	ctx.Input.MouseDown = true
}

func drag(ctx *Context, x, y int) {
	ctx.Input.SetMousePos(x, y)
}

func release(ctx *Context, x, y int) {
	ctx.Input.SetMousePos(x, y)
	ctx.Input.MouseReleased = true
	ctx.Input.MouseDown = false
}

func TestStaticWidgetsSupportHoverAndTooltip(t *testing.T) {
	for _, tc := range []struct {
		name string
		draw func(ctx *Context)
	}{
		{"Label", func(ctx *Context) { ctx.Label("Triangles") }},
		{"LabelMuted", func(ctx *Context) { ctx.LabelMuted("Triangles") }},
		{"Text", func(ctx *Context) { ctx.Text("%d tris", 12) }},
		{"Separator", func(ctx *Context) { ctx.Separator() }},
		{"ProgressBar", func(ctx *Context) { ctx.ProgressBar(0.5, 12, "") }},
		{"KeyValue", func(ctx *Context) { ctx.KeyValue("Mesh", "cow") }},
		{"TableRow", func(ctx *Context) { ctx.TableRow([]string{"a", "b"}, []int{4, 4}, false) }},
		{"PlotLines", func(ctx *Context) { ctx.PlotLines("p", []float64{1, 2, 3}, 10, 2, "") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := New(WithScreenSize(40, 10))
			ctx.Input.SetMousePos(2, 3)
			var rect Rect
			var hovered, capture bool
			runFrame(ctx, func() {
				ctx.Dummy(1, 3)
				tc.draw(ctx)
				rect = ctx.LastWidgetRect
				hovered = ctx.IsItemHovered()
				ctx.Tooltip("hint text")
				capture = ctx.WantCaptureMouse()
			})
			if rect.Y != 3 || rect.Empty() {
				t.Fatalf("LastWidgetRect = %+v, want a rect on row 3", rect)
			}
			if !hovered {
				t.Fatalf("IsItemHovered() = false with the mouse over %+v", rect)
			}
			if capture {
				t.Errorf("hovering a static widget must not capture the mouse")
			}
			if out := NewGlyphBackend(40, 10).RenderToString(ctx.DrawList); !strings.Contains(out, "hint text") {
				t.Errorf("glyph output is missing the tooltip:\n%s", out)
			}
			// The tooltip box is placed at (mouse.X+2, mouse.Y+1); sample its fill.
			img := NewRasterBackend(8, 16).RenderToImage(40, 10, ctx.DrawList)
			if got := img.RGBAAt(4*8+12, 4*16+2); got.A == 0 {
				t.Errorf("raster output has no tooltip at the expected position")
			}

			// Away from the widget there is no hover and no tooltip.
			ctx.Input.SetMousePos(30, 8)
			runFrame(ctx, func() {
				ctx.Dummy(1, 3)
				tc.draw(ctx)
				hovered = ctx.IsItemHovered()
				ctx.Tooltip("hint text")
			})
			if hovered {
				t.Errorf("IsItemHovered() = true with the mouse away from the widget")
			}
			if out := NewGlyphBackend(40, 10).RenderToString(ctx.DrawList); strings.Contains(out, "hint text") {
				t.Errorf("tooltip drawn without hover")
			}
		})
	}
}

func TestStaticHoverDoesNotStickToLaterInteractiveWidget(t *testing.T) {
	ctx := New(WithScreenSize(40, 10), WithTheme(HUDTheme()))
	ctx.Input.SetMousePos(1, 0)
	runFrame(ctx, func() {
		ctx.Label("hovered label")
		ctx.Button("Far")
		if ctx.IsItemHovered() {
			t.Errorf("button reports the label's hover")
		}
	})
}

type lifecycle struct{ activated, active, deactivated, afterEdit, edited bool }

func queryLifecycle(ctx *Context) lifecycle {
	return lifecycle{
		activated:   ctx.IsItemActivated(),
		active:      ctx.IsItemActive(),
		deactivated: ctx.IsItemDeactivated(),
		afterEdit:   ctx.IsItemDeactivatedAfterEdit(),
		edited:      ctx.IsItemEdited(),
	}
}

func TestSliderLifecycleQueries(t *testing.T) {
	ctx := New(WithScreenSize(40, 4))
	val := 0.0
	var other float64
	step := func() lifecycle {
		var l lifecycle
		runFrame(ctx, func() {
			ctx.SliderFloat("##other", &other, 0, 1, "")
			ctx.SliderFloat("Gain", &val, 0, 1, "")
			l = queryLifecycle(ctx)
		})
		return l
	}

	if got := step(); got != (lifecycle{}) {
		t.Fatalf("idle frame = %+v", got)
	}
	press(ctx, 10, 1)
	if got := step(); got != (lifecycle{activated: true, active: true, edited: true}) {
		t.Fatalf("press frame = %+v", got)
	}
	drag(ctx, 20, 1)
	if got := step(); got != (lifecycle{active: true, edited: true}) {
		t.Fatalf("drag frame = %+v", got)
	}
	if got := step(); got != (lifecycle{active: true}) {
		t.Fatalf("held frame = %+v", got)
	}
	// The release frame carries the one settle notification.
	release(ctx, 20, 1)
	deactivations, commits := 0, 0
	for i := range 4 {
		got := step()
		if (got.deactivated || got.afterEdit) && i != 0 {
			t.Fatalf("frame %d after release reported %+v; the release frame should", i, got)
		}
		if got.deactivated {
			deactivations++
		}
		if got.afterEdit {
			commits++
		}
		if got.active || got.activated {
			t.Fatalf("slider still active after release: %+v", got)
		}
	}
	// Exactly one settle notification.
	if deactivations != 1 || commits != 1 {
		t.Fatalf("after release: %d deactivations and %d commits, want exactly 1 of each", deactivations, commits)
	}
}

func TestSliderReleaseReportsDeactivationOnTheReleaseFrameOrNext(t *testing.T) {
	ctx := New(WithScreenSize(40, 4))
	val := 0.0
	var seen []lifecycle
	step := func() {
		runFrame(ctx, func() {
			ctx.SliderFloat("Gain", &val, 0, 1, "")
			seen = append(seen, queryLifecycle(ctx))
		})
	}
	// Press and release without moving off the current value: no edit.
	step()
	press(ctx, 0, 0)
	step()
	release(ctx, 0, 0)
	step()
	step()
	step()
	deact, commit := 0, 0
	for _, l := range seen {
		if l.deactivated {
			deact++
		}
		if l.afterEdit {
			commit++
		}
	}
	if deact != 1 || commit != 0 {
		t.Fatalf("click without change: %d deactivations, %d commits; want 1 and 0 (%+v)", deact, commit, seen)
	}
}

func TestKeyboardEditCommitsImmediately(t *testing.T) {
	ctx := New(WithScreenSize(40, 4))
	val := 0.5
	var got lifecycle
	step := func() {
		runFrame(ctx, func() {
			ctx.SliderFloat("Gain", &val, 0, 1, "")
			got = queryLifecycle(ctx)
		})
	}
	step()
	_, id := ctx.GetID("Gain")
	ctx.SetFocus(id)
	ctx.Input.Keys = append(ctx.Input.Keys, KeyRight)
	step()
	if !got.edited || !got.afterEdit || got.active {
		t.Fatalf("keyboard step = %+v, want edited and committed without activation", got)
	}
	step()
	if got != (lifecycle{}) {
		t.Fatalf("frame after keyboard step = %+v", got)
	}
}

func TestCheckboxClickCommitsOnRelease(t *testing.T) {
	ctx := New(WithScreenSize(40, 4))
	on := false
	var got lifecycle
	step := func() {
		runFrame(ctx, func() {
			ctx.Checkbox("Shadows", &on)
			got = queryLifecycle(ctx)
		})
	}
	press(ctx, 1, 0)
	step()
	if !got.activated || got.afterEdit {
		t.Fatalf("press = %+v", got)
	}
	release(ctx, 1, 0)
	step()
	if !on || !got.deactivated || !got.afterEdit {
		t.Fatalf("release = %+v (on=%v)", got, on)
	}
	step()
	if got != (lifecycle{}) {
		t.Fatalf("idle = %+v", got)
	}
}

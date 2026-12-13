// Copyright (c) 2026 Neomantra Corp.

package ntimgui

import "fmt"

// Widgets build small strings every frame: "[x] " + label, a slider's
// formatted value, a panel title with its arrow. In a steady frame those
// strings are identical to the previous frame's, so they are remembered per
// widget and reused, which keeps an unchanging UI free of allocations without
// sharing mutable memory with draw commands.

type strKey struct {
	id   ID
	slot uint8
}

type strVal struct {
	a, b, c string
	f       float64
	args    []any
	out     string
}

// Slots distinguish several cached strings of one widget.
const (
	slotText uint8 = iota
	slotValue
	slotAlt
)

const strCacheMax = 8192

func (ctx *Context) cacheGet(k strKey) (strVal, bool) {
	v, ok := ctx.strCache[k]
	return v, ok
}

func (ctx *Context) cachePut(k strKey, v strVal) {
	if ctx.strCache == nil {
		ctx.strCache = make(map[strKey]strVal)
	}
	if len(ctx.strCache) >= strCacheMax {
		// Widgets with ever-changing IDs would otherwise grow it without bound.
		clear(ctx.strCache)
	}
	ctx.strCache[k] = v
}

// cat returns a+b+c, reusing last frame's string when the parts are unchanged.
func (ctx *Context) cat(id ID, slot uint8, a, b, c string) string {
	k := strKey{id: id, slot: slot}
	if v, ok := ctx.cacheGet(k); ok && v.a == a && v.b == b && v.c == c {
		return v.out
	}
	out := a + b + c
	ctx.cachePut(k, strVal{a: a, b: b, c: c, out: out})
	return out
}

// formatFloat returns fmt.Sprintf(format, v), reusing last frame's string when
// the format and value are unchanged.
func (ctx *Context) formatFloat(id ID, slot uint8, format string, v float64) string {
	k := strKey{id: id, slot: slot}
	if c, ok := ctx.cacheGet(k); ok && c.a == format && c.f == v {
		return c.out
	}
	out := fmt.Sprintf(format, v)
	ctx.cachePut(k, strVal{a: format, f: v, out: out})
	return out
}

// sprintf returns fmt.Sprintf(format, args...), reusing last frame's string
// when the format and arguments are unchanged. Arguments of types that cannot
// be compared cheaply are formatted every time.
func (ctx *Context) sprintf(id ID, slot uint8, format string, args []any) string {
	k := strKey{id: id, slot: slot}
	c, ok := ctx.cacheGet(k)
	if ok && c.a == format && sameArgs(c.args, args) {
		return c.out
	}
	out := fmt.Sprintf(format, args...)
	if !cacheableArgs(args) {
		return out
	}
	// Reuse the stored argument slice when it is large enough.
	kept := append(c.args[:0], args...)
	ctx.cachePut(k, strVal{a: format, args: kept, out: out})
	return out
}

func cacheableArgs(args []any) bool {
	for _, a := range args {
		switch a.(type) {
		case string, bool, int, int8, int16, int32, int64,
			uint, uint8, uint16, uint32, uint64, float32, float64:
		default:
			return false
		}
	}
	return true
}

func sameArgs(old, cur []any) bool {
	if len(old) != len(cur) {
		return false
	}
	if !cacheableArgs(cur) {
		return false
	}
	for i := range cur {
		if old[i] != cur[i] {
			return false
		}
	}
	return true
}

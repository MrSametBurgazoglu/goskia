package goskia

/*
#include "goskia.h"
*/
import "C"

// Paint holds Skia fill/stroke state. Heap-allocated in C; call Delete when done.
type Paint struct{ ptr *C.goskia_paint }

// NewPaint constructs a default Paint (black fill, no anti-alias).
func NewPaint() *Paint {
	p := C.goskia_paint_new()
	if p == nil {
		return nil
	}
	return &Paint{ptr: p}
}

// SetColor sets the paint color in Skia's 0xAARRGGBB order (e.g. 0xFFFF0000 = opaque red).
func (p *Paint) SetColor(argb uint32) {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_paint_set_color(p.ptr, C.uint32_t(argb))
}

// SetAntiAlias toggles edge anti-aliasing.
func (p *Paint) SetAntiAlias(on bool) {
	if p == nil || p.ptr == nil {
		return
	}
	v := C.int(0)
	if on {
		v = 1
	}
	C.goskia_paint_set_anti_alias(p.ptr, v)
}

// Delete releases the paint. Idempotent.
func (p *Paint) Delete() {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_paint_delete(p.ptr)
	p.ptr = nil
}

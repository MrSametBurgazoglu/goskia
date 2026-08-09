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

// PaintStyle selects fill vs. stroke. Values match SkPaint::Style ordering
// (kFill_Style=0, kStroke_Style=1) as exposed by the C shim.
type PaintStyle int

const (
	PaintFill   PaintStyle = 0
	PaintStroke PaintStyle = 1
)

// SetStyle sets the paint to fill or stroke geometry.
func (p *Paint) SetStyle(style PaintStyle) {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_paint_set_style(p.ptr, C.int(style))
}

// SetStrokeWidth sets the stroke width; only meaningful after SetStyle(PaintStroke).
func (p *Paint) SetStrokeWidth(width float32) {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_paint_set_stroke_width(p.ptr, C.float(width))
}

// Delete releases the paint. Idempotent.
func (p *Paint) Delete() {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_paint_delete(p.ptr)
	p.ptr = nil
}

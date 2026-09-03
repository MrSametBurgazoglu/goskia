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

// SetColor4fIn sets the paint colour from four floats declared in space.
// Untagged declares sRGB, exactly as SetColor does; DisplayP3 declares the
// components as Display P3, which a tagged destination converts rather
// than clamps. Components are nominally 0..1.
func (p *Paint) SetColor4fIn(r, g, b, a float32, space ColorSpace) {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_paint_set_color4f_in(p.ptr, C.float(r), C.float(g), C.float(b), C.float(a), C.int(space))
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

// BlurStyle selects what a blur keeps. Values match SkBlurStyle.
type BlurStyle int

const (
	// BlurNormal is fuzzy inside and out — an ordinary drop shadow.
	BlurNormal BlurStyle = 0
	// BlurSolid is solid inside, fuzzy outside.
	BlurSolid BlurStyle = 1
	// BlurOuter keeps only the fuzz outside the shape.
	BlurOuter BlurStyle = 2
	// BlurInner keeps only the fuzz inside it.
	BlurInner BlurStyle = 3
)

// SetBlur blurs whatever geometry this paint draws, so a shadow becomes a
// rounded rect drawn through a blurred paint rather than a coverage mask the
// caller built pixel by pixel and blitted.
//
// sigma is a standard deviation. CSS defines its blur radius as twice one, so a
// `box-shadow` blur of b is a sigma of b/2.
//
// A sigma of zero or less clears the filter. A paint shared across primitives
// must clear it between them: a blur left set softens everything drawn after.
func (p *Paint) SetBlur(sigma float32, style BlurStyle) {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_paint_set_blur(p.ptr, C.float(sigma), C.int(style))
}

// SetShader gives the paint a per-pixel colour source, replacing its flat
// colour. A nil shader clears it — which a shared paint must do between
// primitives, for the same reason SetBlur must.
func (p *Paint) SetShader(s *Shader) {
	if p == nil || p.ptr == nil {
		return
	}
	if s == nil || s.ptr == nil {
		C.goskia_paint_set_shader(p.ptr, nil)
		return
	}
	C.goskia_paint_set_shader(p.ptr, s.ptr)
}

// Delete releases the paint. Idempotent.
func (p *Paint) Delete() {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_paint_delete(p.ptr)
	p.ptr = nil
}

// SetBlendModeClear makes this paint erase what it covers instead of painting
// onto it.
//
// canvas's clearRect() needs it: filling with transparent black under
// source-over does nothing at all, because a source with zero alpha leaves the
// destination exactly as it was. Clearing is a blend mode, not a colour.
func (p *Paint) SetBlendModeClear() {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_paint_set_blend_mode_clear(p.ptr)
}

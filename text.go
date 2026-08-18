package goskia

/*
#include <stdlib.h>
#include "goskia.h"
*/
import "C"

import (
	"runtime"
	"unsafe"
)

// Typeface is a parsed font on the Skia side, rasterising with Skia's own
// scaler — the coverage Chromium composites. wght > 0 pins that axis on a
// variable font.
type Typeface struct {
	ptr *C.goskia_typeface
}

// NewTypefaceFromData copies the font bytes into a Typeface. Returns nil when
// Skia cannot parse them.
func NewTypefaceFromData(data []byte, wght float64) *Typeface {
	if len(data) == 0 {
		return nil
	}
	ptr := C.goskia_typeface_new_from_data(unsafe.Pointer(&data[0]),
		C.size_t(len(data)), C.float(wght))
	if ptr == nil {
		return nil
	}
	t := &Typeface{ptr: ptr}
	runtime.SetFinalizer(t, func(t *Typeface) { C.goskia_typeface_delete(t.ptr) })
	return t
}

// DrawGlyphs draws positioned glyphs into a premultiplied RGBA buffer,
// antialiased, unhinted, subpixel-positioned — the way Chromium headless
// draws text. positions holds x,y pairs (baseline origin, pixels), one per
// glyph. argb is the unpremultiplied text color, alpha in the top byte.
func (t *Typeface) DrawGlyphs(dst []byte, w, h, rowBytes int, size float64,
	argb uint32, embolden bool, glyphs []uint16, positions []float32) bool {
	if t == nil || t.ptr == nil || len(glyphs) == 0 ||
		len(positions) != 2*len(glyphs) || !validRGBA(dst, w, h, rowBytes) {
		return false
	}
	var emboldenFlag C.int
	if embolden {
		emboldenFlag = 1
	}
	ok := C.goskia_draw_glyphs_rgba(unsafe.Pointer(&dst[0]),
		C.int(w), C.int(h), C.int(rowBytes),
		t.ptr, C.float(size), C.uint32_t(argb), emboldenFlag,
		(*C.uint16_t)(unsafe.Pointer(&glyphs[0])),
		(*C.float)(unsafe.Pointer(&positions[0])), C.int(len(glyphs)))
	runtime.KeepAlive(t)
	return ok != 0
}

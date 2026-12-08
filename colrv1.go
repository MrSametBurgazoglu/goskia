package goskia

/*
#cgo pkg-config: freetype2
#include <stdlib.h>
#include "colrv1.h"
*/
import "C"

import (
	"runtime"
	"unsafe"
)

// ColorFace is a font's COLRv1 colour glyphs: the paint graphs (gradients,
// transforms, layer composition) a face like Noto Color Emoji draws its glyphs
// with. The Skia this package links renders COLRv0 but not COLRv1, so a
// Typeface over such a face draws its empty base outlines; a ColorFace walks
// the graph with the system FreeType and paints it with Skia's own COLRv1
// painter, glyph by glyph, onto a Canvas. See colrv1.cc.
type ColorFace struct {
	ptr *C.goskia_colorface
}

// NewColorFace copies font bytes into a ColorFace. Returns nil when FreeType
// cannot parse them.
func NewColorFace(data []byte) *ColorFace {
	if len(data) == 0 {
		return nil
	}
	ptr := C.goskia_colorface_new(unsafe.Pointer(&data[0]), C.size_t(len(data)))
	if ptr == nil {
		return nil
	}
	f := &ColorFace{ptr: ptr}
	runtime.SetFinalizer(f, (*ColorFace).Delete)
	return f
}

// NewColorFaceFromBorrowedData is NewColorFace without the copy: the face
// reads the bytes where they lie. They have to stay there, unchanged, for the
// life of the process, and be memory the Go collector does not own -- a
// mapped font file.
func NewColorFaceFromBorrowedData(data []byte) *ColorFace {
	if len(data) == 0 {
		return nil
	}
	ptr := C.goskia_colorface_new_borrowed(unsafe.Pointer(&data[0]), C.size_t(len(data)))
	if ptr == nil {
		return nil
	}
	f := &ColorFace{ptr: ptr}
	runtime.SetFinalizer(f, (*ColorFace).Delete)
	return f
}

// Delete frees the face. Safe to call twice.
func (f *ColorFace) Delete() {
	if f == nil || f.ptr == nil {
		return
	}
	C.goskia_colorface_delete(f.ptr)
	f.ptr = nil
	runtime.SetFinalizer(f, nil)
}

// HasGlyph reports whether gid is a COLRv1 colour glyph of the face.
func (f *ColorFace) HasGlyph(gid uint16) bool {
	if f == nil || f.ptr == nil {
		return false
	}
	ok := C.goskia_colorface_has_glyph(f.ptr, C.uint16_t(gid)) != 0
	runtime.KeepAlive(f)
	return ok
}

// GlyphBounds is the clip box the face declares for gid at size px, relative
// to the glyph's baseline origin with y growing down. ok is false when the
// face declares none.
func (f *ColorFace) GlyphBounds(size float64, gid uint16) (l, t, r, b float32, ok bool) {
	if f == nil || f.ptr == nil {
		return 0, 0, 0, 0, false
	}
	var ltrb [4]C.float
	ok = C.goskia_colorface_glyph_bounds(f.ptr, C.float(size), C.uint16_t(gid), &ltrb[0]) != 0
	runtime.KeepAlive(f)
	return float32(ltrb[0]), float32(ltrb[1]), float32(ltrb[2]), float32(ltrb[3]), ok
}

// DrawColorGlyphs draws COLRv1 glyphs of f at size px on the canvas, under its
// current matrix and clip. positions holds baseline-origin x,y pairs, one per
// glyph; foreground is the ARGB text colour a glyph's "current colour" paints
// take. It returns how many glyphs had a colour graph and were drawn.
func (c *Canvas) DrawColorGlyphs(f *ColorFace, size float64, glyphs []uint16,
	positions []float32, foreground uint32) int {
	if c == nil || c.ptr == nil || f == nil || f.ptr == nil || len(glyphs) == 0 ||
		len(positions) < 2*len(glyphs) {
		return 0
	}
	n := C.goskia_canvas_draw_color_glyphs(c.ptr, f.ptr, C.float(size),
		(*C.uint16_t)(unsafe.Pointer(&glyphs[0])), (*C.float)(unsafe.Pointer(&positions[0])),
		C.int(len(glyphs)), C.uint32_t(foreground))
	runtime.KeepAlive(f)
	runtime.KeepAlive(c)
	return int(n)
}

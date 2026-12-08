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
	runtime.SetFinalizer(t, (*Typeface).Delete)
	return t
}

// NewTypefaceFromBorrowedData is NewTypefaceFromData without the copy: the
// typeface reads the bytes where they lie. They have to stay there, unchanged,
// for the life of the process, and be memory the Go collector does not own --
// a mapped font file. A face of a 30 MB collection is otherwise 30 MB of
// heap for each weight it is asked for, and every page of the file read to
// make the copy.
func NewTypefaceFromBorrowedData(data []byte, wght float64) *Typeface {
	if len(data) == 0 {
		return nil
	}
	ptr := C.goskia_typeface_new_from_borrowed_data(unsafe.Pointer(&data[0]),
		C.size_t(len(data)), C.float(wght))
	if ptr == nil {
		return nil
	}
	t := &Typeface{ptr: ptr}
	runtime.SetFinalizer(t, (*Typeface).Delete)
	return t
}

// Delete releases the typeface now rather than at the collector's leisure.
// A finalizer alone left a document's webfaces resident long after the page
// was gone. Idempotent; a deleted typeface draws nothing.
func (t *Typeface) Delete() {
	if t == nil || t.ptr == nil {
		return
	}
	C.goskia_typeface_delete(t.ptr)
	t.ptr = nil
	runtime.SetFinalizer(t, nil)
}

// TextHinting is the outline hinting glyph runs are drawn with: Skia's
// SkFontHinting.
type TextHinting int

const (
	// HintingNone draws outlines as designed, the default: Chromium with
	// --font-render-hinting=none.
	HintingNone TextHinting = iota
	// HintingSlight fits outlines to the pixel grid vertically only, as
	// FreeType's light target does: Chromium on Linux under fontconfig's
	// hintslight, its default there.
	HintingSlight
	// HintingNormal and HintingFull are Skia's two stronger levels.
	HintingNormal
	HintingFull
)

// SetTextHinting sets the hinting every glyph run drawn after it uses, in
// every canvas and buffer of the process. Positions stay subpixel whatever
// the hinting.
func SetTextHinting(hinting TextHinting) {
	C.goskia_set_text_hinting(C.int(hinting))
}

// SetTextAliased turns coverage off for every glyph run drawn after it, in
// every canvas and buffer of the process: Skia's kAlias edging, which is what
// Blink's NoFontAntialiasing runtime feature sets and what WPT's Chrome runs
// with. Positions stay subpixel.
func SetTextAliased(aliased bool) {
	v := C.int(0)
	if aliased {
		v = 1
	}
	C.goskia_set_text_aliased(v)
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

// DrawGlyphs draws positioned glyphs on the canvas with p, under the canvas's
// current matrix and clip: the GPU-path twin of Typeface.DrawGlyphs. The
// paint supplies the colour, or a shader for gradient-filled text; it should
// be antialiased. positions holds baseline-origin x,y pairs, one per glyph.
func (c *Canvas) DrawGlyphs(t *Typeface, size float64, embolden bool,
	glyphs []uint16, positions []float32, p *Paint) {
	if c == nil || t == nil || t.ptr == nil || p == nil || len(glyphs) == 0 ||
		len(positions) != 2*len(glyphs) {
		return
	}
	var emboldenFlag C.int
	if embolden {
		emboldenFlag = 1
	}
	C.goskia_canvas_draw_glyphs(c.ptr, t.ptr, C.float(size), emboldenFlag,
		(*C.uint16_t)(unsafe.Pointer(&glyphs[0])),
		(*C.float)(unsafe.Pointer(&positions[0])), C.int(len(glyphs)), p.ptr)
	runtime.KeepAlive(t)
	runtime.KeepAlive(p)
}

// GlyphBounds is the union of the glyphs' outline bounds, each at its
// position, with the font flags DrawGlyphs draws with: the ink a run would
// make, without drawing it. ok is false when no glyph has any (spaces).
func (t *Typeface) GlyphBounds(size float64, embolden bool, glyphs []uint16,
	positions []float32) (left, top, right, bottom float32, ok bool) {
	if t == nil || t.ptr == nil || len(glyphs) == 0 || len(positions) != 2*len(glyphs) {
		return 0, 0, 0, 0, false
	}
	var emboldenFlag C.int
	if embolden {
		emboldenFlag = 1
	}
	var out [4]C.float
	got := C.goskia_typeface_glyph_bounds(t.ptr, C.float(size), emboldenFlag,
		(*C.uint16_t)(unsafe.Pointer(&glyphs[0])),
		(*C.float)(unsafe.Pointer(&positions[0])), C.int(len(glyphs)), &out[0])
	runtime.KeepAlive(t)
	if got == 0 {
		return 0, 0, 0, 0, false
	}
	return float32(out[0]), float32(out[1]), float32(out[2]), float32(out[3]), true
}

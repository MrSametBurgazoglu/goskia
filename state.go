package goskia

/*
#include "goskia.h"
*/
import "C"

// Canvas state: the save/restore stack, the transform, and the clip.
//
// These mirror SkCanvas exactly, including the counting contract: Save returns
// the stack depth *before* the save, and RestoreToCount rewinds to a depth a
// Save returned — so the idiom is `n := c.Save(); ...; c.RestoreToCount(n)`,
// which unwinds however many saves the middle pushed.

// Save pushes the current matrix and clip. Returns the depth to restore to.
func (c *Canvas) Save() int {
	if c == nil || c.ptr == nil {
		return 0
	}
	return int(C.goskia_canvas_save(c.ptr))
}

// Restore pops to the most recent Save.
func (c *Canvas) Restore() {
	if c == nil || c.ptr == nil {
		return
	}
	C.goskia_canvas_restore(c.ptr)
}

// RestoreToCount pops until the stack is `count` deep.
func (c *Canvas) RestoreToCount(count int) {
	if c == nil || c.ptr == nil {
		return
	}
	C.goskia_canvas_restore_to_count(c.ptr, C.int(count))
}

// SaveLayerAlpha begins an offscreen layer over bounds; the matching Restore
// composites it at alpha (0..255). This is group opacity: everything drawn
// inside blends normally with itself, and the *result* is faded as one.
func (c *Canvas) SaveLayerAlpha(l, t, r, b float32, alpha uint8) int {
	if c == nil || c.ptr == nil {
		return 0
	}
	return int(C.goskia_canvas_save_layer_alpha(c.ptr, C.float(l), C.float(t),
		C.float(r), C.float(b), C.uint8_t(alpha)))
}

// SaveLayerPaint begins an offscreen layer over bounds, composited by the
// matching Restore through the paint: its image filter, blend mode and alpha
// apply to everything in the layer at once rather than to each draw.
//
// That distinction is the whole reason `filter` and `mix-blend-mode` need a
// layer. A blur set on the paint of each drawing call blurs every box on its
// own and never blurs one box's contents together with its background.
//
// A nil paint is SaveLayerAlpha at full opacity.
// SaveLayerBackdrop is SaveLayerPaint whose layer begins as what is already
// painted under bounds, run through backdrop — Skia's SaveLayerRec.fBackdrop,
// the primitive `backdrop-filter` is. Everything drawn into the layer
// composites over that filtered copy, and the matching Restore puts the
// layer back through p. The clip in force bounds both the copy and the
// composite.
func (c *Canvas) SaveLayerBackdrop(l, t, r, b float32, p *Paint, backdrop *ImageFilter) int {
	if c == nil || c.ptr == nil {
		return 0
	}
	var paint *C.goskia_paint
	if p != nil {
		paint = p.ptr
	}
	var filter *C.goskia_image_filter
	if backdrop != nil {
		filter = backdrop.ptr
	}
	return int(C.goskia_canvas_save_layer_backdrop(c.ptr, C.float(l), C.float(t),
		C.float(r), C.float(b), paint, filter))
}

func (c *Canvas) SaveLayerPaint(l, t, r, b float32, p *Paint) int {
	if c == nil || c.ptr == nil {
		return 0
	}
	var paint *C.goskia_paint
	if p != nil {
		paint = p.ptr
	}
	return int(C.goskia_canvas_save_layer_paint(c.ptr, C.float(l), C.float(t),
		C.float(r), C.float(b), paint))
}

// Translate moves the origin. Subsequent draws and clips are offset by (dx, dy).
func (c *Canvas) Translate(dx, dy float32) {
	if c == nil || c.ptr == nil {
		return
	}
	C.goskia_canvas_translate(c.ptr, C.float(dx), C.float(dy))
}

// Concat multiplies an affine matrix onto the canvas.
//
// The layout is SkMatrix's affine row order: scaleX, skewX, transX, skewY,
// scaleY, transY. A CSS `matrix(a b c d e f)` maps to it as
// {a, c, e, b, d, f} — CSS lists a matrix column-major and Skia takes it
// row-major, which is the one transposition worth stating out loud.
func (c *Canvas) Concat(m [6]float32) {
	if c == nil || c.ptr == nil {
		return
	}
	values := [6]C.float{
		C.float(m[0]), C.float(m[1]), C.float(m[2]),
		C.float(m[3]), C.float(m[4]), C.float(m[5]),
	}
	C.goskia_canvas_concat(c.ptr, &values[0])
}

// Concat9 multiplies a full 3x3 matrix onto the canvas, perspective row
// included — the flattened form of a CSS 3D transform. Row-major, SkMatrix
// order: the first row is (scaleX, skewX, transX), the last the perspective
// row (persp0, persp1, persp2).
func (c *Canvas) Concat9(m [9]float32) {
	if c == nil || c.ptr == nil {
		return
	}
	values := [9]C.float{
		C.float(m[0]), C.float(m[1]), C.float(m[2]),
		C.float(m[3]), C.float(m[4]), C.float(m[5]),
		C.float(m[6]), C.float(m[7]), C.float(m[8]),
	}
	C.goskia_canvas_concat9(c.ptr, &values[0])
}

// ClipRect intersects the clip with a rectangle, anti-aliased.
func (c *Canvas) ClipRect(l, t, r, b float32) {
	if c == nil || c.ptr == nil {
		return
	}
	C.goskia_canvas_clip_rect(c.ptr, C.float(l), C.float(t), C.float(r), C.float(b))
}

// CornerRadii is per-corner x/y radii in SkRRect order: upper-left,
// upper-right, lower-right, lower-left.
type CornerRadii [8]float32

// Radii builds a CornerRadii with circular corners.
func Radii(upperLeft, upperRight, lowerRight, lowerLeft float32) CornerRadii {
	return CornerRadii{
		upperLeft, upperLeft, upperRight, upperRight,
		lowerRight, lowerRight, lowerLeft, lowerLeft,
	}
}

// ClipRRect intersects the clip with a rounded rectangle, anti-aliased. This is
// what rounds an `overflow: hidden` box's children — a rectangular clip cannot.
func (c *Canvas) ClipRRect(l, t, r, b float32, radii CornerRadii) {
	if c == nil || c.ptr == nil {
		return
	}
	C.goskia_canvas_clip_rrect(c.ptr, C.float(l), C.float(t), C.float(r), C.float(b),
		(*C.float)(&radii[0]))
}

// ClipPath intersects the clip with an arbitrary path, anti-aliased. The path
// is snapshotted, so it can be drawn afterwards as well as clipped with.
func (c *Canvas) ClipPath(p *Path) {
	if c == nil || c.ptr == nil || p == nil || p.ptr == nil {
		return
	}
	C.goskia_canvas_clip_path(c.ptr, p.ptr)
}

// Clear replaces every pixel inside the clip with the colour, ignoring blending.
func (c *Canvas) Clear(argb uint32) {
	if c == nil || c.ptr == nil {
		return
	}
	C.goskia_canvas_clear(c.ptr, C.uint32_t(argb))
}

// DrawRRectCorners fills (or strokes, per p) a rounded rectangle with
// independent corner radii.
func (c *Canvas) DrawRRectCorners(l, t, r, b float32, radii CornerRadii, p *Paint) {
	if c == nil || c.ptr == nil || p == nil || p.ptr == nil {
		return
	}
	C.goskia_canvas_draw_rrect_corners(c.ptr, C.float(l), C.float(t), C.float(r),
		C.float(b), (*C.float)(&radii[0]), p.ptr)
}

// DrawDRRect fills the region between an outer and an inner rounded rect —
// a border ring in one call, with the corner geometry Skia derives rather than
// the caller approximating.
func (c *Canvas) DrawDRRect(
	ol, ot, or_, ob float32, outer CornerRadii,
	il, it, ir, ib float32, inner CornerRadii, p *Paint) {
	if c == nil || c.ptr == nil || p == nil || p.ptr == nil {
		return
	}
	C.goskia_canvas_draw_drrect(c.ptr,
		C.float(ol), C.float(ot), C.float(or_), C.float(ob), (*C.float)(&outer[0]),
		C.float(il), C.float(it), C.float(ir), C.float(ib), (*C.float)(&inner[0]),
		p.ptr)
}

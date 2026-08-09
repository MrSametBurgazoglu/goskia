package goskia

/*
#include "goskia.h"
*/
import "C"

// Canvas is the Skia drawing context for a Surface. Non-owning: the underlying
// SkCanvas is owned by the Surface, so a Canvas must not outlive its Surface.
type Canvas struct {
	ptr     *C.goskia_canvas
	surface *Surface // retain; Canvas is only valid while Surface is alive
}

// DrawRect fills the rectangle [l, t, r, b] with p.
func (c *Canvas) DrawRect(l, t, r, b float32, p *Paint) {
	if c == nil || c.ptr == nil || p == nil || p.ptr == nil {
		return
	}
	C.goskia_canvas_draw_rect(c.ptr, C.float(l), C.float(t), C.float(r), C.float(b), p.ptr)
}

// DrawRRect fills (or strokes, per p) a rounded rectangle over [l, t, r, b]
// with corner radii (rx, ry).
func (c *Canvas) DrawRRect(l, t, r, b, rx, ry float32, p *Paint) {
	if c == nil || c.ptr == nil || p == nil || p.ptr == nil {
		return
	}
	C.goskia_canvas_draw_rrect(c.ptr, C.float(l), C.float(t), C.float(r), C.float(b),
		C.float(rx), C.float(ry), p.ptr)
}

// DrawPath fills (or strokes, per p) the given path.
func (c *Canvas) DrawPath(path *Path, p *Paint) {
	if c == nil || c.ptr == nil || path == nil || path.ptr == nil || p == nil || p.ptr == nil {
		return
	}
	C.goskia_canvas_draw_path(c.ptr, path.ptr, p.ptr)
}

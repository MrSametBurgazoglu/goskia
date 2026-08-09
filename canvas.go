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

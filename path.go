package goskia

/*
#include "goskia.h"
*/
import "C"

// Path wraps an in-progress Skia path. In m150, path construction lives on
// SkPathBuilder; the C shim holds one and snapshots it to an immutable SkPath
// at DrawPath time. Delete when done (the builder is heap-allocated in C).
type Path struct{ ptr *C.goskia_path }

// NewPath constructs an empty Path.
func NewPath() *Path {
	p := C.goskia_path_new()
	if p == nil {
		return nil
	}
	return &Path{ptr: p}
}

// MoveTo starts a new contour at (x, y).
func (p *Path) MoveTo(x, y float32) {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_path_move_to(p.ptr, C.float(x), C.float(y))
}

// LineTo appends a line from the current point to (x, y).
func (p *Path) LineTo(x, y float32) {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_path_line_to(p.ptr, C.float(x), C.float(y))
}

// QuadTo appends a quadratic curve from the current point to (x2, y2),
// using (x1, y1) as the control point.
func (p *Path) QuadTo(x1, y1, x2, y2 float32) {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_path_quad_to(p.ptr, C.float(x1), C.float(y1), C.float(x2), C.float(y2))
}

// CubicTo adds a cubic Bezier segment from the current point through the two
// control points to (x3, y3). CSS reaches for it in clip-path's path() and in
// every curve an SVG `d` carries; a quadratic cannot express those exactly.
func (p *Path) CubicTo(x1, y1, x2, y2, x3, y3 float32) {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_path_cubic_to(p.ptr, C.float(x1), C.float(y1),
		C.float(x2), C.float(y2), C.float(x3), C.float(y3))
}

// Close closes the current contour with a line back to its MoveTo point.
func (p *Path) Close() {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_path_close(p.ptr)
}

// Delete releases the path. Idempotent.
func (p *Path) Delete() {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_path_delete(p.ptr)
	p.ptr = nil
}

package goskia

/*
#include "goskia.h"
*/
import "C"

import "unsafe"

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

// AddPolygon appends one contour through the x,y pairs in xy, closed when
// close is set. It is MoveTo and a LineTo per point in a single call: a
// caller handing over flattened outlines crossed the cgo boundary once per
// vertex, which was most of what recording a canvas stroke cost.
func (p *Path) AddPolygon(xy []float32, close bool) {
	if p == nil || p.ptr == nil || len(xy) < 2 {
		return
	}
	var closeFlag C.int
	if close {
		closeFlag = 1
	}
	C.goskia_path_add_polygon(p.ptr, (*C.float)(unsafe.Pointer(&xy[0])), C.int(len(xy)/2), closeFlag)
}

// SetEvenOdd picks the fill rule: even-odd when evenOdd is set, nonzero
// winding (the default) otherwise. It governs both DrawPath and ClipPath.
func (p *Path) SetEvenOdd(evenOdd bool) {
	if p == nil || p.ptr == nil {
		return
	}
	var flag C.int
	if evenOdd {
		flag = 1
	}
	C.goskia_path_set_even_odd(p.ptr, flag)
}

// StrokeCap is how an open stroke's ends are drawn.
type StrokeCap int

const (
	CapButt StrokeCap = iota
	CapRound
	CapSquare
)

// StrokeJoin is how a stroke's corners are drawn.
type StrokeJoin int

const (
	JoinMiter StrokeJoin = iota
	JoinRound
	JoinBevel
)

// Stroke describes a stroke for Path.Stroked. Dash, when it holds an even
// number of positive intervals, dashes the stroke starting Phase into it.
type Stroke struct {
	Width float32
	Cap   StrokeCap
	Join  StrokeJoin
	Miter float32
	Dash  []float32
	Phase float32
}

// Stroked is the area stroking the path covers, as a new path to fill —
// Skia's stroker, which is Chromium's: its caps, joins and dashes, rather
// than an approximation of them. ctm, when given, is the matrix the result is
// drawn under, for the stroker's precision. nil for a width that strokes
// nothing. The caller deletes the result.
func (p *Path) Stroked(stroke Stroke, ctm *Matrix) *Path {
	if p == nil || p.ptr == nil || !(stroke.Width > 0) {
		return nil
	}
	var dash *C.float
	if len(stroke.Dash) >= 2 {
		dash = (*C.float)(unsafe.Pointer(&stroke.Dash[0]))
	}
	out := C.goskia_path_stroked(p.ptr, C.float(stroke.Width), C.int(stroke.Cap), C.int(stroke.Join),
		C.float(stroke.Miter), dash, C.int(len(stroke.Dash)), C.float(stroke.Phase), matrixArg(ctm))
	if out == nil {
		return nil
	}
	return &Path{ptr: out}
}

// Transform maps the path through m (SkMatrix's affine row order), in place.
func (p *Path) Transform(m Matrix) {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_path_transform(p.ptr, (*C.float)(unsafe.Pointer(&m[0])))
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

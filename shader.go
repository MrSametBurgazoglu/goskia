package goskia

/*
#include "goskia.h"
*/
import "C"

import (
	"math"
	"unsafe"
)

// Shader computes a colour per pixel. Set on a Paint it replaces that paint's
// flat colour, so the same DrawRect that fills a box in one colour fills it
// with a gradient instead.
//
// Heap-allocated in C; call Delete when done. A shader is independent of any
// surface, so one can be built once and drawn on any canvas — but the
// constructors here are cheap enough (they sort and validate stops, nothing
// more) that building one per draw is a reasonable thing to do.
type Shader struct{ ptr *C.goskia_shader }

// TileMode decides what a gradient does outside its stop range.
type TileMode int

const (
	// TileClamp holds the end colours — an ordinary CSS gradient.
	TileClamp TileMode = 0
	// TileRepeat starts over — a CSS repeating-gradient.
	TileRepeat TileMode = 1
	// TileMirror alternates direction each period.
	TileMirror TileMode = 2
	// TileDecal is transparent outside the range.
	TileDecal TileMode = 3
)

// Stops is the colour ramp of a gradient: colours in 0xAARRGGBB (Skia's order,
// not premultiplied), and optionally one position per colour in 0..1.
//
// Positions must be non-decreasing. A nil Positions spaces the colours evenly.
// InPremul interpolates in premultiplied space, which is what CSS asks for and
// is the difference between a fade to transparent that keeps its hue and one
// that darkens on the way.
type Stops struct {
	Colors    []uint32
	Positions []float32
	Tile      TileMode
	InPremul  bool
}

// valid reports whether the ramp can be handed to Skia, and is where the
// constructors below bail out rather than passing something C would reject.
func (s Stops) valid() bool {
	if len(s.Colors) < 2 {
		return false
	}
	return len(s.Positions) == 0 || len(s.Positions) == len(s.Colors)
}

// Matrix is a local matrix in SkMatrix's affine row order: ScaleX, SkewX,
// TransX, SkewY, ScaleY, TransY. It maps the shader's own coordinates into the
// canvas's, which is how a circular factory draws an ellipse.
type Matrix [6]float32

// Scaled is the matrix that scales by (sx, sy) about the origin and then moves
// the origin to (tx, ty) — the composition an elliptical radial gradient wants.
func Scaled(sx, sy, tx, ty float32) Matrix {
	return Matrix{sx, 0, tx, 0, sy, ty}
}

// Rotated is the matrix that turns the shader's own axes by degrees clockwise
// about (tx, ty), which becomes the shader's origin.
//
// This is how a sweep gradient is aimed. SweepGradient measures from the
// positive x axis and, however the angles are written, only ever draws the turn
// between 0 and 360 degrees — so an angle offset expressed as a negative
// startAngle is clamped away and the ramp comes out wrong. Turning the
// coordinate space instead leaves the angles inside the range Skia honours.
func Rotated(degrees, tx, ty float32) Matrix {
	radians := float64(degrees) * math.Pi / 180
	sin, cos := float32(math.Sin(radians)), float32(math.Cos(radians))
	return Matrix{cos, -sin, tx, sin, cos, ty}
}

// pointers packs a ramp into the C arguments, keeping the Go slices alive for
// the duration of the call through the returned unsafe.Pointers' referents.
func (s Stops) pointers() (*C.uint32_t, *C.float, C.int, C.int, C.int) {
	colors := (*C.uint32_t)(unsafe.Pointer(&s.Colors[0]))
	var positions *C.float
	if len(s.Positions) > 0 {
		positions = (*C.float)(unsafe.Pointer(&s.Positions[0]))
	}
	premul := C.int(0)
	if s.InPremul {
		premul = 1
	}
	return colors, positions, C.int(len(s.Colors)), C.int(s.Tile), premul
}

func matrixArg(lm *Matrix) *C.float {
	if lm == nil {
		return nil
	}
	return (*C.float)(unsafe.Pointer(&lm[0]))
}

// NewLinearGradient runs the ramp along the line from (x0, y0) to (x1, y1).
// Returns nil if the ramp is invalid.
func NewLinearGradient(x0, y0, x1, y1 float32, stops Stops, lm *Matrix) *Shader {
	if !stops.valid() {
		return nil
	}
	points := [4]C.float{C.float(x0), C.float(y0), C.float(x1), C.float(y1)}
	colors, positions, count, tile, premul := stops.pointers()
	shader := C.goskia_shader_new_linear(&points[0], colors, positions,
		count, tile, premul, matrixArg(lm))
	if shader == nil {
		return nil
	}
	return &Shader{ptr: shader}
}

// NewRadialGradient runs the ramp outwards from (cx, cy) to radius. The circle
// is the only shape the factory has; an ellipse is radius 1 with a local matrix
// scaling each axis by its own radius.
func NewRadialGradient(cx, cy, radius float32, stops Stops, lm *Matrix) *Shader {
	if !stops.valid() || radius <= 0 {
		return nil
	}
	colors, positions, count, tile, premul := stops.pointers()
	shader := C.goskia_shader_new_radial(C.float(cx), C.float(cy), C.float(radius),
		colors, positions, count, tile, premul, matrixArg(lm))
	if shader == nil {
		return nil
	}
	return &Shader{ptr: shader}
}

// NewTwoPointConicalGradient runs the ramp between two circles: the general
// radial form, and the one to reach for when the ramp does not start at the
// centre. A CSS radial gradient whose first stop sits away from zero, and every
// repeating one, need an inner radius that NewRadialGradient cannot express.
//
// r0 may be zero, which degenerates to the ordinary radial case.
func NewTwoPointConicalGradient(cx0, cy0, r0, cx1, cy1, r1 float32,
	stops Stops, lm *Matrix) *Shader {
	if !stops.valid() || r1 <= 0 || r0 < 0 {
		return nil
	}
	colors, positions, count, tile, premul := stops.pointers()
	shader := C.goskia_shader_new_two_point_conical(
		C.float(cx0), C.float(cy0), C.float(r0),
		C.float(cx1), C.float(cy1), C.float(r1),
		colors, positions, count, tile, premul, matrixArg(lm))
	if shader == nil {
		return nil
	}
	return &Shader{ptr: shader}
}

// NewSweepGradient runs the ramp around (cx, cy), from startAngle to endAngle
// in degrees measured from the positive x axis. A CSS conic gradient measures
// from straight up, which is a rotation in the local matrix.
func NewSweepGradient(cx, cy, startAngle, endAngle float32, stops Stops, lm *Matrix) *Shader {
	if !stops.valid() {
		return nil
	}
	colors, positions, count, tile, premul := stops.pointers()
	shader := C.goskia_shader_new_sweep(C.float(cx), C.float(cy),
		C.float(startAngle), C.float(endAngle),
		colors, positions, count, tile, premul, matrixArg(lm))
	if shader == nil {
		return nil
	}
	return &Shader{ptr: shader}
}

// Delete releases the shader. Idempotent.
func (s *Shader) Delete() {
	if s == nil || s.ptr == nil {
		return
	}
	C.goskia_shader_delete(s.ptr)
	s.ptr = nil
}

package goskia

/*
#cgo CXXFLAGS: -std=c++20 -I${SRCDIR}/deps
#cgo LDFLAGS: -L${SRCDIR}/deps/linux_amd64 -lskia -lfreetype -lfontconfig -lstdc++ -lm
#include "goskia.h"
*/
import "C"

import "unsafe"

// Surface is a CPU-backed Skia drawing target.
type Surface struct {
	ptr    *C.goskia_surface
	width  int
	height int
	canvas *Canvas // lazily initialized; tied to surface lifetime
}

// NewRasterSurface creates a CPU-backed N32-premul surface width x height.
func NewRasterSurface(width, height int) *Surface {
	s := C.goskia_surface_new_raster(C.int(width), C.int(height))
	if s == nil {
		return nil
	}
	return &Surface{ptr: s, width: width, height: height}
}

// Width returns the surface width in pixels.
func (s *Surface) Width() int { return s.width }

// Height returns the surface height in pixels.
func (s *Surface) Height() int { return s.height }

// Canvas returns the surface's drawing context. Non-owning: the Canvas dies
// with the Surface. Cached: repeated calls return the same Canvas.
func (s *Surface) Canvas() *Canvas {
	if s == nil || s.ptr == nil {
		return nil
	}
	if s.canvas != nil {
		return s.canvas
	}
	c := C.goskia_surface_get_canvas(s.ptr)
	if c == nil {
		return nil
	}
	s.canvas = &Canvas{ptr: c, surface: s}
	return s.canvas
}

// ReadPixels copies the whole surface into a new width*height*4 byte slice
// (N32 premul). Returns nil on failure.
func (s *Surface) ReadPixels() []byte {
	if s == nil || s.ptr == nil {
		return nil
	}
	buf := make([]byte, s.width*s.height*4)
	rowBytes := s.width * 4
	ok := C.goskia_surface_read_pixels(s.ptr, unsafe.Pointer(&buf[0]), C.int(rowBytes))
	if ok == 0 {
		return nil
	}
	return buf
}

// Delete releases the surface. Idempotent.
func (s *Surface) Delete() {
	if s == nil || s.ptr == nil {
		return
	}
	C.goskia_surface_delete(s.ptr)
	s.ptr = nil
	s.canvas = nil
}

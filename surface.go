package goskia

/*
#cgo CXXFLAGS: -std=c++20 -I${SRCDIR}/deps
#cgo LDFLAGS: -L${SRCDIR}/deps/linux_amd64 -lskia -lfreetype -lfontconfig -lstdc++ -lm
#include "goskia.h"
*/
import "C"

// Surface is a CPU-backed Skia drawing target.
type Surface struct{ ptr *C.goskia_surface }

// NewRasterSurface creates a CPU-backed N32-premul surface width x height.
func NewRasterSurface(width, height int) *Surface {
	s := C.goskia_surface_new_raster(C.int(width), C.int(height))
	if s == nil {
		return nil
	}
	return &Surface{ptr: s}
}

// Delete releases the surface. Idempotent.
func (s *Surface) Delete() {
	if s == nil || s.ptr == nil {
		return
	}
	C.goskia_surface_delete(s.ptr)
	s.ptr = nil
}

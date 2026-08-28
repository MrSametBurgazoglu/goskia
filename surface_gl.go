//go:build gl

package goskia

/*
#cgo CXXFLAGS: -std=c++20 -I${SRCDIR}/deps
#cgo pkg-config: egl gl
#cgo LDFLAGS: -L${SRCDIR}/deps/linux_amd64 -lskia -lfreetype -lfontconfig -lstdc++ -lm
#include "goskia.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"runtime"
)

// GPU-backed surfaces, behind the `gl` build tag.
//
// The tag is not a preference — it is what keeps the default build from
// needing EGL headers or GL libraries at all. Everything in this file and in
// goskia_gl.cc is absent from a build that does not ask for it, and
// [GLAvailable] answers false there, which is what an engine chooses its paint
// path from.
//
// # Honest absence
//
// A machine with the libraries and no usable driver — a container, a CI
// runner, a session with no GPU — fails at [NewGLContext] with a typed error
// naming which step failed. It never panics and it never falls back to a CPU
// surface pretending to be a GPU one: a caller that asked for the GPU path has
// to be able to tell that it did not get it.

// GLAvailable reports whether this binary was built with GPU support. It is a
// constant per build, not a runtime probe — see NewGLContext for that.
func GLAvailable() bool { return true }

// GLContext is a GL context and Skia's Ganesh context over it.
type GLContext struct {
	ptr *C.goskia_gl_context
}

// NewGLContext creates a GPU context on EGL's surfaceless platform.
//
// The error names the step that failed, because "no GPU" and "no desktop
// OpenGL" and "this driver has no surfaceless platform" are three different
// things to tell somebody, and only the last is worth changing a build for.
func NewGLContext() (*GLContext, error) {
	ptr := C.goskia_gl_context_new()
	if ptr == nil {
		return nil, errors.New("goskia: " + lastGLError())
	}
	context := &GLContext{ptr: ptr}
	// A GL context outliving its Go handle would keep a driver's worth of
	// memory for the life of the process.
	runtime.SetFinalizer(context, func(c *GLContext) { c.Close() })
	return context, nil
}

func lastGLError() string {
	if message := C.goskia_gl_last_error(); message != nil {
		return C.GoString(message)
	}
	return "unknown GL failure"
}

// Close releases the context and everything Skia allocated in it.
func (c *GLContext) Close() {
	if c == nil || c.ptr == nil {
		return
	}
	C.goskia_gl_context_delete(c.ptr)
	c.ptr = nil
	runtime.SetFinalizer(c, nil)
}

// NewGLSurface creates a GPU-backed surface. The Surface behaves exactly as a
// raster one — the same Canvas, the same readback — which is the whole point:
// a caller draws the same way and pays a different price.
func (c *GLContext) NewGLSurface(width, height int) (*Surface, error) {
	if c == nil || c.ptr == nil {
		return nil, errors.New("goskia: the GL context is closed")
	}
	s := C.goskia_surface_new_gl(c.ptr, C.int(width), C.int(height))
	if s == nil {
		return nil, errors.New("goskia: " + lastGLError())
	}
	return &Surface{ptr: s, width: width, height: height, gl: c}, nil
}

// Flush submits queued drawing.
//
// It is exported because the caller that needs it — an engine reading the
// frame back — cannot know whether the surface it holds is GPU-backed, and
// should not have to: on a raster surface this is nothing, and calling it
// unconditionally before a readback is the whole contract.
func (s *Surface) Flush() {
	if s == nil || s.gl == nil || s.gl.ptr == nil {
		return
	}
	C.goskia_gl_flush(s.gl.ptr)
}

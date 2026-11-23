package goskia

/*
#cgo CXXFLAGS: -std=c++20 -fno-rtti -I${SRCDIR}/deps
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

// GPU-backed surfaces.
//
// These used to sit behind a `gl` build tag so a default build needed no EGL
// headers or GL libraries. The engine this package exists for now draws only
// on the GPU, so GL is part of every build and the tag is gone.
//
// # Honest absence
//
// A machine with the libraries and no usable driver — a container, a CI
// runner, a session with no GPU — fails at [NewGLContext] with a typed error
// naming which step failed. It never panics and it never falls back to a CPU
// surface pretending to be a GPU one: a caller that asked for the GPU path has
// to be able to tell that it did not get it.

// GLAvailable reports whether this binary was built with GPU support. Every
// build is; it is kept for callers written against the tagged API. Whether a
// driver is reachable is NewGLContext's question.
func GLAvailable() bool { return true }

// GLContext is a GL context and Skia's Ganesh context over it.
type GLContext struct {
	ptr  *C.goskia_gl_context
	bind bindState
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

// MakeCurrent binds the context to the calling OS thread, reporting whether it
// could.
//
// A caller that draws from one goroutine for a process's life never needs it:
// the constructor bound the context to the thread it ran on, and that is where
// the drawing happens. A caller that draws from *several* — a test harness with
// a goroutine per case, a renderer that hands frames to a pool — has to say
// "this thread now" before each one, and lock the goroutine to its thread for
// as long as the drawing lasts. Without it every GL call after the first
// scheduling point goes to a thread with no current context, succeeds, and
// changes nothing: the frame comes out blank.
//
// Rebinding to the thread that already holds the context is a no-op in EGL, so
// calling this per frame costs a driver call and is the safe default.
func (c *GLContext) MakeCurrent() bool {
	if c == nil || c.ptr == nil {
		return false
	}
	return C.goskia_gl_context_make_current(c.ptr) != 0
}

// ReleaseCurrent unbinds the context from the calling thread, which a caller
// does when it has finished a frame and another goroutine may draw the next.
//
// It is not tidiness. EGL allows a context to be current on **one thread at a
// time**, so a thread that keeps a binding it has finished with makes the next
// thread's MakeCurrent fail — and that failure is silent in the worst way: the
// next frame draws through no context at all and comes out blank.
func (c *GLContext) ReleaseCurrent() {
	if c == nil || c.ptr == nil {
		return
	}
	C.goskia_gl_context_release_current(c.ptr)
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

// Renderer is GL_RENDERER: which driver and device the context draws with.
// The context must be current on this thread. Mesa answers "llvmpipe ..." or
// "softpipe" when it could not reach a GPU and rasterises on the CPU instead,
// which a caller that wants the GPU has to treat as having none.
func (c *GLContext) Renderer() string {
	if c == nil || c.ptr == nil {
		return ""
	}
	name := C.goskia_gl_renderer(c.ptr)
	if name == nil {
		return ""
	}
	return C.GoString(name)
}

// NewGLSurfaceTagged is NewGLSurface with a colour space, as
// NewRasterSurfaceTagged is NewRasterSurface with one: drawing in sRGB onto a
// Display-P3 surface converts.
func (c *GLContext) NewGLSurfaceTagged(width, height int, space ColorSpace) (*Surface, error) {
	if c == nil || c.ptr == nil {
		return nil, errors.New("goskia: the GL context is closed")
	}
	s := C.goskia_surface_new_gl_tagged(c.ptr, C.int(width), C.int(height), C.int(space))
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

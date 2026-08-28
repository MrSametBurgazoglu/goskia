//go:build !gl

package goskia

// The CPU build's half of the GPU seam.
//
// It exists so that callers do not need a build tag of their own: they ask
// GLAvailable, and a CPU build says no. The alternative — every caller
// carrying `//go:build gl` — spreads the decision across the codebase instead
// of keeping it here.

// GLContext exists on this build so that Surface can name it in a field
// without every file that touches a Surface needing a build tag. Nothing can
// construct one here — NewGLContext is not defined — so the field is always
// nil and flushGPU below is always nothing.
type GLContext struct{}

// GLAvailable reports whether this binary was built with GPU support. False
// here, and honestly: there is no GL code in this binary to fall back to.
func GLAvailable() bool { return false }

// Flush is nothing on a CPU build: a raster surface's pixels are already where
// a readback looks. It exists so a caller can flush unconditionally without
// knowing which kind of surface it holds.
func (s *Surface) Flush() {}

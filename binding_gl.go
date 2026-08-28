//go:build gl

package goskia

import (
	"runtime"
	"sync"
	"syscall"
)

// Nested GL binding, counted per OS thread.
//
// # The bug this exists to prevent
//
// MakeCurrent and ReleaseCurrent are a matched pair, and callers nest them. A
// frame binds the context and draws; *inside* that frame a <canvas> is read,
// and the canvas binds the context too, because it has no way to know a frame
// is already in progress. The canvas then releases — and EGL does not count.
// The release is absolute: it unbinds the context while the frame is still
// drawing through it, and every call in the rest of that frame goes nowhere.
//
// The symptom is not an error. It is a frame that is partly drawn, or blank,
// or composited from a surface nothing was rasterised into. That is what made
// the first attempt at GPU canvas rasterising cost a day: a translucent canvas
// over white came out black, which reads as a blending bug and is a context
// ownership bug.
//
// # Why per thread, and not one counter
//
// EGL allows a context to be current on **one thread at a time**, and this
// process drives several tabs from several goroutines. A single global depth
// would let thread A's release be cancelled by thread B's bind, which is the
// same failure with more steps. So the depth is keyed by the OS thread that
// actually owns the binding, and a bind from a *different* thread while one is
// held is refused rather than silently stealing it.
//
// # Why the thread id is honest here
//
// A goroutine may move between OS threads at any time — except while it is
// locked to one, which is exactly the state Acquire establishes and holds until
// the matching Release. So the id read at Acquire is the id the whole nested
// region runs on, and reading it again at Release yields the same value. Taking
// the id *before* locking would be the bug; this does not.
//
// Linux only, like everything else behind this tag: EGL, GTK4 and the surface
// this draws into are all Linux here, and syscall.Gettid is the thread id the
// kernel and the driver already agree on.

var bindings struct {
	sync.Mutex
	// depth is how many Acquires are outstanding on the owning thread, and
	// owner is that thread. depth 0 means nothing is bound and owner is
	// meaningless.
	depth int
	owner int
}

// Acquire makes the context current on this goroutine's OS thread and locks the
// goroutine there, or — if this thread already holds it — records one more level
// of nesting and does no GL work at all.
//
// It reports whether the caller now holds a binding. A false means the context
// could not be bound and the caller must not draw; **Release must not be called
// for a false**, exactly as with a mutex TryLock.
func (c *GLContext) Acquire() bool {
	if c == nil || c.ptr == nil {
		return false
	}
	// Locked before the thread id is read, so the id cannot go stale between
	// the two — see the note above.
	runtime.LockOSThread()
	self := syscall.Gettid()

	bindings.Lock()
	if bindings.depth > 0 {
		if bindings.owner != self {
			// Another thread holds the context. Refusing is the honest answer:
			// EGL would fail this bind anyway, and stealing it would blank
			// whatever that thread is in the middle of drawing.
			bindings.Unlock()
			runtime.UnlockOSThread()
			return false
		}
		bindings.depth++
		bindings.Unlock()
		// Already current on this thread: no eglMakeCurrent, and in particular
		// no resetContext, which would throw away Ganesh's state mid-frame.
		return true
	}
	bindings.Unlock()

	if !c.MakeCurrent() {
		runtime.UnlockOSThread()
		return false
	}

	bindings.Lock()
	bindings.depth = 1
	bindings.owner = self
	bindings.Unlock()
	return true
}

// Release gives back one level. The context is unbound, and the goroutine
// unlocked from its thread, only when the outermost Acquire is released.
func (c *GLContext) Release() {
	if c == nil || c.ptr == nil {
		return
	}
	bindings.Lock()
	if bindings.depth == 0 || bindings.owner != syscall.Gettid() {
		// A Release without a matching Acquire, or from the wrong thread.
		// Doing nothing is right: unbinding here would take the context away
		// from the thread that does own it.
		bindings.Unlock()
		return
	}
	bindings.depth--
	last := bindings.depth == 0
	bindings.Unlock()

	if !last {
		return
	}
	c.ReleaseCurrent()
	runtime.UnlockOSThread()
}

// HeldDepth is how deep the current nesting is on this thread: 0 when this
// thread holds no binding. For tests and for an assertion at a seam that
// believes it is inside a frame.
func HeldDepth() int {
	bindings.Lock()
	defer bindings.Unlock()
	if bindings.depth == 0 || bindings.owner != syscall.Gettid() {
		return 0
	}
	return bindings.depth
}

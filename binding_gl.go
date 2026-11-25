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
// # Per context
//
// The count lives on the context. EGL's rule is one thread per context, so two
// contexts can be held by two threads at once, and a process that gives
// off-screen work (a worker's canvas) a context of its own needs exactly
// that: the main thread can hold its frame context while a worker binds the
// other one.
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

type bindState struct {
	sync.Mutex
	// depth is how many Acquires are outstanding on the owning thread, and
	// owner is that thread. depth 0 means nothing is bound and owner is
	// meaningless.
	depth int
	owner int
}

// beforeUnbind, when set, runs in the last Release just before the context is
// flushed and unbound. Tests only: it holds that window open, which is where
// another thread's Acquire used to find the context free while this thread
// still had it current.
var beforeUnbind func()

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

	c.bind.Lock()
	defer c.bind.Unlock()
	if c.bind.depth > 0 {
		if c.bind.owner != self {
			// Another thread holds the context. Refusing is the honest answer:
			// EGL would fail this bind anyway, and stealing it would blank
			// whatever that thread is in the middle of drawing.
			runtime.UnlockOSThread()
			return false
		}
		c.bind.depth++
		// Already current on this thread: no eglMakeCurrent, and in particular
		// no resetContext, which would throw away Ganesh's state mid-frame.
		return true
	}
	// The bind happens under the lock, and so does recording it. Checking
	// depth, unlocking, and only then binding let two threads both see a free
	// context and both bind it — Mesa does not reliably refuse the second
	// eglMakeCurrent of a surfaceless context — and two workers' canvases then
	// flushed one GrDirectContext from two threads at once and crashed in the
	// driver (WPT offscreencanvas.convert.to.blob.w).
	if !c.MakeCurrent() {
		runtime.UnlockOSThread()
		return false
	}
	c.bind.depth = 1
	c.bind.owner = self
	return true
}

// Release gives back one level. The context is unbound, and the goroutine
// unlocked from its thread, only when the outermost Acquire is released.
func (c *GLContext) Release() {
	if c == nil || c.ptr == nil {
		return
	}
	c.bind.Lock()
	defer c.bind.Unlock()
	if c.bind.depth == 0 || c.bind.owner != syscall.Gettid() {
		// A Release without a matching Acquire, or from the wrong thread.
		// Doing nothing is right: unbinding here would take the context away
		// from the thread that does own it.
		return
	}
	c.bind.depth--
	if c.bind.depth > 0 {
		// Still bound for the outer Acquire, but this Release's own thread
		// lock goes: every Acquire locks, nested or not, so every Release
		// unlocks. Returning before the unlock left the goroutine locked one
		// level deeper per nested pair, a goroutine that ended so locked took
		// its OS thread with it, and a tab whose every call is a goroutine of
		// its own made and retired threads by the thousand.
		runtime.UnlockOSThread()
		return
	}
	// Unbound before the lock goes, for the same reason Acquire binds under
	// it: another thread may bind the moment depth reads zero, and this one
	// has to have let go by then.
	if beforeUnbind != nil {
		beforeUnbind()
	}
	c.ReleaseCurrent()
	runtime.UnlockOSThread()
}

// HeldDepth is how deep the current nesting is on this thread: 0 when this
// thread holds no binding. For tests and for an assertion at a seam that
// believes it is inside a frame.
func (c *GLContext) HeldDepth() int {
	if c == nil {
		return 0
	}
	c.bind.Lock()
	defer c.bind.Unlock()
	if c.bind.depth == 0 || c.bind.owner != syscall.Gettid() {
		return 0
	}
	return c.bind.depth
}

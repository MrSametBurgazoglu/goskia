package goskia

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// The nesting these tests cover is the whole reason the registry exists: a
// frame binds the context, and something inside that frame binds it again and
// releases, and the frame must still be drawing afterwards.

func testContext(t *testing.T) *GLContext {
	t.Helper()
	// The constructor binds the context to the thread it runs on, and the
	// release has to happen on that same thread: a goroutine that moved
	// between the two left the context current on a thread nobody would
	// release it from, and the next Acquire failed about one run in fifteen.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	context, err := NewGLContext()
	if err != nil {
		t.Skipf("no GPU context on this machine: %v", err)
	}
	t.Cleanup(context.Close)
	// The constructor leaves the context bound to the creating thread; the
	// registry assumes it starts from nothing.
	context.ReleaseCurrent()
	return context
}

func TestNestedAcquireKeepsTheContextBound(t *testing.T) {
	context := testContext(t)

	if !context.Acquire() {
		t.Fatal("the first Acquire failed")
	}
	if got := context.HeldDepth(); got != 1 {
		t.Fatalf("depth after one Acquire = %d, want 1", got)
	}

	// The inner acquire — this is the canvas, inside a frame.
	if !context.Acquire() {
		t.Fatal("the nested Acquire failed")
	}
	if got := context.HeldDepth(); got != 2 {
		t.Fatalf("depth after two Acquires = %d, want 2", got)
	}

	// **The line the whole file is about.** The inner release must not unbind:
	// the frame around it is still drawing.
	context.Release()
	if got := context.HeldDepth(); got != 1 {
		t.Fatalf("the inner Release dropped the depth to %d, want 1", got)
	}
	// And the context is still usable — a surface allocated here would have
	// failed if the binding had gone.
	surface, err := context.NewGLSurface(4, 4)
	if err != nil {
		t.Fatalf("the context stopped working after the inner Release: %v", err)
	}
	surface.Delete()

	context.Release()
	if got := context.HeldDepth(); got != 0 {
		t.Fatalf("depth after the outer Release = %d, want 0", got)
	}
}

// A drawing that survives a nested acquire/release is the behavioural version
// of the test above: pixels, not a counter.
func TestDrawingSurvivesANestedBinding(t *testing.T) {
	context := testContext(t)
	if !context.Acquire() {
		t.Fatal("Acquire failed")
	}
	defer context.Release()

	surface, err := context.NewGLSurface(8, 8)
	if err != nil {
		t.Fatalf("NewGLSurface: %v", err)
	}
	defer surface.Delete()

	canvas := surface.Canvas()
	canvas.Clear(0xff000000)

	// Something nested binds and releases in the middle of the frame.
	if !context.Acquire() {
		t.Fatal("the nested Acquire failed")
	}
	context.Release()

	paint := NewPaint()
	defer paint.Delete()
	paint.SetColor(0xff00ff00)
	canvas.DrawRect(0, 0, 8, 8, paint)
	surface.Flush()

	pixels := make([]byte, 8*8*4)
	if !surface.ReadPixelsRGBAInto(pixels, 8*4) {
		t.Fatal("readback failed")
	}
	// Green, not the black clear: the drawing after the nested release landed.
	if pixels[0] != 0x00 || pixels[1] != 0xff || pixels[2] != 0x00 {
		t.Errorf("pixel is %v, want green — the nested Release unbound the frame",
			pixels[:4])
	}
}

// Release without Acquire, and Release from a thread that holds nothing, must
// both do nothing rather than unbind somebody else's context.
func TestUnmatchedReleaseIsIgnored(t *testing.T) {
	context := testContext(t)

	context.Release() // nothing held
	if got := context.HeldDepth(); got != 0 {
		t.Fatalf("depth = %d after a bare Release", got)
	}

	if !context.Acquire() {
		t.Fatal("Acquire failed")
	}
	depth := context.HeldDepth()
	done := make(chan int)
	go func() {
		// A different goroutine, and — because the holder is locked to its
		// thread — a different OS thread. Its Release must not take the
		// binding away from the holder.
		context.Release()
		done <- context.HeldDepth()
	}()
	if got := <-done; got != 0 {
		t.Errorf("a non-owning thread reports depth %d, want 0", got)
	}
	if got := context.HeldDepth(); got != depth {
		t.Errorf("a foreign Release changed the owner's depth to %d, want %d", got, depth)
	}
	context.Release()
}

// Several goroutines contending is the case the registry is keyed per thread
// for. Each either gets the context to itself or is refused; none may draw
// through a binding another holds, and the depth must return to zero.
func TestConcurrentAcquireIsSerialised(t *testing.T) {
	context := testContext(t)

	var wg sync.WaitGroup
	var granted, refused int
	var mu sync.Mutex
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !context.Acquire() {
				mu.Lock()
				refused++
				mu.Unlock()
				return
			}
			if got := context.HeldDepth(); got != 1 {
				t.Errorf("a holder sees depth %d, want 1", got)
			}
			mu.Lock()
			granted++
			mu.Unlock()
			context.Release()
		}()
	}
	wg.Wait()

	if granted+refused != 8 {
		t.Errorf("%d granted + %d refused, want 8", granted, refused)
	}
	if granted == 0 {
		t.Error("no goroutine ever got the context")
	}
	if got := context.HeldDepth(); got != 0 {
		t.Errorf("depth after everything released = %d, want 0", got)
	}
}

// Two contexts are two bindings: a thread holding one does not stop another
// thread binding the other. This is what lets a worker's canvas draw on the
// GPU while the main thread is inside a frame.
func TestTwoContextsBindOnTwoThreadsAtOnce(t *testing.T) {
	first := testContext(t)
	second := testContext(t)
	if !first.Acquire() {
		t.Fatal("first Acquire failed")
	}
	defer first.Release()
	done := make(chan bool)
	go func() {
		ok := second.Acquire()
		if ok {
			second.Release()
		}
		done <- ok
	}()
	if !<-done {
		t.Error("the second context could not be bound on another thread while the first was held")
	}
}

// No thread may bind a context another thread is still letting go of. The
// last Release gave up the count, unlocked, and only then flushed and unbound;
// another thread's Acquire in that window saw the context free and either was
// refused by EGL — a spurious failure — or, where the driver did not refuse,
// bound it and reset Ganesh while the first thread was still flushing it. Two
// workers' canvases crashed in the driver that way
// (offscreencanvas.convert.to.blob.w). It must wait, then bind.
func TestAcquireWaitsForAnotherThreadsRelease(t *testing.T) {
	c := testContext(t)
	var inTail atomic.Bool
	type result struct{ ok, duringTail bool }
	got := make(chan result, 1)
	beforeUnbind = func() {
		beforeUnbind = nil
		inTail.Store(true)
		go func() {
			ok := c.Acquire()
			r := result{ok, inTail.Load()}
			if ok {
				c.Release()
			}
			got <- r
		}()
		time.Sleep(20 * time.Millisecond)
		inTail.Store(false)
	}
	t.Cleanup(func() { beforeUnbind = nil })
	done := make(chan struct{})
	go func() {
		defer close(done)
		if !c.Acquire() {
			t.Error("the first Acquire failed")
			return
		}
		c.Release()
	}()
	<-done
	r := <-got
	if !r.ok {
		t.Fatal("Acquire was refused a context whose holder was releasing it")
	}
	if r.duringTail {
		t.Fatal("Acquire bound the context while its holder was still flushing and unbinding it")
	}
}

// A nested Acquire and Release leave the goroutine as unlocked as they found
// it. Each Acquire locks the OS thread and the nested Release returned before
// its unlock, so a goroutine that bound twice ended still locked, and Go
// retired its thread: the thread is gone from the task list afterwards. (The
// main thread is never retired, only parked, so a goroutine that ran there
// proves nothing and another is tried.)
func TestNestedBindingLeavesTheThreadUnlocked(t *testing.T) {
	context := testContext(t)
	// This goroutine keeps its thread, so the ones below run on others.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	checked := 0
	for attempt := 0; attempt < 8 && checked < 3; attempt++ {
		tids := make(chan int, 1)
		go func() {
			if !context.Acquire() {
				tids <- -1
				return
			}
			if !context.Acquire() {
				context.Release()
				tids <- -1
				return
			}
			context.Release()
			context.Release()
			tids <- syscall.Gettid()
		}()
		tid := <-tids
		if tid < 0 {
			t.Fatal("Acquire failed")
		}
		if tid == os.Getpid() {
			continue
		}
		checked++
		// A retired thread is gone a moment after its goroutine; a parked one
		// stays.
		task := fmt.Sprintf("/proc/self/task/%d", tid)
		deadline := time.Now().Add(300 * time.Millisecond)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(task); err != nil {
				t.Fatalf("thread %d was retired with its goroutine: the nested Release left it locked", tid)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	if checked == 0 {
		t.Skip("every goroutine ran on the main thread")
	}
}

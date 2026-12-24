package goskia

/*
#include "goskia.h"
*/
import "C"

import "runtime/cgo"

// Live drawables: the part of a recording that is drawn afresh.
//
// A Picture is fixed: every call it holds is replayed as it was made. A
// recording finished as a Drawable (Recorder.FinishDrawable) replays the
// same way and may hold callback drawables, each of which is called back on
// every replay, where it was recorded: under the matrix, the clip and the
// layers that were in force there. What a page shows round a playing video
// is the case -- a thousand boxes that have not changed, replayed, and the
// one that has, drawn.

// Drawable is a callback drawable or a recording finished as one.
type Drawable struct {
	ptr    *C.goskia_drawable
	handle cgo.Handle
}

// NewCallbackDrawable is a drawable that calls draw each time it is drawn or
// replayed, with the canvas it is being drawn into; the canvas is valid for
// the call only. The rectangle is the bounds it reports, in the coordinates
// it is drawn in. Delete it after every recording holding it is deleted.
func NewCallbackDrawable(l, t, r, b float32, draw func(*Canvas)) *Drawable {
	if draw == nil {
		return nil
	}
	handle := cgo.NewHandle(draw)
	ptr := C.goskia_drawable_new_callback(C.uintptr_t(handle), C.float(l), C.float(t), C.float(r), C.float(b))
	if ptr == nil {
		handle.Delete()
		return nil
	}
	return &Drawable{ptr: ptr, handle: handle}
}

//export goskiaDrawableDraw
func goskiaDrawableDraw(id C.uintptr_t, canvas *C.goskia_canvas) {
	draw, ok := cgo.Handle(id).Value().(func(*Canvas))
	if !ok || canvas == nil {
		return
	}
	view := &Canvas{ptr: canvas}
	draw(view)
	// The C canvas view is on the caller's stack.
	view.ptr = nil
}

// FinishDrawable ends the recording and hands it back as a drawable: the
// callback drawables drawn into it stay live. The recorder is spent, as
// after Finish.
func (r *Recorder) FinishDrawable() *Drawable {
	if r == nil || r.ptr == nil {
		return nil
	}
	ptr := C.goskia_recorder_finish_drawable(r.ptr)
	r.ptr, r.canvas.ptr = nil, nil
	if ptr == nil {
		return nil
	}
	return &Drawable{ptr: ptr}
}

// DrawDrawable draws d: into a recording, it is kept; into anything else, a
// callback drawable is called and a recording is replayed.
func (c *Canvas) DrawDrawable(d *Drawable) {
	if c == nil || c.ptr == nil || d == nil || d.ptr == nil {
		return
	}
	C.goskia_canvas_draw_drawable(c.ptr, d.ptr)
}

// PlayDrawable is DrawDrawable that never keeps d: into a recording, the calls
// d holds are recorded as they are made, and its callback drawables are called
// now, with the recording's canvas.
func (c *Canvas) PlayDrawable(d *Drawable) {
	if c == nil || c.ptr == nil || d == nil || d.ptr == nil {
		return
	}
	C.goskia_canvas_play_drawable(c.ptr, d.ptr)
}

// Delete frees the drawable. A recording keeps its own reference to each
// callback drawable in it, so a callback's Go function has to outlive the
// recording: delete the recording first.
func (d *Drawable) Delete() {
	if d == nil || d.ptr == nil {
		return
	}
	C.goskia_drawable_delete(d.ptr)
	d.ptr = nil
	if d.handle != 0 {
		d.handle.Delete()
		d.handle = 0
	}
}

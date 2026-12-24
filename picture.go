package goskia

/*
#include "goskia.h"
*/
import "C"

// Display lists: record once, replay anywhere.
//
// A Recorder's canvas takes every call a surface's canvas takes and keeps
// them as an SkPicture instead of pixels. Replaying the picture into a real
// canvas — under whatever matrix and clip that canvas has at the time — draws
// exactly what recording into it would have drawn. The picture owns its own
// references to the images it draws, so the Go-side Image wrappers can be
// deleted the moment recording ends.

// Recorder is an open recording. Finish closes it; a recorder that is never
// finished must be Deleted.
type Recorder struct {
	ptr    *C.goskia_recorder
	canvas *Canvas
}

// Picture is a finished recording, replayable into any Canvas.
type Picture struct{ ptr *C.goskia_picture }

// NewRecorder begins a recording whose cull rectangle is (0,0)-(width,height).
func NewRecorder(width, height int) *Recorder {
	if width <= 0 || height <= 0 {
		return nil
	}
	ptr := C.goskia_recorder_new(C.float(width), C.float(height))
	if ptr == nil {
		return nil
	}
	return &Recorder{ptr: ptr, canvas: &Canvas{ptr: C.goskia_recorder_canvas(ptr)}}
}

// Canvas is the recording canvas, valid until Finish or Delete.
func (r *Recorder) Canvas() *Canvas {
	if r == nil || r.ptr == nil {
		return nil
	}
	return r.canvas
}

// Finish ends the recording and hands back the picture. The recorder is
// spent: its canvas is invalid and Delete is a no-op.
func (r *Recorder) Finish() *Picture {
	if r == nil || r.ptr == nil {
		return nil
	}
	ptr := C.goskia_recorder_finish(r.ptr)
	r.ptr, r.canvas.ptr = nil, nil
	if ptr == nil {
		return nil
	}
	return &Picture{ptr: ptr}
}

// Delete frees an unfinished recording.
func (r *Recorder) Delete() {
	if r == nil || r.ptr == nil {
		return
	}
	C.goskia_recorder_delete(r.ptr)
	r.ptr, r.canvas.ptr = nil, nil
}

// Bytes is Skia's estimate of the picture's memory, images included.
func (p *Picture) Bytes() int {
	if p == nil || p.ptr == nil {
		return 0
	}
	return int(C.goskia_picture_bytes(p.ptr))
}

// Delete frees the picture.
func (p *Picture) Delete() {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_picture_delete(p.ptr)
	p.ptr = nil
}

// DrawPicture replays p with its origin at (dx, dy), under the canvas's
// current matrix and clip.
func (c *Canvas) DrawPicture(p *Picture, dx, dy float32) {
	if c == nil || c.ptr == nil || p == nil || p.ptr == nil {
		return
	}
	C.goskia_canvas_draw_picture(c.ptr, p.ptr, C.float(dx), C.float(dy))
}

// Shader tiles the picture's (l, t)-(r, b) rectangle in both directions,
// mapped to the canvas through lm — an SVG <pattern>. nil when the picture is.
func (p *Picture) Shader(l, t, r, b float32, lm *Matrix) *Shader {
	if p == nil || p.ptr == nil || !(r > l) || !(b > t) {
		return nil
	}
	shader := C.goskia_shader_new_picture(p.ptr, C.float(l), C.float(t), C.float(r), C.float(b), matrixArg(lm))
	if shader == nil {
		return nil
	}
	return &Shader{ptr: shader}
}

// Image is the picture over (0,0)-(width,height) as an image, drawn into a
// texture the first time a GPU canvas draws the image and kept there: no GL
// context is needed here, and the texture is the one a GL surface of that
// size would have held had the picture been drawn on it. The image holds the
// picture itself, so p may be deleted. nil for an empty size.
func (p *Picture) Image(width, height int) *Image {
	if p == nil || p.ptr == nil || width <= 0 || height <= 0 {
		return nil
	}
	img := C.goskia_image_from_picture(p.ptr, C.int(width), C.int(height))
	if img == nil {
		return nil
	}
	return &Image{ptr: img, width: width, height: height}
}

package goskia

/*
#include "goskia.h"
*/
import "C"

import "unsafe"

// Image is an immutable raster image on the Skia side.
//
// Both constructors copy: the Go slice is free the moment they return, and the
// Image can be drawn any number of times without touching Go memory again —
// which is what makes caching one per texture worthwhile for a consumer.
type Image struct {
	ptr           *C.goskia_image
	width, height int
}

// NewImageRGBA copies non-premultiplied RGBA8888 pixels into an Image.
//
// Non-premultiplied because that is what image.RGBA-shaped callers hold; Skia
// premultiplies on draw. rowBytes is the source stride (width*4 for a tight
// slice).
func NewImageRGBA(pix []byte, width, height, rowBytes int) *Image {
	if len(pix) == 0 || width <= 0 || height <= 0 || rowBytes < width*4 ||
		len(pix) < (height-1)*rowBytes+width*4 {
		return nil
	}
	img := C.goskia_image_new_rgba_unpremul(unsafe.Pointer(&pix[0]),
		C.int(width), C.int(height), C.int(rowBytes))
	if img == nil {
		return nil
	}
	return &Image{ptr: img, width: width, height: height}
}

// NewImageA8 copies an 8-bit coverage mask into an Image. An A8 image draws in
// the paint's colour — the glyph-mask and shadow-mask path.
func NewImageA8(alpha []byte, width, height, rowBytes int) *Image {
	if len(alpha) == 0 || width <= 0 || height <= 0 || rowBytes < width ||
		len(alpha) < (height-1)*rowBytes+width {
		return nil
	}
	img := C.goskia_image_new_a8(unsafe.Pointer(&alpha[0]),
		C.int(width), C.int(height), C.int(rowBytes))
	if img == nil {
		return nil
	}
	return &Image{ptr: img, width: width, height: height}
}

// Width and Height are the image's pixel dimensions.
func (img *Image) Width() int  { return img.width }
func (img *Image) Height() int { return img.height }

// Delete releases the image. Idempotent.
func (img *Image) Delete() {
	if img == nil || img.ptr == nil {
		return
	}
	C.goskia_image_delete(img.ptr)
	img.ptr = nil
}

// DrawImage blits img with its top-left corner at (x, y). A nil paint is a
// plain source-over blit; a paint carries alpha (and, for A8 images, colour).
// Sampling is nearest — a consumer that wants filtering scales before upload.
func (c *Canvas) DrawImage(img *Image, x, y float32, p *Paint) {
	if c == nil || c.ptr == nil || img == nil || img.ptr == nil {
		return
	}
	var paint *C.goskia_paint
	if p != nil {
		paint = p.ptr
	}
	C.goskia_canvas_draw_image(c.ptr, img.ptr, C.float(x), C.float(y), paint)
}

// DrawImageRect blits the src rectangle of img onto the dst rectangle,
// scaling with nearest sampling if the two differ.
func (c *Canvas) DrawImageRect(img *Image, sl, st, sr, sb, dl, dt, dr, db float32, p *Paint) {
	if c == nil || c.ptr == nil || img == nil || img.ptr == nil {
		return
	}
	var paint *C.goskia_paint
	if p != nil {
		paint = p.ptr
	}
	C.goskia_canvas_draw_image_rect(c.ptr, img.ptr,
		C.float(sl), C.float(st), C.float(sr), C.float(sb),
		C.float(dl), C.float(dt), C.float(dr), C.float(db), paint)
}

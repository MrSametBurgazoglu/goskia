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

// NewImageRGBA copies straight (non-premultiplied) RGBA8888 pixels into an
// Image: {0xCC,0,0,0x80} is a half-transparent red. Skia premultiplies on
// draw. rowBytes is the source stride (width*4 for a tight slice).
//
// Note that Go's own image.RGBA is *premultiplied* — a buffer that came out of
// image/draw, x/image/draw or any hand-written source-over loop wants
// NewImageRGBAPremul, and uploading it here multiplies its colour channels by
// alpha a second time.
func NewImageRGBA(pix []byte, width, height, rowBytes int) *Image {
	if !validRGBA(pix, width, height, rowBytes) {
		return nil
	}
	img := C.goskia_image_new_rgba_unpremul(unsafe.Pointer(&pix[0]),
		C.int(width), C.int(height), C.int(rowBytes))
	if img == nil {
		return nil
	}
	return &Image{ptr: img, width: width, height: height}
}

// NewImageRGBAPremul copies premultiplied RGBA8888 pixels into an Image:
// {0x66,0,0,0x80} is the same half-transparent red NewImageRGBA spells
// {0xCC,0,0,0x80}. This is the constructor for an image.RGBA, whose bytes Go
// defines as premultiplied, and for anything else composited before upload.
func NewImageRGBAPremul(pix []byte, width, height, rowBytes int) *Image {
	if !validRGBA(pix, width, height, rowBytes) {
		return nil
	}
	img := C.goskia_image_new_rgba_premul(unsafe.Pointer(&pix[0]),
		C.int(width), C.int(height), C.int(rowBytes))
	if img == nil {
		return nil
	}
	return &Image{ptr: img, width: width, height: height}
}

// validRGBA reports whether pix holds height rows of width RGBA pixels at the
// given stride — the bounds check both RGBA constructors owe the C side.
func validRGBA(pix []byte, width, height, rowBytes int) bool {
	return len(pix) > 0 && width > 0 && height > 0 && rowBytes >= width*4 &&
		len(pix) >= (height-1)*rowBytes+width*4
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
// scaling with linear sampling if the two differ — the browser's filter for
// page images. A 1:1 blit at integer coordinates is unchanged by it.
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

// DrawImageRectNearest is DrawImageRect sampled by nearest neighbour: what a
// 2D canvas draws with when imageSmoothingEnabled is false.
func (c *Canvas) DrawImageRectNearest(img *Image, sl, st, sr, sb, dl, dt, dr, db float32, p *Paint) {
	if c == nil || c.ptr == nil || img == nil || img.ptr == nil {
		return
	}
	var paint *C.goskia_paint
	if p != nil {
		paint = p.ptr
	}
	C.goskia_canvas_draw_image_rect_nearest(c.ptr, img.ptr,
		C.float(sl), C.float(st), C.float(sr), C.float(sb),
		C.float(dl), C.float(dt), C.float(dr), C.float(db), paint)
}

// Shader paints with the image, tiled per axis (TileRepeat, TileDecal for a
// canvas pattern's no-repeat axis, ...) and mapped to the canvas through lm,
// sampled linearly or by nearest neighbour.
func (img *Image) Shader(tileX, tileY TileMode, nearest bool, lm *Matrix) *Shader {
	if img == nil || img.ptr == nil {
		return nil
	}
	var nearestFlag C.int
	if nearest {
		nearestFlag = 1
	}
	shader := C.goskia_image_shader(img.ptr, C.int(tileX), C.int(tileY), nearestFlag, matrixArg(lm))
	if shader == nil {
		return nil
	}
	return &Shader{ptr: shader}
}

// ScalePixelsPremul resizes premultiplied RGBA8888 pixels with Skia's own
// sampler — bilinear with nearest-mip, the kernel Chromium paints CSS images
// with at its default filter quality. Both slices are premultiplied
// image.RGBA-style rows at the given strides. Returns false when either
// buffer does not hold its stated geometry.
func ScalePixelsPremul(src []byte, sw, sh, srcRowBytes int, dst []byte, dw, dh, dstRowBytes int) bool {
	if !validRGBA(src, sw, sh, srcRowBytes) || !validRGBA(dst, dw, dh, dstRowBytes) {
		return false
	}
	return C.goskia_image_scale_pixels(unsafe.Pointer(&src[0]),
		C.int(sw), C.int(sh), C.int(srcRowBytes),
		unsafe.Pointer(&dst[0]),
		C.int(dw), C.int(dh), C.int(dstRowBytes), 1) != 0
}

// DrawImageRectPremul maps srcRect of src onto dstRect of dst, sampling
// bilinearly and clipping to dst — the raster op Chromium paints an <img>
// with, fractional rects and all. Both buffers are premultiplied
// image.RGBA-style rows. The destination is composited over, not cleared.
func DrawImageRectPremul(src []byte, sw, sh, srcRowBytes int,
	dst []byte, dw, dh, dstRowBytes int,
	sx0, sy0, sx1, sy1, dx0, dy0, dx1, dy1 float64) bool {
	if !validRGBA(src, sw, sh, srcRowBytes) || !validRGBA(dst, dw, dh, dstRowBytes) {
		return false
	}
	return C.goskia_image_draw_rect_rgba(unsafe.Pointer(&src[0]),
		C.int(sw), C.int(sh), C.int(srcRowBytes),
		unsafe.Pointer(&dst[0]),
		C.int(dw), C.int(dh), C.int(dstRowBytes),
		C.float(sx0), C.float(sy0), C.float(sx1), C.float(sy1),
		C.float(dx0), C.float(dy0), C.float(dx1), C.float(dy1), 1) != 0
}

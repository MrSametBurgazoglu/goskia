package goskia

/*
#cgo CXXFLAGS: -std=c++20 -fno-rtti -I${SRCDIR}/deps
#cgo LDFLAGS: -L${SRCDIR}/deps/linux_amd64 -lskia -lfreetype -lfontconfig -lstdc++ -lm
#include "goskia.h"
*/
import "C"

import (
	"image"
	"image/png"
	"os"
	"unsafe"
)

// Surface is a CPU-backed Skia drawing target.
type Surface struct {
	ptr    *C.goskia_surface
	width  int
	height int
	canvas *Canvas // lazily initialized; tied to surface lifetime
	// gl is the context a GPU-backed surface lives in, nil for a raster one.
	// Held so a readback can flush the queue first; see flushGPU.
	gl *GLContext
}

// NewRasterSurface creates a CPU-backed N32-premul surface width x height.
func NewRasterSurface(width, height int) *Surface {
	s := C.goskia_surface_new_raster(C.int(width), C.int(height))
	if s == nil {
		return nil
	}
	return &Surface{ptr: s, width: width, height: height}
}

// ColorSpace is how a surface is tagged. Untagged is the historical
// behaviour: bytes in, the same bytes out, nothing converts. A tagged
// surface converts what is drawn into it — every paint colour and image
// this binding makes declares sRGB — and ReadPixelsRGBAPremulIn converts
// back out into a space of the reader's choosing.
type ColorSpace int

const (
	ColorSpaceUntagged  ColorSpace = 0
	ColorSpaceSRGB      ColorSpace = 1
	ColorSpaceDisplayP3 ColorSpace = 2
)

// NewRasterSurfaceTagged is NewRasterSurface with a colour space.
func NewRasterSurfaceTagged(width, height int, space ColorSpace) *Surface {
	s := C.goskia_surface_new_raster_tagged(C.int(width), C.int(height), C.int(space))
	if s == nil {
		return nil
	}
	return &Surface{ptr: s, width: width, height: height}
}

// ColorSpace answers the surface's tag.
func (s *Surface) ColorSpace() ColorSpace {
	if s == nil || s.ptr == nil {
		return ColorSpaceUntagged
	}
	return ColorSpace(C.goskia_surface_color_space(s.ptr))
}

// ReadPixelsRGBAPremulIn reads the whole surface back as premultiplied RGBA
// converted into space (Untagged = the surface's own bytes).
func (s *Surface) ReadPixelsRGBAPremulIn(dst []byte, rowBytes int, space ColorSpace) bool {
	if s == nil || s.ptr == nil || len(dst) < rowBytes*s.height {
		return false
	}
	s.Flush()
	return C.goskia_surface_read_pixels_rgba_premul_in(s.ptr, unsafe.Pointer(&dst[0]), C.int(rowBytes), C.int(space)) != 0
}

// Width returns the surface width in pixels.
func (s *Surface) Width() int { return s.width }

// Height returns the surface height in pixels.
func (s *Surface) Height() int { return s.height }

// Canvas returns the surface's drawing context. Non-owning: the Canvas dies
// with the Surface. Cached: repeated calls return the same Canvas.
func (s *Surface) Canvas() *Canvas {
	if s == nil || s.ptr == nil {
		return nil
	}
	if s.canvas != nil {
		return s.canvas
	}
	c := C.goskia_surface_get_canvas(s.ptr)
	if c == nil {
		return nil
	}
	s.canvas = &Canvas{ptr: c, surface: s}
	return s.canvas
}

// ReadPixels copies the whole surface into a new width*height*4 byte slice
// (N32 premul). Returns nil on failure.
func (s *Surface) ReadPixels() []byte {
	if s == nil || s.ptr == nil {
		return nil
	}
	buf := make([]byte, s.width*s.height*4)
	rowBytes := s.width * 4
	ok := C.goskia_surface_read_pixels(s.ptr, unsafe.Pointer(&buf[0]), C.int(rowBytes))
	if ok == 0 {
		return nil
	}
	return buf
}

// ReadPixelsInto copies the whole surface into dst (N32 premul, width*height*4
// bytes) without allocating. Reports success. The allocating ReadPixels stays
// for callers that want a fresh slice; a per-frame reader reuses one buffer
// through this instead.
func (s *Surface) ReadPixelsInto(dst []byte, rowBytes int) bool {
	if s == nil || s.ptr == nil || len(dst) < s.width*s.height*4 || rowBytes < s.width*4 {
		return false
	}
	return C.goskia_surface_read_pixels(s.ptr, unsafe.Pointer(&dst[0]), C.int(rowBytes)) != 0
}

// ReadPixelsRGBAPremulInto copies the surface into dst as premultiplied RGBA —
// the layout Go's image.RGBA uses, in both senses: RGBA byte order and
// premultiplied alpha.
//
// It is the read a caller filling an image.RGBA wants. ReadPixelsRGBAInto gives
// *straight* colours, and reading those into an image.RGBA is a silent error:
// every translucent pixel comes out the wrong colour, and only where alpha is
// neither 0 nor 255 — which is why it survives a test suite of opaque fills.
func (s *Surface) ReadPixelsRGBAPremulInto(dst []byte, rowBytes int) bool {
	if s == nil || s.ptr == nil || len(dst) < s.width*s.height*4 || rowBytes < s.width*4 {
		return false
	}
	return C.goskia_surface_read_pixels_rgba_premul(s.ptr, unsafe.Pointer(&dst[0]),
		C.int(rowBytes)) != 0
}

// ReadPixelsRectInto copies one rectangle of the surface into dst (N32 premul),
// starting at dst's first byte and laid out at rowBytes per row. Reports
// success; false for a rectangle that is empty or reaches outside the surface.
//
// ReadPixelsInto is this with the whole surface as the rectangle, and it is what
// a per-frame reader was using even when it knew a strip of the window had
// changed — the copy out of Skia is sized by the surface, so a small change cost
// as much as a large one. Passing the rows that changed makes it cost what it
// should.
//
// rowBytes is the destination's stride, not the rectangle's width, so a caller
// reading rows [y0, y1) into the middle of a full-width buffer passes
// dst[y0*stride:] and the same stride it always uses.
func (s *Surface) ReadPixelsRectInto(dst []byte, rowBytes, srcX, srcY, width, height int) bool {
	if s == nil || s.ptr == nil || width <= 0 || height <= 0 {
		return false
	}
	if rowBytes < width*4 || len(dst) < (height-1)*rowBytes+width*4 {
		return false
	}
	return C.goskia_surface_read_pixels_rect(s.ptr, unsafe.Pointer(&dst[0]), C.int(rowBytes),
		C.int(srcX), C.int(srcY), C.int(width), C.int(height)) != 0
}

// ReadPixelsRGBAInto copies the whole surface into dst as straight
// (non-premultiplied) RGBA — the layout image.RGBA uses — rather than the
// surface's own N32 premultiplied BGRA. Same buffer requirements as
// ReadPixelsInto; reports success.
//
// Skia does the swizzle and the unpremultiply during the read, which is why
// this exists: a caller doing it afterwards pays a second pass over the whole
// window and needs a staging buffer to do it in.
func (s *Surface) ReadPixelsRGBAInto(dst []byte, rowBytes int) bool {
	if s == nil || s.ptr == nil || len(dst) < s.width*s.height*4 || rowBytes < s.width*4 {
		return false
	}
	return C.goskia_surface_read_pixels_rgba(s.ptr, unsafe.Pointer(&dst[0]), C.int(rowBytes)) != 0
}

// Delete releases the surface. Idempotent.
func (s *Surface) Delete() {
	if s == nil || s.ptr == nil {
		return
	}
	C.goskia_surface_delete(s.ptr)
	s.ptr = nil
	s.canvas = nil
}

// SavePNG reads the surface pixels and writes them to path as an 8-bit RGBA PNG.
// The surface stores N32 premul which reads back as BGRA-8888 on little-endian;
// the B and R channels are swapped to produce a correct RGBA image.
func (s *Surface) SavePNG(path string) error {
	if s == nil || s.ptr == nil {
		return os.ErrInvalid
	}
	pixels := s.ReadPixels()
	if pixels == nil {
		return os.ErrInvalid
	}
	img := image.NewRGBA(image.Rect(0, 0, s.width, s.height))
	for i := 0; i+3 < len(pixels); i += 4 {
		b, g, r, a := pixels[i], pixels[i+1], pixels[i+2], pixels[i+3]
		rgba := img.Pix[i : i+4]
		rgba[0], rgba[1], rgba[2], rgba[3] = r, g, b, a
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// WriteRGBAPremul uploads premultiplied RGBA into the surface — the other
// direction of ReadPixelsRGBAPremulInto, and premultiplied for the same reason:
// that is what a Go image.RGBA holds, and uploading it as straight alpha makes
// every translucent pixel too bright.
//
// It is what lets a GPU-backed canvas stay interchangeable with the CPU one per
// operation: the image is the source of truth between draws, so the GPU path
// uploads it, draws one shape, and reads it back.
func (s *Surface) WriteRGBAPremul(src []byte, srcRowBytes int) bool {
	if s == nil || s.ptr == nil || len(src) == 0 {
		return false
	}
	return C.goskia_surface_write_rgba_premul(s.ptr,
		unsafe.Pointer(&src[0]), C.int(srcRowBytes)) != 0
}

// Snapshot is the surface's current pixels as an Image that can be drawn onto
// another canvas. Nothing is copied until the surface is drawn into again
// (copy-on-write); on a GPU surface the image is a texture in the same
// context, so drawing it into a GPU frame reads nothing back. The caller
// deletes it. nil on failure.
func (s *Surface) Snapshot() *Image {
	if s == nil || s.ptr == nil {
		return nil
	}
	ptr := C.goskia_surface_snapshot(s.ptr)
	if ptr == nil {
		return nil
	}
	return &Image{ptr: ptr, width: s.width, height: s.height}
}

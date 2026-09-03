//go:build gl

package goskia

// #include "goskia.h"
import "C"

import "errors"

// DMABuf is a GL surface's pixels as a compositor imports them: a descriptor
// to the buffer, its layout, and the DRM format code. The descriptor is the
// caller's to close.
type DMABuf struct {
	FD       int
	Stride   int
	Offset   int
	Width    int
	Height   int
	Fourcc   uint32
	Modifier uint64
}

// ImageFromTexture borrows a GL texture the caller owns (RGBA8, 2D,
// bottom-left origin) as an image drawable into any surface of this
// context. The texture must outlive the image.
func (c *GLContext) ImageFromTexture(texture uint32, width, height int) *Image {
	if c == nil || c.ptr == nil || texture == 0 {
		return nil
	}
	p := C.goskia_image_from_gl_texture(c.ptr, C.uint(texture), C.int(width), C.int(height))
	if p == nil {
		return nil
	}
	return &Image{ptr: p, width: width, height: height}
}

// IsGPU reports a surface that lives on a GL context.
func (s *Surface) IsGPU() bool { return s != nil && s.gl != nil }

// ExportDMABuf hands out the surface's texture as a DMA-BUF. Only a GL
// surface can; a raster one answers an error. The queue is flushed first, so
// the buffer holds the last frame drawn.
func (s *Surface) ExportDMABuf() (DMABuf, error) {
	if s == nil || s.ptr == nil || s.gl == nil || s.gl.ptr == nil {
		return DMABuf{}, errors.New("goskia: not a GL surface")
	}
	var out C.goskia_dmabuf
	if C.goskia_surface_export_dmabuf(s.gl.ptr, s.ptr, &out) == 0 {
		return DMABuf{}, errors.New("goskia: " + lastGLError())
	}
	return DMABuf{
		FD: int(out.fd), Stride: int(out.stride), Offset: int(out.offset),
		Width: int(out.width), Height: int(out.height),
		Fourcc: uint32(out.fourcc), Modifier: uint64(out.modifier),
	}, nil
}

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

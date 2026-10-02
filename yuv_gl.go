package goskia

// #include "goskia.h"
import "C"

import "unsafe"

// YUVColorSpace names the matrix and range a video's planes are coded in.
// The values mirror Skia's SkYUVColorSpace, which is what the binding hands
// through.
type YUVColorSpace int

const (
	// YUV601Full is BT.601 over the full 0–255 range — JPEG's coding.
	YUV601Full YUVColorSpace = iota
	// YUV601Limited is BT.601 over the studio range (16–235), standard
	// definition video's coding.
	YUV601Limited
	// YUV709Full is BT.709 over the full range.
	YUV709Full
	// YUV709Limited is BT.709 over the studio range — high definition
	// video's usual coding.
	YUV709Limited
	// YUV2020Full is BT.2020 (8-bit, non-constant luminance) over the full
	// range.
	YUV2020Full
	// YUV2020Limited is BT.2020 over the studio range.
	YUV2020Limited
)

// ImageFromYUVPlanes uploads a decoded video frame's planes as the decoder
// laid them out and answers an image that converts them to RGB when sampled,
// on the GPU. nv12 says the chroma is one interleaved UV plane (u, with v
// unused); otherwise u and v are separate planes. Chroma is at half
// resolution in both directions, rounded up. The planes are copied: the
// slices are the caller's again when this returns.
//
// The context must be current on this thread (Acquire). nil for an empty or
// short plane, or when Skia refuses.
func (c *GLContext) ImageFromYUVPlanes(width, height int, nv12 bool, space YUVColorSpace,
	y []byte, yStride int, u []byte, uStride int, v []byte, vStride int) *Image {
	if c == nil || c.ptr == nil || width <= 0 || height <= 0 {
		return nil
	}
	chromaW, chromaH := (width+1)/2, (height+1)/2
	if !planeFits(y, width, height, yStride) {
		return nil
	}
	if nv12 {
		if !planeFits(u, chromaW*2, chromaH, uStride) {
			return nil
		}
	} else if !planeFits(u, chromaW, chromaH, uStride) || !planeFits(v, chromaW, chromaH, vStride) {
		return nil
	}
	var vp unsafe.Pointer
	if !nv12 {
		vp = unsafe.Pointer(&v[0])
	}
	flag := C.int(0)
	if nv12 {
		flag = 1
	}
	p := C.goskia_image_from_yuv_planes(c.ptr, C.int(width), C.int(height), flag, C.int(space),
		unsafe.Pointer(&y[0]), C.int(yStride), unsafe.Pointer(&u[0]), C.int(uStride), vp, C.int(vStride))
	if p == nil {
		return nil
	}
	return &Image{ptr: p, width: width, height: height}
}

// planeFits says the slice holds rows of rowBytes at the stride.
func planeFits(plane []byte, rowBytes, rows, stride int) bool {
	if rowBytes <= 0 || rows <= 0 || stride < rowBytes {
		return false
	}
	return len(plane) >= (rows-1)*stride+rowBytes
}

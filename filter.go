package goskia

/*
#include "goskia.h"
*/
import "C"

// Image filters and blend modes: the primitives behind CSS `filter`,
// `backdrop-filter`, `mix-blend-mode` and `text-shadow`.
//
// A filter is a chain. Each constructor takes the filter it reads from, or nil
// to read the layer itself, and returns one that can be fed to the next. That
// is the order a CSS filter list composes in: `filter: blur(4px) grayscale(1)`
// blurs first and greys the blurred result, so the blur is the *innermost*
// input and grayscale is the outermost.
//
// Only two primitives are needed for the whole of CSS's filter list. Blur and
// drop-shadow have their own; the other eight functions — brightness, contrast,
// grayscale, saturate, sepia, invert, opacity and hue-rotate — are each defined
// by Filter Effects §8 as a particular 4x5 colour matrix, so they all go
// through ColorMatrixFilter with different numbers.

// ImageFilter is a node in a filter chain. Call Delete when done; deleting a
// filter that has been given to a paint is safe once the paint is finished with,
// because Skia holds its own reference.
type ImageFilter struct{ ptr *C.goskia_image_filter }

// BlurFilter is a Gaussian blur by the given standard deviations.
//
// Which of CSS's two blur conventions a caller has in hand is the thing to get
// right: `filter: blur(Npx)` gives the standard deviation directly, while a
// `drop-shadow`'s or a `box-shadow`'s blur radius is *twice* it. Measured
// against Chromium rather than read off the spec — the pixels agree exactly at
// blur(4px) and blur(8px) with the sigma passed straight through.
func BlurFilter(sigmaX, sigmaY float32, input *ImageFilter) *ImageFilter {
	f := C.goskia_image_filter_blur(C.float(sigmaX), C.float(sigmaY), inputPtr(input))
	if f == nil {
		return nil
	}
	return &ImageFilter{ptr: f}
}

// ColorMatrixFilter applies a 4x5 colour matrix, row-major: four rows of
// [r g b a offset], with the offset in the 0..1 range rather than 0..255.
func ColorMatrixFilter(matrix [20]float32, input *ImageFilter) *ImageFilter {
	values := [20]C.float{}
	for i, v := range matrix {
		values[i] = C.float(v)
	}
	f := C.goskia_image_filter_color_matrix(&values[0], inputPtr(input))
	if f == nil {
		return nil
	}
	return &ImageFilter{ptr: f}
}

// LumaFilter turns colour into coverage: transparent black whose alpha is the
// input's alpha times its luminance (Rec. 709 weights, sRGB values as they
// are). Composited destination-in, it is an SVG luminance mask.
func LumaFilter(input *ImageFilter) *ImageFilter {
	f := C.goskia_image_filter_luma(inputPtr(input))
	if f == nil {
		return nil
	}
	return &ImageFilter{ptr: f}
}

// DropShadowFilter draws the source and a blurred, offset, tinted copy behind
// it. The colour is 0xAARRGGBB, as everywhere else here.
func DropShadowFilter(dx, dy, sigmaX, sigmaY float32, argb uint32, input *ImageFilter) *ImageFilter {
	f := C.goskia_image_filter_drop_shadow(C.float(dx), C.float(dy),
		C.float(sigmaX), C.float(sigmaY), C.uint32_t(argb), inputPtr(input))
	if f == nil {
		return nil
	}
	return &ImageFilter{ptr: f}
}

// DropShadowOnlyFilter is the shadow without the source drawn over it, which
// is what a *list* of shadows needs: `text-shadow` puts every one of them
// behind the glyphs, so each is drawn with this and the glyphs go on top once.
// Using the full drop shadow for each would stack a copy of the text under
// every shadow.
func DropShadowOnlyFilter(dx, dy, sigmaX, sigmaY float32, argb uint32, input *ImageFilter) *ImageFilter {
	f := C.goskia_image_filter_drop_shadow_only(C.float(dx), C.float(dy),
		C.float(sigmaX), C.float(sigmaY), C.uint32_t(argb), inputPtr(input))
	if f == nil {
		return nil
	}
	return &ImageFilter{ptr: f}
}

func inputPtr(f *ImageFilter) *C.goskia_image_filter {
	if f == nil {
		return nil
	}
	return f.ptr
}

// Delete releases the filter. Idempotent.
func (f *ImageFilter) Delete() {
	if f == nil || f.ptr == nil {
		return
	}
	C.goskia_image_filter_delete(f.ptr)
	f.ptr = nil
}

// SetImageFilter gives the paint a filter. On a paint passed to SaveLayerPaint
// it filters the whole layer; on an ordinary draw it filters that draw alone.
// A nil filter clears it, which a shared paint must do between primitives.
func (p *Paint) SetImageFilter(f *ImageFilter) {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_paint_set_image_filter(p.ptr, inputPtr(f))
}

// BlendMode is SkBlendMode. The values are Skia's own enum, and the names below
// are the ones CSS exposes through `mix-blend-mode` and `background-blend-mode`
// so that no caller has to write a bare number.
type BlendMode int

const (
	BlendClear BlendMode = iota
	BlendSrc
	BlendDst
	BlendSrcOver // the default: normal
	BlendDstOver
	BlendSrcIn
	BlendDstIn
	BlendSrcOut
	BlendDstOut
	BlendSrcATop
	BlendDstATop
	BlendXor
	BlendPlus
	BlendModulate
	BlendScreen
	BlendOverlay
	BlendDarken
	BlendLighten
	BlendColorDodge
	BlendColorBurn
	BlendHardLight
	BlendSoftLight
	BlendDifference
	BlendExclusion
	BlendMultiply
	BlendHue
	BlendSaturation
	BlendColor
	BlendLuminosity
)

// SetBlendMode sets how the paint composites against what is already there.
func (p *Paint) SetBlendMode(mode BlendMode) {
	if p == nil || p.ptr == nil {
		return
	}
	C.goskia_paint_set_blend_mode(p.ptr, C.int(mode))
}

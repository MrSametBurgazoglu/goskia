package goskia

/*
#include <stdlib.h>
#include "goskia.h"
*/
import "C"

import (
	"runtime"
	"unsafe"
)

// The filter graph: SVG's filter primitives as SkImageFilter nodes.
//
// A <filter> is a graph, not a chain — feComposite and feBlend take two
// inputs, feMerge any number, and a named result may feed several later
// primitives — so every constructor here takes its inputs explicitly. A nil
// input reads the layer the filter is applied to, which is SVG's
// SourceGraphic. A node may be the input of any number of others; Skia holds
// its own references, so each Go node is deleted once, when the graph has
// been handed to a paint.

func wrapFilter(f *C.goskia_image_filter) *ImageFilter {
	if f == nil {
		return nil
	}
	return &ImageFilter{ptr: f}
}

// OffsetFilter moves its input by (dx, dy).
func OffsetFilter(dx, dy float32, input *ImageFilter) *ImageFilter {
	return wrapFilter(C.goskia_image_filter_offset(C.float(dx), C.float(dy), inputPtr(input)))
}

// CropFilter clips its input to a rectangle, transparent outside: a filter
// primitive's subregion, or the filter region itself.
func CropFilter(l, t, r, b float32, input *ImageFilter) *ImageFilter {
	return wrapFilter(C.goskia_image_filter_crop(C.float(l), C.float(t), C.float(r), C.float(b), inputPtr(input)))
}

// CropFilterMirrored clips its input to a rectangle and repeats it outside as
// its mirror image, which is what a backdrop blur samples past the box's edge.
func CropFilterMirrored(l, t, r, b float32, input *ImageFilter) *ImageFilter {
	// SkTileMode: clamp, repeat, mirror, decal.
	const mirror = 2
	return wrapFilter(C.goskia_image_filter_crop_tiled(C.float(l), C.float(t), C.float(r), C.float(b), C.int(mirror), inputPtr(input)))
}

// BlendFilter composites foreground over background with a blend mode:
// feBlend, and feComposite's Porter-Duff operators.
func BlendFilter(mode BlendMode, background, foreground *ImageFilter) *ImageFilter {
	return wrapFilter(C.goskia_image_filter_blend(C.int(mode), inputPtr(background), inputPtr(foreground)))
}

// ArithmeticFilter is feComposite's arithmetic operator,
// k1·fg·bg + k2·fg + k3·bg + k4, clamped to valid premultiplied colour.
func ArithmeticFilter(k1, k2, k3, k4 float32, background, foreground *ImageFilter) *ImageFilter {
	return wrapFilter(C.goskia_image_filter_arithmetic(C.float(k1), C.float(k2), C.float(k3), C.float(k4),
		inputPtr(background), inputPtr(foreground)))
}

// MergeFilter draws its inputs source-over, first at the bottom: feMerge. A
// nil entry is the layer itself.
func MergeFilter(inputs []*ImageFilter) *ImageFilter {
	if len(inputs) == 0 {
		return nil
	}
	ptrs := C.malloc(C.size_t(len(inputs)) * C.size_t(unsafe.Sizeof(uintptr(0))))
	defer C.free(ptrs)
	list := unsafe.Slice((**C.goskia_image_filter)(ptrs), len(inputs))
	for i, f := range inputs {
		list[i] = inputPtr(f)
	}
	return wrapFilter(C.goskia_image_filter_merge((**C.goskia_image_filter)(ptrs), C.int(len(inputs))))
}

// FloodFilter is a solid colour (0xAARRGGBB) everywhere: feFlood, cropped
// to its subregion by the caller.
func FloodFilter(argb uint32) *ImageFilter {
	return wrapFilter(C.goskia_image_filter_flood(C.uint32_t(argb)))
}

// NoiseFilter is feTurbulence: the specification's Perlin noise, as
// turbulence or as fractal noise, with the base frequency in the units local
// maps from (an affine [a b c d e f], nil for the canvas's own).
func NoiseFilter(turbulence bool, baseX, baseY float32, octaves int, seed float32, local *[6]float32) *ImageFilter {
	var flag C.int
	if turbulence {
		flag = 1
	}
	var m *C.float
	var values [6]C.float
	if local != nil {
		for i, v := range local {
			values[i] = C.float(v)
		}
		m = &values[0]
	}
	return wrapFilter(C.goskia_image_filter_noise(flag, C.float(baseX), C.float(baseY), C.int(octaves), C.float(seed), m))
}

// ColorChannel names a channel for DisplacementFilter: R, G, B or A.
type ColorChannel int

const (
	ChannelR ColorChannel = iota
	ChannelG
	ChannelB
	ChannelA
)

// DisplacementFilter is feDisplacementMap: color sampled at each pixel
// moved by scale times the displacement map's channels, centred on one half.
func DisplacementFilter(x, y ColorChannel, scale float32, displacement, color *ImageFilter) *ImageFilter {
	return wrapFilter(C.goskia_image_filter_displacement(C.int(x), C.int(y), C.float(scale),
		inputPtr(displacement), inputPtr(color)))
}

// MorphologyFilter is feMorphology: dilate (the maximum over a window of
// radius rx, ry) or erode (the minimum).
func MorphologyFilter(dilate bool, rx, ry float32, input *ImageFilter) *ImageFilter {
	var flag C.int
	if dilate {
		flag = 1
	}
	return wrapFilter(C.goskia_image_filter_morphology(flag, C.float(rx), C.float(ry), inputPtr(input)))
}

// TileFilter is feTile: the src rectangle of its input repeated across dst.
func TileFilter(src, dst [4]float32, input *ImageFilter) *ImageFilter {
	s := [4]C.float{C.float(src[0]), C.float(src[1]), C.float(src[2]), C.float(src[3])}
	d := [4]C.float{C.float(dst[0]), C.float(dst[1]), C.float(dst[2]), C.float(dst[3])}
	return wrapFilter(C.goskia_image_filter_tile(&s[0], &d[0], inputPtr(input)))
}

// ImageSourceFilter is feImage: the whole image drawn into dst, linearly
// sampled.
func ImageSourceFilter(img *Image, dst [4]float32) *ImageFilter {
	if img == nil || img.ptr == nil {
		return nil
	}
	d := [4]C.float{C.float(dst[0]), C.float(dst[1]), C.float(dst[2]), C.float(dst[3])}
	f := wrapFilter(C.goskia_image_filter_image(img.ptr, &d[0]))
	runtime.KeepAlive(img)
	return f
}

// TableFilter is feComponentTransfer: each channel of the unpremultiplied
// colour looked up in its own 256-entry table.
func TableFilter(a, r, g, b *[256]uint8, input *ImageFilter) *ImageFilter {
	return wrapFilter(C.goskia_image_filter_table((*C.uint8_t)(&a[0]), (*C.uint8_t)(&r[0]),
		(*C.uint8_t)(&g[0]), (*C.uint8_t)(&b[0]), inputPtr(input)))
}

// GammaFilter re-encodes its input's colour between sRGB and linear light:
// color-interpolation-filters="linearRGB".
func GammaFilter(toLinear bool, input *ImageFilter) *ImageFilter {
	var flag C.int
	if toLinear {
		flag = 1
	}
	return wrapFilter(C.goskia_image_filter_gamma(flag, inputPtr(input)))
}

// LightKind is a lighting primitive's light source.
type LightKind int

const (
	LightDistant LightKind = iota
	LightPoint
	LightSpot
)

// Light describes it. Position is a point or spot light's location, or a
// distant light's direction; Target, Exponent and ConeDegrees are a spot
// light's.
type Light struct {
	Kind        LightKind
	Position    [3]float32
	Target      [3]float32
	Exponent    float32
	ConeDegrees float32
}

// LightingFilter is feDiffuseLighting (specular false, k the diffuse
// constant) or feSpecularLighting (k the specular constant, shininess its
// exponent), lighting the alpha surface of its input.
func LightingFilter(specular bool, light Light, argb uint32, surfaceScale, k, shininess float32,
	input *ImageFilter) *ImageFilter {
	var flag C.int
	if specular {
		flag = 1
	}
	p := [8]C.float{C.float(light.Position[0]), C.float(light.Position[1]), C.float(light.Position[2]),
		C.float(light.Target[0]), C.float(light.Target[1]), C.float(light.Target[2]),
		C.float(light.Exponent), C.float(light.ConeDegrees)}
	return wrapFilter(C.goskia_image_filter_lighting(flag, C.int(light.Kind), &p[0], C.uint32_t(argb),
		C.float(surfaceScale), C.float(k), C.float(shininess), inputPtr(input)))
}

// EmptyFilter produces nothing: transparent black.
func EmptyFilter() *ImageFilter {
	return wrapFilter(C.goskia_image_filter_empty())
}

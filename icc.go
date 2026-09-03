package goskia

/*
#include <stdlib.h>
#include "goskia.h"
*/
import "C"

import "unsafe"

// ICCResult is what ICCToSRGB did with the pixels.
type ICCResult int

const (
	// ICCUnparseable: the bytes are not a profile skcms can read; the pixels
	// are untouched.
	ICCUnparseable ICCResult = -1
	// ICCAlreadySRGB: the profile is sRGB (or indistinguishable from it);
	// the pixels are untouched.
	ICCAlreadySRGB ICCResult = 0
	// ICCConverted: the pixels were rewritten in sRGB.
	ICCConverted ICCResult = 1
)

// ICCToSRGB converts straight-alpha RGBA_8888 pixels, encoded in the colour
// space the ICC profile describes, into sRGB. Both matrix/TRC and LUT (A2B)
// profiles are accepted, which is what skcms parses. The conversion is written
// into dst, which must be as long as src; src and dst may not overlap.
func ICCToSRGB(icc, src, dst []byte) ICCResult {
	if len(icc) == 0 || len(src) == 0 || len(src)%4 != 0 || len(dst) < len(src) {
		return ICCUnparseable
	}
	return ICCResult(C.goskia_icc_to_srgb(unsafe.Pointer(&icc[0]), C.int(len(icc)),
		unsafe.Pointer(&src[0]), unsafe.Pointer(&dst[0]), C.int(len(src)/4)))
}

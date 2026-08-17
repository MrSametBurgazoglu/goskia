package goskia

import "testing"

// A blurred paint softens the geometry it draws, which is the whole point: a
// drop shadow becomes a rounded rect drawn through one, rather than a coverage
// mask the caller built pixel by pixel.
//
// The assertion is the gradient of coverage across the shape's edge — inside
// stays solid, the edge itself is partial, and the fuzz reaches outside the
// geometry altogether, which an unblurred fill never does.
func TestBlurSoftensEdges(t *testing.T) {
	t.Parallel()
	const size = 64
	box := float32(16) // a 32x32 square centred in the surface

	pixels := paintedSurface(t, size, size, func(canvas *Canvas, paint *Paint) {
		paint.SetColor(0xFFFFFFFF)
		paint.SetAntiAlias(true)
		paint.SetBlur(4, BlurNormal)
		canvas.DrawRect(box, box, size-box, size-box, paint)
	})

	centre := pixelBGRA(pixels, size, size/2, size/2)
	if centre.r < 250 {
		t.Errorf("centre of a blurred box: got %+v, want still solid", centre)
	}
	// The edge of the geometry sits mid-ramp.
	edge := pixelBGRA(pixels, size, size/2, int(box))
	if edge.r < 40 || edge.r > 215 {
		t.Errorf("edge of a blurred box: got %+v, want partial coverage", edge)
	}
	// And the blur reaches beyond the rect, which is what makes it a shadow.
	outside := pixelBGRA(pixels, size, size/2, int(box)-4)
	if outside.r == 0 {
		t.Error("blur did not reach outside the geometry")
	}
	if outside.r >= edge.r {
		t.Errorf("coverage should fall off outwards: edge %+v, outside %+v", edge, outside)
	}
}

// A sigma of zero or less clears the filter. The engine shares one Paint across
// every primitive of a frame, so without this a single shadow would smear the
// rest of the page.
func TestSetBlurZeroClearsTheFilter(t *testing.T) {
	t.Parallel()
	const size = 32

	pixels := paintedSurface(t, size, size, func(canvas *Canvas, paint *Paint) {
		paint.SetColor(0xFFFFFFFF)
		paint.SetAntiAlias(false)
		paint.SetBlur(4, BlurNormal)
		paint.SetBlur(0, BlurNormal)
		canvas.DrawRect(8, 8, 24, 24, paint)
	})

	// A hard edge: the pixel inside the rect is solid and the one outside is
	// untouched, with no ramp between them.
	if got := pixelBGRA(pixels, size, 16, 8); got.r != 255 {
		t.Errorf("inside a cleared-blur rect: got %+v, want solid", got)
	}
	if got := pixelBGRA(pixels, size, 16, 7); got.r != 0 {
		t.Errorf("outside a cleared-blur rect: got %+v, want untouched", got)
	}
}

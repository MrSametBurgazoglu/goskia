package goskia

import "testing"

// The state and image API, probed the way the drawing API is proven: render,
// read back, assert bytes. Every test uses AA-off geometry away from edges so
// a probe is a whole pixel, never a coverage blend.

// pixelAt reads the BGRA bytes of one pixel out of a readback.
func pixelAt(pixels []byte, w, x, y int) (b, g, r, a byte) {
	i := (y*w + x) * 4
	return pixels[i], pixels[i+1], pixels[i+2], pixels[i+3]
}

func solidPaint(t *testing.T, argb uint32) *Paint {
	t.Helper()
	p := NewPaint()
	if p == nil {
		t.Fatal("NewPaint returned nil")
	}
	p.SetColor(argb)
	p.SetAntiAlias(false)
	return p
}

// Translate must offset a draw; Restore must undo it.
func TestTranslateAndRestore(t *testing.T) {
	t.Parallel()
	const w, h = 40, 40
	s := NewRasterSurface(w, h)
	defer s.Delete()
	c := s.Canvas()
	red := solidPaint(t, 0xFFFF0000)
	defer red.Delete()

	depth := c.Save()
	c.Translate(10, 10)
	c.DrawRect(0, 0, 5, 5, red) // lands at 10..15
	c.RestoreToCount(depth)
	c.DrawRect(20, 20, 25, 25, red) // must NOT be offset

	pixels := s.ReadPixels()
	if _, _, r, _ := pixelAt(pixels, w, 12, 12); r != 0xFF {
		t.Error("translated draw did not land at the offset position")
	}
	if _, _, r, _ := pixelAt(pixels, w, 2, 2); r != 0 {
		t.Error("translated draw also landed at the untranslated position")
	}
	if _, _, r, _ := pixelAt(pixels, w, 22, 22); r != 0xFF {
		t.Error("a draw after RestoreToCount was still offset")
	}
}

// ClipRect must confine a draw; Restore must lift the clip.
func TestClipRect(t *testing.T) {
	t.Parallel()
	const w, h = 40, 40
	s := NewRasterSurface(w, h)
	defer s.Delete()
	c := s.Canvas()
	red := solidPaint(t, 0xFFFF0000)
	defer red.Delete()

	c.Save()
	c.ClipRect(0, 0, 10, 10)
	c.DrawRect(0, 0, 40, 40, red)
	c.Restore()

	pixels := s.ReadPixels()
	if _, _, r, _ := pixelAt(pixels, w, 5, 5); r != 0xFF {
		t.Error("a draw inside the clip did not land")
	}
	if _, _, r, _ := pixelAt(pixels, w, 20, 20); r != 0 {
		t.Error("a draw escaped the clip")
	}
}

// SaveLayerAlpha composites the whole layer at one alpha: two overlapping
// opaque draws inside must come out as one half-faded group, not two fades
// stacked where they overlap.
func TestSaveLayerAlpha(t *testing.T) {
	t.Parallel()
	const w, h = 40, 40
	s := NewRasterSurface(w, h)
	defer s.Delete()
	c := s.Canvas()
	c.Clear(0xFFFFFFFF)
	red := solidPaint(t, 0xFFFF0000)
	defer red.Delete()
	blue := solidPaint(t, 0xFF0000FF)
	defer blue.Delete()

	depth := c.SaveLayerAlpha(0, 0, w, h, 128)
	c.DrawRect(0, 0, 20, 20, red)
	c.DrawRect(10, 10, 30, 30, blue) // overlaps the red
	c.RestoreToCount(depth)

	pixels := s.ReadPixels()
	// In the overlap the layer holds opaque blue; composited at 128 over white
	// it must read as one 50% blue, NOT blue-over-red-each-at-50%.
	bb, _, rr, _ := pixelAt(pixels, w, 15, 15)
	if bb < 0xB0 || rr > 0x90 || rr < 0x60 {
		t.Errorf("overlap pixel is B=%#x R=%#x; want one half-faded blue over white", bb, rr)
	}
}

// Per-corner radii: a rect rounded only at the upper-left must keep its other
// corners square.
func TestDrawRRectCorners(t *testing.T) {
	t.Parallel()
	const w, h = 40, 40
	s := NewRasterSurface(w, h)
	defer s.Delete()
	c := s.Canvas()
	red := solidPaint(t, 0xFFFF0000)
	defer red.Delete()

	c.DrawRRectCorners(0, 0, 40, 40, Radii(16, 0, 0, 0), red)

	pixels := s.ReadPixels()
	if _, _, r, _ := pixelAt(pixels, w, 1, 1); r != 0 {
		t.Error("the rounded corner was filled to its point")
	}
	if _, _, r, _ := pixelAt(pixels, w, 38, 1); r != 0xFF {
		t.Error("a square corner was rounded")
	}
	if _, _, r, _ := pixelAt(pixels, w, 38, 38); r != 0xFF {
		t.Error("a square corner was rounded")
	}
}

// DrawDRRect is the ring between two rounded rects: filled between, empty
// inside the inner rect.
func TestDrawDRRect(t *testing.T) {
	t.Parallel()
	const w, h = 40, 40
	s := NewRasterSurface(w, h)
	defer s.Delete()
	c := s.Canvas()
	red := solidPaint(t, 0xFFFF0000)
	defer red.Delete()

	c.DrawDRRect(0, 0, 40, 40, Radii(0, 0, 0, 0),
		4, 4, 36, 36, Radii(0, 0, 0, 0), red)

	pixels := s.ReadPixels()
	if _, _, r, _ := pixelAt(pixels, w, 2, 20); r != 0xFF {
		t.Error("the ring was not filled")
	}
	if _, _, r, _ := pixelAt(pixels, w, 20, 20); r != 0 {
		t.Error("the inner rect was filled; DRRect must leave it empty")
	}
}

// ClipRRect rounds what a rect clip cannot: a full-surface fill clipped to a
// rounded rect must leave the corner pixel empty.
func TestClipRRect(t *testing.T) {
	t.Parallel()
	const w, h = 40, 40
	s := NewRasterSurface(w, h)
	defer s.Delete()
	c := s.Canvas()
	red := solidPaint(t, 0xFFFF0000)
	defer red.Delete()

	c.Save()
	c.ClipRRect(0, 0, 40, 40, Radii(16, 16, 16, 16))
	c.DrawRect(0, 0, 40, 40, red)
	c.Restore()

	pixels := s.ReadPixels()
	if _, _, r, _ := pixelAt(pixels, w, 1, 1); r != 0 {
		t.Error("the rounded clip did not round the corner")
	}
	if _, _, r, _ := pixelAt(pixels, w, 20, 20); r != 0xFF {
		t.Error("the centre was clipped away")
	}
}

// An unpremul RGBA image blits with its alpha honoured: a half-transparent
// green over white must read as a green tint, and the slice must be free to
// change after upload without changing the image.
func TestDrawImageRGBA(t *testing.T) {
	t.Parallel()
	const w, h = 20, 20
	s := NewRasterSurface(w, h)
	defer s.Delete()
	c := s.Canvas()
	c.Clear(0xFFFFFFFF)

	pix := make([]byte, 4*4*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i+0], pix[i+1], pix[i+2], pix[i+3] = 0x00, 0xFF, 0x00, 0x80
	}
	img := NewImageRGBA(pix, 4, 4, 16)
	if img == nil {
		t.Fatal("NewImageRGBA returned nil")
	}
	defer img.Delete()
	for i := range pix {
		pix[i] = 0 // the constructor copied; this must not matter
	}

	c.DrawImage(img, 8, 8, nil)

	pixels := s.ReadPixels()
	b, g, r, _ := pixelAt(pixels, w, 9, 9)
	if g < 0xF0 || r > 0x90 || b > 0x90 {
		t.Errorf("half-green over white read B=%#x G=%#x R=%#x", b, g, r)
	}
	if _, g, _, _ := pixelAt(pixels, w, 2, 2); g != 0xFF {
		t.Error("pixels outside the blit changed")
	}
}

// The two RGBA constructors read the same bytes as different colours, and the
// premul one is the identity on a buffer that was already composited.
//
// Half-transparent red is {0xCC,0,0,0x80} straight and {0x66,0,0,0x80}
// premultiplied. Over white both must land on the same 0xE5 — which is the
// whole point: uploading premultiplied bytes through the unpremul constructor
// multiplies by alpha twice and lands on 0xB2 instead, the darkening this
// pins down.
func TestDrawImageRGBAPremulVsUnpremul(t *testing.T) {
	t.Parallel()
	const w, h = 20, 20

	over := func(pix []byte, upload func([]byte, int, int, int) *Image) (b, g, r uint8) {
		s := NewRasterSurface(w, h)
		defer s.Delete()
		c := s.Canvas()
		c.Clear(0xFFFFFFFF)
		img := upload(pix, 4, 4, 16)
		if img == nil {
			t.Fatal("upload returned nil")
		}
		defer img.Delete()
		c.DrawImage(img, 8, 8, nil)
		b, g, r, _ = pixelAt(s.ReadPixels(), w, 9, 9)
		return b, g, r
	}

	fill := func(r, g, b, a byte) []byte {
		pix := make([]byte, 4*4*4)
		for i := 0; i < len(pix); i += 4 {
			pix[i], pix[i+1], pix[i+2], pix[i+3] = r, g, b, a
		}
		return pix
	}

	// The near-check is ±1: Skia's own premultiply rounds, so the straight
	// upload of 0xCC need not reproduce 0x66 exactly.
	near := func(got, want uint8) bool { return int(got)-int(want) <= 1 && int(want)-int(got) <= 1 }

	straightB, straightG, straightR := over(fill(0xCC, 0, 0, 0x80), NewImageRGBA)
	premulB, premulG, premulR := over(fill(0x66, 0, 0, 0x80), NewImageRGBAPremul)

	if !near(straightR, 0xE5) || !near(straightG, 0x7F) || !near(straightB, 0x7F) {
		t.Errorf("straight half-red over white read B=%#x G=%#x R=%#x, want ~7F 7F E5",
			straightB, straightG, straightR)
	}
	if !near(premulR, 0xE5) || !near(premulG, 0x7F) || !near(premulB, 0x7F) {
		t.Errorf("premultiplied half-red over white read B=%#x G=%#x R=%#x, want ~7F 7F E5",
			premulB, premulG, premulR)
	}

	// And the mistake this exists to prevent, stated as a fact about the API:
	// premultiplied bytes through the straight constructor come out dark.
	if _, _, wrongR := over(fill(0x66, 0, 0, 0x80), NewImageRGBA); !near(wrongR, 0xB2) {
		t.Errorf("premul bytes through NewImageRGBA read R=%#x, want ~B2 — the "+
			"double multiply the premul constructor avoids", wrongR)
	}
}

// An A8 image draws in the paint's colour — the glyph-mask contract.
func TestDrawImageA8TakesPaintColor(t *testing.T) {
	t.Parallel()
	const w, h = 20, 20
	s := NewRasterSurface(w, h)
	defer s.Delete()
	c := s.Canvas()
	blue := solidPaint(t, 0xFF0000FF)
	defer blue.Delete()

	alpha := make([]byte, 4*4)
	for i := range alpha {
		alpha[i] = 0xFF
	}
	img := NewImageA8(alpha, 4, 4, 4)
	if img == nil {
		t.Fatal("NewImageA8 returned nil")
	}
	defer img.Delete()

	c.DrawImage(img, 8, 8, blue)

	pixels := s.ReadPixels()
	if b, _, r, a := pixelAt(pixels, w, 9, 9); b != 0xFF || r != 0 || a != 0xFF {
		t.Errorf("A8 mask drew B=%#x R=%#x A=%#x; want the paint's opaque blue", b, r, a)
	}
}

// DrawImageRect scales: a 2x2 image onto an 8x8 destination covers all of it.
func TestDrawImageRect(t *testing.T) {
	t.Parallel()
	const w, h = 20, 20
	s := NewRasterSurface(w, h)
	defer s.Delete()
	c := s.Canvas()

	pix := []byte{
		0xFF, 0, 0, 0xFF, 0xFF, 0, 0, 0xFF,
		0xFF, 0, 0, 0xFF, 0xFF, 0, 0, 0xFF,
	}
	img := NewImageRGBA(pix, 2, 2, 8)
	defer img.Delete()

	c.DrawImageRect(img, 0, 0, 2, 2, 4, 4, 12, 12, nil)

	pixels := s.ReadPixels()
	if _, _, r, _ := pixelAt(pixels, w, 11, 11); r != 0xFF {
		t.Error("the scaled blit did not cover its destination")
	}
	if _, _, r, _ := pixelAt(pixels, w, 14, 14); r != 0 {
		t.Error("the scaled blit overran its destination")
	}
}

// Clear ignores the transform but respects nothing else: it must wipe the
// whole clip in one colour.
func TestClear(t *testing.T) {
	t.Parallel()
	const w, h = 10, 10
	s := NewRasterSurface(w, h)
	defer s.Delete()
	c := s.Canvas()
	c.Clear(0xFF00FF00)

	pixels := s.ReadPixels()
	if _, g, _, _ := pixelAt(pixels, w, 5, 5); g != 0xFF {
		t.Error("Clear did not fill the surface")
	}
}

// Concat rotates what is drawn after it.
//
// The check is a corner: a 90-degree rotation about the origin takes a
// rectangle drawn to the right of it and puts it below. Reading the pixel
// where the rectangle *would* have been and the pixel where it should now be
// is the whole assertion, and it fails both ways if the matrix layout is
// transposed — which is the mistake this API invites, since CSS lists a matrix
// column-major and Skia takes it row-major.
func TestConcatRotates(t *testing.T) {
	surface := NewRasterSurface(40, 40)
	defer surface.Delete()
	canvas := surface.Canvas()
	canvas.Clear(0xFFFFFFFF)

	paint := NewPaint()
	defer paint.Delete()
	paint.SetColor(0xFF000000)

	canvas.Save()
	// Rotate 90 degrees and slide back into frame:
	//   x' = -y + 20, y' = x
	// A bare rotation about the origin sends the rectangle to negative x,
	// which is off-canvas and would make this test pass for the wrong reason.
	canvas.Concat([6]float32{0, -1, 20, 1, 0, 0})
	// Drawn at x in [10,20), y in [0,10) — which lands at x in (10,20],
	// y in [10,20) once transformed.
	canvas.DrawRect(10, 0, 20, 10, paint)
	canvas.Restore()

	pixels := surface.ReadPixels()
	at := func(x, y int) uint32 {
		i := (y*40 + x) * 4
		return uint32(pixels[i])<<16 | uint32(pixels[i+1])<<8 | uint32(pixels[i+2])
	}
	if got := at(15, 15); got != 0x000000 {
		t.Errorf("the rotated rectangle is not where it should be: pixel (15,15) is %06x, want black", got)
	}
	if got := at(15, 5); got != 0xFFFFFF {
		t.Errorf("something painted where the *unrotated* rectangle was: pixel (15,5) is %06x, want white", got)
	}
}

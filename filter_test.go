package goskia

import "testing"

// The paint-effect primitives, each checked by the pixels it produces rather
// than by whether the call returned. A wrapper that silently does nothing looks
// identical to one that works until something is drawn through it.

// rgbaAt reads one pixel back as straight (r, g, b, a). Distinct from
// state_test.go's pixelAt, which reads the premultiplied BGRA the surface
// stores; these tests care about the colour, not the memory order.
func rgbaAt(t *testing.T, s *Surface, w, h, x, y int) (uint8, uint8, uint8, uint8) {
	t.Helper()
	buf := make([]byte, w*h*4)
	if !s.ReadPixelsRGBAInto(buf, w*4) {
		t.Fatal("read pixels failed")
	}
	i := (y*w + x) * 4
	return buf[i], buf[i+1], buf[i+2], buf[i+3]
}

// A colour matrix that swaps red and blue. Chosen because the result is
// unambiguous: an unapplied filter leaves red, a wrongly transposed one leaves
// something that is not pure blue.
func TestColorMatrixFilterSwapsChannels(t *testing.T) {
	const size = 20
	surface := NewRasterSurface(size, size)
	defer surface.Delete()
	canvas := surface.Canvas()
	canvas.Clear(0xFFFFFFFF)

	paint := NewPaint()
	defer paint.Delete()
	paint.SetColor(0xFFFF0000) // red

	filter := ColorMatrixFilter([20]float32{
		0, 0, 1, 0, 0,
		0, 1, 0, 0, 0,
		1, 0, 0, 0, 0,
		0, 0, 0, 1, 0,
	}, nil)
	if filter == nil {
		t.Fatal("ColorMatrixFilter returned nil")
	}
	defer filter.Delete()
	paint.SetImageFilter(filter)
	canvas.DrawRect(4, 4, 16, 16, paint)

	r, g, b, a := rgbaAt(t, surface, size, size, 10, 10)
	if r != 0 || g != 0 || b != 255 || a != 255 {
		t.Errorf("the swapped red is rgba(%d, %d, %d, %d), want pure blue", r, g, b, a)
	}
}

// A blur spreads colour past the shape's edge. The pixel just outside the
// rectangle is the test: unblurred it is background, blurred it is not.
func TestBlurFilterSpreadsPastTheEdge(t *testing.T) {
	const size = 40
	surface := NewRasterSurface(size, size)
	defer surface.Delete()
	canvas := surface.Canvas()
	canvas.Clear(0xFFFFFFFF)

	paint := NewPaint()
	defer paint.Delete()
	paint.SetColor(0xFF000000)

	filter := BlurFilter(4, 4, nil)
	if filter == nil {
		t.Fatal("BlurFilter returned nil")
	}
	defer filter.Delete()
	paint.SetImageFilter(filter)
	canvas.DrawRect(14, 14, 26, 26, paint)

	// Two pixels outside the rectangle's left edge.
	r, _, _, _ := rgbaAt(t, surface, size, size, 12, 20)
	if r == 255 {
		t.Error("the pixel outside the blurred rectangle is untouched background — the blur did not apply")
	}
	if r == 0 {
		t.Error("the pixel outside the blurred rectangle is fully black — that is not a blur")
	}
}

// A clip path really clips: inside the triangle is painted, outside is not.
func TestClipPathClipsToTheShape(t *testing.T) {
	const size = 40
	surface := NewRasterSurface(size, size)
	defer surface.Delete()
	canvas := surface.Canvas()
	canvas.Clear(0xFFFFFFFF)

	// A triangle occupying the lower-left half of the square.
	path := NewPath()
	defer path.Delete()
	path.MoveTo(0, 0)
	path.LineTo(0, 40)
	path.LineTo(40, 40)
	path.Close()

	canvas.Save()
	canvas.ClipPath(path)
	paint := NewPaint()
	defer paint.Delete()
	paint.SetColor(0xFF000000)
	canvas.DrawRect(0, 0, 40, 40, paint)
	canvas.Restore()

	// Well inside the triangle.
	if r, _, _, _ := rgbaAt(t, surface, size, size, 5, 35); r != 0 {
		t.Errorf("a point inside the clip path is %d, want painted", r)
	}
	// The opposite corner, outside it.
	if r, _, _, _ := rgbaAt(t, surface, size, size, 35, 5); r != 255 {
		t.Errorf("a point outside the clip path is %d, want untouched background", r)
	}
}

// A blend mode composites against what is already there. Multiply over a
// half-grey background darkens; SrcOver would simply replace it.
func TestBlendModeCompositesAgainstTheBackground(t *testing.T) {
	const size = 20
	surface := NewRasterSurface(size, size)
	defer surface.Delete()
	canvas := surface.Canvas()
	canvas.Clear(0xFF808080)

	paint := NewPaint()
	defer paint.Delete()
	paint.SetColor(0xFF808080)
	paint.SetBlendMode(BlendMultiply)
	canvas.DrawRect(0, 0, 20, 20, paint)

	// 0x80 * 0x80 / 0xFF = 0x40.
	r, _, _, _ := rgbaAt(t, surface, size, size, 10, 10)
	if r < 0x3C || r > 0x44 {
		t.Errorf("multiplying grey by grey gives %#x, want about 0x40 — SrcOver would leave 0x80", r)
	}
}

// A layer paint filters the layer as a whole. The point of the distinction: two
// rectangles drawn into one blurred layer bleed into each other, which is what
// `filter` on an element with children has to do.
func TestSaveLayerPaintFiltersTheWholeLayer(t *testing.T) {
	const size = 40
	surface := NewRasterSurface(size, size)
	defer surface.Delete()
	canvas := surface.Canvas()
	canvas.Clear(0xFFFFFFFF)

	filter := BlurFilter(3, 3, nil)
	if filter == nil {
		t.Fatal("BlurFilter returned nil")
	}
	defer filter.Delete()
	layerPaint := NewPaint()
	defer layerPaint.Delete()
	layerPaint.SetImageFilter(filter)

	canvas.SaveLayerPaint(0, 0, 40, 40, layerPaint)
	paint := NewPaint()
	defer paint.Delete()
	paint.SetColor(0xFF000000)
	// Two bars with a two-pixel gap between them.
	canvas.DrawRect(10, 10, 19, 30, paint)
	canvas.DrawRect(21, 10, 30, 30, paint)
	canvas.Restore()

	// The gap has filled in from both sides. Unblurred it is white; blurred by
	// two neighbours a pixel away it is well down towards black.
	r, _, _, _ := rgbaAt(t, surface, size, size, 20, 20)
	if r > 200 {
		t.Errorf("the gap between two bars in a blurred layer is %d, want the blur to have filled it", r)
	}
}

// A drop-shadow filter draws the source *and* a shadow behind it.
func TestDropShadowFilterDrawsBoth(t *testing.T) {
	const size = 40
	surface := NewRasterSurface(size, size)
	defer surface.Delete()
	canvas := surface.Canvas()
	canvas.Clear(0xFFFFFFFF)

	filter := DropShadowFilter(6, 6, 2, 2, 0xFF000000, nil)
	if filter == nil {
		t.Fatal("DropShadowFilter returned nil")
	}
	defer filter.Delete()
	paint := NewPaint()
	defer paint.Delete()
	paint.SetColor(0xFFFF0000)
	paint.SetImageFilter(filter)
	canvas.DrawRect(8, 8, 20, 20, paint)

	// The source is still red where it was drawn.
	if r, g, _, _ := rgbaAt(t, surface, size, size, 12, 12); r != 255 || g != 0 {
		t.Errorf("the source is rgb(%d, %d, …) after a drop shadow, want it still red", r, g)
	}
	// And the offset shadow darkens what is past its lower-right corner.
	if r, _, _, _ := rgbaAt(t, surface, size, size, 24, 24); r == 255 {
		t.Error("no shadow past the shape's lower-right corner")
	}
}

// A cubic segment curves. A straight line between the same endpoints would
// leave the midpoint's neighbourhood empty.
func TestCubicToCurves(t *testing.T) {
	const size = 40
	surface := NewRasterSurface(size, size)
	defer surface.Delete()
	canvas := surface.Canvas()
	canvas.Clear(0xFFFFFFFF)

	path := NewPath()
	defer path.Delete()
	path.MoveTo(0, 20)
	// Both control points pull hard downwards, so the curve bulges to y≈35
	// where the straight line would sit at y=20.
	path.CubicTo(0, 40, 40, 40, 40, 20)
	path.LineTo(40, 40)
	path.LineTo(0, 40)
	path.Close()

	paint := NewPaint()
	defer paint.Delete()
	paint.SetColor(0xFF000000)
	canvas.DrawPath(path, paint)

	// Under the bulge: filled.
	if r, _, _, _ := rgbaAt(t, surface, size, size, 20, 38); r != 0 {
		t.Errorf("beneath the cubic the fill is %d, want painted", r)
	}
	// Above it, where a straight chord would have put the boundary.
	if r, _, _, _ := rgbaAt(t, surface, size, size, 20, 22); r != 255 {
		t.Errorf("above the cubic's bulge the pixel is %d, want background — the curve did not bend", r)
	}
}

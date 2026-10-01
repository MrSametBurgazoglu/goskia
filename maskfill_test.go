package goskia

import "testing"

// Even-odd punches a hole where two contours overlap; nonzero winding, the
// default, fills it when both run the same way.
func TestEvenOddLeavesTheOverlapEmpty(t *testing.T) {
	const size = 40
	for _, evenOdd := range []bool{false, true} {
		surface := NewRasterSurface(size, size)
		canvas := surface.Canvas()
		canvas.Clear(0xFFFFFFFF)
		path := NewPath()
		path.AddPolygon([]float32{0, 0, 40, 0, 40, 40, 0, 40}, true)
		path.AddPolygon([]float32{10, 10, 30, 10, 30, 30, 10, 30}, true)
		path.SetEvenOdd(evenOdd)
		paint := NewPaint()
		paint.SetColor(0xFF000000)
		canvas.DrawPath(path, paint)
		r, _, _, _ := rgbaAt(t, surface, size, size, 20, 20)
		if evenOdd && r != 255 {
			t.Errorf("even-odd filled the overlap (%d), want a hole", r)
		}
		if !evenOdd && r != 0 {
			t.Errorf("nonzero left the overlap empty (%d), want it filled", r)
		}
		paint.Delete()
		path.Delete()
		surface.Delete()
	}
}

// A layer composited destination-in through LumaFilter scales what is under
// it by the layer's luminance: #808080 leaves an opaque red at 128/255.
func TestLumaFilterMasksByLuminance(t *testing.T) {
	const size = 20
	surface := NewRasterSurface(size, size)
	defer surface.Delete()
	canvas := surface.Canvas()
	canvas.Clear(0)
	red := NewPaint()
	defer red.Delete()
	red.SetColor(0xFFFF0000)
	canvas.DrawRect(0, 0, size, size, red)

	luma := LumaFilter(nil)
	if luma == nil {
		t.Fatal("LumaFilter returned nil")
	}
	defer luma.Delete()
	combine := NewPaint()
	defer combine.Delete()
	combine.SetBlendMode(BlendDstIn)
	combine.SetImageFilter(luma)
	canvas.SaveLayerPaint(0, 0, size, size, combine)
	grey := NewPaint()
	defer grey.Delete()
	grey.SetColor(0xFF808080)
	canvas.DrawRect(0, 0, size/2, size, grey)
	canvas.Restore()

	if _, _, _, a := rgbaAt(t, surface, size, size, 5, 10); a < 126 || a > 130 {
		t.Errorf("under the grey half the alpha is %d, want about 128", a)
	}
	if _, _, _, a := rgbaAt(t, surface, size, size, 15, 10); a != 0 {
		t.Errorf("where the mask drew nothing the alpha is %d, want 0", a)
	}
}

// Skia's stroker: a butt-capped horizontal line 10 wide covers 5 either side
// of it and nothing past its ends; a round cap reaches past them.
func TestStrokedPathCoversThePen(t *testing.T) {
	for _, c := range []struct {
		cap     StrokeCap
		pastEnd bool
	}{{CapButt, false}, {CapRound, true}} {
		line := NewPath()
		line.MoveTo(10, 20)
		line.LineTo(30, 20)
		outline := line.Stroked(Stroke{Width: 10, Cap: c.cap, Miter: 4}, nil)
		line.Delete()
		if outline == nil {
			t.Fatal("no outline")
		}
		surface := NewRasterSurface(40, 40)
		surface.Canvas().Clear(0)
		paint := NewPaint()
		paint.SetColor(0xFF000000)
		surface.Canvas().DrawPath(outline, paint)
		if _, _, _, a := rgbaAt(t, surface, 40, 40, 20, 16); a != 255 {
			t.Errorf("cap %d: (20,16) inside the pen is %d", c.cap, a)
		}
		if _, _, _, a := rgbaAt(t, surface, 40, 40, 20, 26); a != 0 {
			t.Errorf("cap %d: (20,26) past the pen is %d", c.cap, a)
		}
		if _, _, _, a := rgbaAt(t, surface, 40, 40, 32, 20); (a == 255) != c.pastEnd {
			t.Errorf("cap %d: (32,20) past the end is %d", c.cap, a)
		}
		paint.Delete()
		outline.Delete()
		surface.Delete()
	}
}

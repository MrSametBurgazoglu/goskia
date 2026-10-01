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

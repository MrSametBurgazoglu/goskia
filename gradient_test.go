package goskia

import "testing"

// bgra is one pixel of an N32 premul readback, named rather than positional
// because a gradient test reads several channels of the same pixel and the
// four-return pixelAt in state_test.go makes that a wall of blank identifiers.
type bgra struct{ b, g, r, a byte }

func pixelBGRA(pixels []byte, width, x, y int) bgra {
	b, g, r, a := pixelAt(pixels, width, x, y)
	return bgra{b, g, r, a}
}

// paintedSurface fills the whole surface through body and reads it back.
func paintedSurface(t *testing.T, width, height int, body func(*Canvas, *Paint)) []byte {
	t.Helper()
	surface := NewRasterSurface(width, height)
	if surface == nil {
		t.Fatal("NewRasterSurface returned nil")
	}
	t.Cleanup(surface.Delete)
	paint := NewPaint()
	if paint == nil {
		t.Fatal("NewPaint returned nil")
	}
	t.Cleanup(paint.Delete)
	canvas := surface.Canvas()
	canvas.Clear(0xFF000000)
	body(canvas, paint)
	pixels := surface.ReadPixels()
	if pixels == nil {
		t.Fatal("ReadPixels returned nil")
	}
	return pixels
}

const (
	opaqueRed  = 0xFFFF0000
	opaqueBlue = 0xFF0000FF
)

// nearlyRed and nearlyBlue admit the half-pixel a rasteriser samples at. A
// probe at x=0 reads the pixel's centre, 0.5 along, which on a 16px gradient
// period is already 3% into the ramp — so "the red end" is a few units short of
// pure red, and asserting on pure red would be asserting the sampler is wrong.
func nearlyRed(p bgra) bool  { return p.r > 235 && p.b < 20 }
func nearlyBlue(p bgra) bool { return p.b > 235 && p.r < 20 }

// A linear gradient runs the ramp along its line: red at one end, blue at the
// other, and a mix in between. The mix is what proves the shader ran at all
// rather than the paint's flat colour winning.
func TestLinearGradientRunsAlongItsLine(t *testing.T) {
	t.Parallel()
	const w, h = 64, 8
	stops := Stops{Colors: []uint32{opaqueRed, opaqueBlue}, Tile: TileClamp, InPremul: true}

	pixels := paintedSurface(t, w, h, func(canvas *Canvas, paint *Paint) {
		shader := NewLinearGradient(0, 0, w, 0, stops, nil)
		if shader == nil {
			t.Fatal("NewLinearGradient returned nil")
		}
		defer shader.Delete()
		paint.SetShader(shader)
		canvas.DrawRect(0, 0, w, h, paint)
	})

	if got := pixelBGRA(pixels, w, 0, 4); !nearlyRed(got) {
		t.Errorf("left end: got %+v, want ~red", got)
	}
	if got := pixelBGRA(pixels, w, w-1, 4); !nearlyBlue(got) {
		t.Errorf("right end: got %+v, want ~blue", got)
	}
	middle := pixelBGRA(pixels, w, w/2, 4)
	if middle.r < 100 || middle.r > 160 || middle.b < 100 || middle.b > 160 {
		t.Errorf("midpoint: got %+v, want roughly half of each", middle)
	}
}

// TileRepeat is how a CSS repeating-gradient is expressed: the same ramp starts
// over outside its range instead of holding the end colour. Two points a whole
// period apart must therefore agree.
func TestLinearGradientTileRepeat(t *testing.T) {
	t.Parallel()
	const w, h = 64, 8
	stops := Stops{Colors: []uint32{opaqueRed, opaqueBlue}, Tile: TileRepeat, InPremul: true}

	pixels := paintedSurface(t, w, h, func(canvas *Canvas, paint *Paint) {
		// A 16px period across a 64px box: four repeats.
		shader := NewLinearGradient(0, 0, 16, 0, stops, nil)
		if shader == nil {
			t.Fatal("NewLinearGradient returned nil")
		}
		defer shader.Delete()
		paint.SetShader(shader)
		canvas.DrawRect(0, 0, w, h, paint)
	})

	for _, x := range []int{0, 16, 32, 48} {
		if got := pixelBGRA(pixels, w, x, 4); !nearlyRed(got) {
			t.Errorf("period boundary x=%d: got %+v, want ~red", x, got)
		}
	}
	// Clamp would have held blue past the first period; repeat does not.
	if got := pixelBGRA(pixels, w, 15, 4); got.b < 200 {
		t.Errorf("end of first period: got %+v, want ~blue", got)
	}
}

// A local matrix is how a circular factory draws an ellipse, and is the whole
// mechanism behind CSS's default elliptical radial gradient. Scaling x by twice
// y makes the ramp reach twice as far horizontally as vertically.
func TestRadialGradientEllipseViaLocalMatrix(t *testing.T) {
	t.Parallel()
	const size = 64
	stops := Stops{Colors: []uint32{opaqueRed, opaqueBlue}, Tile: TileClamp, InPremul: true}
	// Unit circle at the origin, scaled to a 32x16 ellipse centred in the box.
	lm := Scaled(32, 16, size/2, size/2)

	pixels := paintedSurface(t, size, size, func(canvas *Canvas, paint *Paint) {
		shader := NewRadialGradient(0, 0, 1, stops, &lm)
		if shader == nil {
			t.Fatal("NewRadialGradient returned nil")
		}
		defer shader.Delete()
		paint.SetShader(shader)
		canvas.DrawRect(0, 0, size, size, paint)
	})

	if got := pixelBGRA(pixels, size, size/2, size/2); !nearlyRed(got) {
		t.Errorf("centre: got %+v, want ~red", got)
	}
	// 16px out on each axis is half the horizontal radius but the whole
	// vertical one, so the vertical sample must be much further along the ramp.
	horizontal := pixelBGRA(pixels, size, size/2+16, size/2)
	vertical := pixelBGRA(pixels, size, size/2, size/2+16)
	if vertical.b <= horizontal.b {
		t.Errorf("ellipse not scaled per axis: 16px right %+v, 16px down %+v", horizontal, vertical)
	}
}

// A sweep gradient runs the ramp around its centre, which is what a CSS conic
// gradient is. Skia measures from the positive x axis.
func TestSweepGradientRunsAroundItsCentre(t *testing.T) {
	t.Parallel()
	const size = 64
	stops := Stops{Colors: []uint32{opaqueRed, opaqueBlue}, Tile: TileClamp, InPremul: true}

	pixels := paintedSurface(t, size, size, func(canvas *Canvas, paint *Paint) {
		shader := NewSweepGradient(size/2, size/2, 0, 360, stops, nil)
		if shader == nil {
			t.Fatal("NewSweepGradient returned nil")
		}
		defer shader.Delete()
		paint.SetShader(shader)
		canvas.DrawRect(0, 0, size, size, paint)
	})

	// Just past 0 degrees (due right) is the start of the ramp; just before 360
	// (just above due right) is the end of it.
	start := pixelBGRA(pixels, size, size-1, size/2+1)
	end := pixelBGRA(pixels, size, size-1, size/2-1)
	if start.r < 200 {
		t.Errorf("start of sweep: got %+v, want ~red", start)
	}
	if end.b < 200 {
		t.Errorf("end of sweep: got %+v, want ~blue", end)
	}
}

// The engine shares one Paint across every primitive of a frame, so a shader
// left set would colour everything drawn afterwards. Clearing has to work.
func TestSetShaderNilRestoresFlatColour(t *testing.T) {
	t.Parallel()
	const w, h = 32, 8
	stops := Stops{Colors: []uint32{opaqueRed, opaqueBlue}, Tile: TileClamp, InPremul: true}

	pixels := paintedSurface(t, w, h, func(canvas *Canvas, paint *Paint) {
		shader := NewLinearGradient(0, 0, w, 0, stops, nil)
		defer shader.Delete()
		paint.SetShader(shader)
		canvas.DrawRect(0, 0, w, 4, paint)

		paint.SetShader(nil)
		paint.SetColor(0xFF00FF00) // opaque green
		canvas.DrawRect(0, 4, w, h, paint)
	})

	if got := pixelBGRA(pixels, w, w/2, 1); got.g > 5 {
		t.Errorf("gradient row: got %+v, want no green", got)
	}
	if got := pixelBGRA(pixels, w, w/2, 6); got.g < 250 || got.r > 5 || got.b > 5 {
		t.Errorf("flat row after clearing the shader: got %+v, want opaque green", got)
	}
}

// Invalid ramps must be rejected in Go rather than reaching Skia, which asserts
// on a mismatched position count in a debug build.
func TestGradientRejectsInvalidStops(t *testing.T) {
	t.Parallel()
	cases := map[string]Stops{
		"one colour": {Colors: []uint32{opaqueRed}},
		"no colours": {},
		"position mismatch": {Colors: []uint32{opaqueRed, opaqueBlue},
			Positions: []float32{0}},
	}
	for name, stops := range cases {
		if shader := NewLinearGradient(0, 0, 8, 0, stops, nil); shader != nil {
			shader.Delete()
			t.Errorf("%s: NewLinearGradient returned a shader, want nil", name)
		}
	}
	// A radius of zero has no ramp to run along either.
	valid := Stops{Colors: []uint32{opaqueRed, opaqueBlue}}
	if shader := NewRadialGradient(0, 0, 0, valid, nil); shader != nil {
		shader.Delete()
		t.Error("zero radius: NewRadialGradient returned a shader, want nil")
	}
}

// Delete is called on the engine's hot path, so it has to tolerate being called
// twice and on a nil handle.
func TestShaderDeleteIsIdempotent(t *testing.T) {
	t.Parallel()
	stops := Stops{Colors: []uint32{opaqueRed, opaqueBlue}}
	shader := NewLinearGradient(0, 0, 8, 0, stops, nil)
	if shader == nil {
		t.Fatal("NewLinearGradient returned nil")
	}
	shader.Delete()
	shader.Delete()

	var absent *Shader
	absent.Delete()
}

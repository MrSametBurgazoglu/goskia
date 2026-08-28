//go:build gl

package goskia

import "testing"

// The GPU path, which only exists under this tag.
//
// The comparison against the CPU path is the whole test: a GPU surface that
// drew *something* proves nothing, and a GPU surface that draws what the
// raster one draws is the claim being made. Pixel-exact rather than a
// similarity threshold, because these are flat fills — antialiased edges are
// where the two legitimately differ, and there are none here.

func TestGLSurfaceDrawsWhatTheRasterOneDoes(t *testing.T) {
	context, err := NewGLContext()
	if err != nil {
		// A machine with the libraries and no usable driver — a container, a
		// CI runner. The absence is honest and named, which is the behaviour
		// this skip is checking as much as anything.
		t.Skipf("no GPU context here: %v", err)
	}
	defer context.Close()

	const width, height = 64, 48
	draw := func(s *Surface) {
		canvas := s.Canvas()
		canvas.Clear(0xff203040)
		paint := NewPaint()
		defer paint.Delete()
		paint.SetColor(0xffff0000)
		canvas.DrawRect(8, 8, 32, 24, paint)
	}

	gpu, err := context.NewGLSurface(width, height)
	if err != nil {
		t.Fatalf("GL surface: %v", err)
	}
	defer gpu.Delete()
	draw(gpu)

	cpu := NewRasterSurface(width, height)
	if cpu == nil {
		t.Fatal("raster surface")
	}
	defer cpu.Delete()
	draw(cpu)

	want := make([]byte, width*height*4)
	got := make([]byte, width*height*4)
	if !cpu.ReadPixelsRGBAInto(want, width*4) {
		t.Fatal("raster readback failed")
	}
	// The GPU queue has to be submitted before its pixels can be read; a
	// readback does not flush by itself, and this is the one place that shows.
	gpu.flushGPU()
	if !gpu.ReadPixelsRGBAInto(got, width*4) {
		t.Fatal("GPU readback failed")
	}

	differing := 0
	for i := range want {
		if want[i] != got[i] {
			differing++
		}
	}
	if differing != 0 {
		t.Errorf("%d of %d bytes differ between the GPU and CPU renders",
			differing, len(want))
	}
	// And the drawing actually happened, so a test comparing two blank
	// surfaces cannot pass. RGBA, so the red channel is byte 0 of the pixel.
	at := (16*width + 16) * 4
	if got[at] != 0xff {
		t.Errorf("the rectangle's red channel is %#02x — nothing was drawn", got[at])
	}
}

// A closed context refuses rather than crashing, and says which.
func TestAClosedGLContextRefuses(t *testing.T) {
	context, err := NewGLContext()
	if err != nil {
		t.Skipf("no GPU context here: %v", err)
	}
	context.Close()
	if _, err := context.NewGLSurface(8, 8); err == nil {
		t.Errorf("a closed context handed out a surface")
	}
	// Closing twice is what a finalizer racing an explicit Close does.
	context.Close()
}

// The build tag's own claim.
func TestGLAvailableIsTrueUnderTheTag(t *testing.T) {
	if !GLAvailable() {
		t.Errorf("GLAvailable is false in a build with the gl tag")
	}
}

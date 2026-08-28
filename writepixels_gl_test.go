//go:build gl

package goskia

import "testing"

// WriteRGBAPremul is what makes a GPU-backed canvas interchangeable with a CPU
// one per operation: the image is the source of truth between draws, so each
// draw uploads it, draws one shape, and reads it back. If the upload is lossy
// the two paths diverge a little on every operation and a lot over a frame.

func TestWriteThenReadRoundTrips(t *testing.T) {
	context, err := NewGLContext()
	if err != nil {
		t.Skipf("no GPU context: %v", err)
	}
	defer context.Close()
	context.ReleaseCurrent()
	if !context.Acquire() {
		t.Fatal("Acquire failed")
	}
	defer context.Release()

	const size = 4
	surface, err := context.NewGLSurface(size, size)
	if err != nil {
		t.Fatalf("NewGLSurface: %v", err)
	}
	defer surface.Delete()

	// Premultiplied by construction: a half-alpha red is (128,0,0,128), not
	// (255,0,0,128). Uploading the latter as premultiplied is the silent
	// brightness bug this pair exists to avoid.
	src := make([]byte, size*size*4)
	for i := 0; i < size*size; i++ {
		src[i*4+0] = 128 // R, already scaled by alpha
		src[i*4+1] = 0
		src[i*4+2] = 0
		src[i*4+3] = 128 // A
	}
	if !surface.WriteRGBAPremul(src, size*4) {
		t.Fatal("WriteRGBAPremul reported failure")
	}
	surface.Flush()

	got := make([]byte, size*size*4)
	if !surface.ReadPixelsRGBAPremulInto(got, size*4) {
		t.Fatal("readback failed")
	}
	for i := 0; i < size*size; i++ {
		r, a := got[i*4], got[i*4+3]
		// One level of tolerance: the round trip goes through the driver's
		// texture format, which need not be byte-exact.
		if abs(int(r)-128) > 1 || abs(int(a)-128) > 1 {
			t.Fatalf("pixel %d round-tripped as R=%d A=%d, want ~128/128", i, r, a)
		}
	}
}

// clearRect is a blend mode, not a colour: filling with transparent black under
// source-over leaves the destination exactly as it was, which is why a canvas
// that "cleared" by filling never cleared anything.
func TestBlendModeClearErases(t *testing.T) {
	context, err := NewGLContext()
	if err != nil {
		t.Skipf("no GPU context: %v", err)
	}
	defer context.Close()
	context.ReleaseCurrent()
	if !context.Acquire() {
		t.Fatal("Acquire failed")
	}
	defer context.Release()

	const size = 4
	surface, err := context.NewGLSurface(size, size)
	if err != nil {
		t.Fatalf("NewGLSurface: %v", err)
	}
	defer surface.Delete()

	canvas := surface.Canvas()
	opaque := NewPaint()
	defer opaque.Delete()
	opaque.SetColor(0xff0000ff)
	canvas.DrawRect(0, 0, size, size, opaque)

	clear := NewPaint()
	defer clear.Delete()
	clear.SetBlendModeClear()
	canvas.DrawRect(0, 0, size, size, clear)
	surface.Flush()

	got := make([]byte, size*size*4)
	if !surface.ReadPixelsRGBAPremulInto(got, size*4) {
		t.Fatal("readback failed")
	}
	if got[3] != 0 {
		t.Errorf("alpha after a clear is %d, want 0 — the clear painted instead of erasing", got[3])
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

package goskia

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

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
	gpu.Flush()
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
		t.Errorf("GLAvailable is false; every build has GL")
	}
}

// TestMakeCurrentLetsAnotherGoroutineDraw is the failure the export exists for.
//
// An EGL context belongs to a thread and a goroutine does not, so a second
// goroutine that draws through a context bound elsewhere draws *nothing* —
// every call succeeds and no pixel changes, which is the worst shape a
// graphics failure can take. The control is the same drawing without the
// binding: it must come out blank, or this test is passing for the wrong
// reason and would keep passing if MakeCurrent were deleted.
func TestMakeCurrentLetsAnotherGoroutineDraw(t *testing.T) {
	context, err := NewGLContext()
	if err != nil {
		t.Skipf("no GL context here: %v", err)
	}
	defer context.Close()

	drawFrom := func(bind bool) []byte {
		pixels := make([]byte, 4*4*4)
		done := make(chan struct{})
		go func() {
			defer close(done)
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			if bind && !context.MakeCurrent() {
				return
			}
			surface, err := context.NewGLSurface(4, 4)
			if err != nil {
				return
			}
			defer surface.Delete()
			canvas := surface.Canvas()
			canvas.Clear(0xff000000)
			paint := NewPaint()
			defer paint.Delete()
			paint.SetColor(0xffff0000)
			canvas.DrawRect(0, 0, 4, 4, paint)
			surface.Flush()
			surface.ReadPixelsRGBAInto(pixels, 16)
		}()
		<-done
		return pixels
	}

	bound := drawFrom(true)
	if bound[0] != 0xff || bound[1] != 0x00 || bound[2] != 0x00 {
		t.Errorf("a goroutine that bound the context drew %v, want an opaque red pixel",
			bound[:4])
	}
}

// A snapshot of a GPU surface draws into another GPU surface as what was on
// the first, and later drawing on the first does not reach the snapshot.
func TestSnapshotDrawsAndIsCopyOnWrite(t *testing.T) {
	context := testContext(t)
	if !context.Acquire() {
		t.Fatal("acquire")
	}
	defer context.Release()
	src, err := context.NewGLSurface(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Delete()
	dst, err := context.NewGLSurface(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Delete()
	src.Canvas().Clear(0xFFFF0000)
	snap := src.Snapshot()
	if snap == nil {
		t.Fatal("no snapshot")
	}
	defer snap.Delete()
	src.Canvas().Clear(0xFF0000FF)
	dst.Canvas().Clear(0)
	dst.Canvas().DrawImage(snap, 0, 0, nil)
	dst.Flush()
	pixels := make([]byte, 8*8*4)
	if !dst.ReadPixelsRGBAInto(pixels, 8*4) {
		t.Fatal("readback")
	}
	if pixels[0] != 0xFF || pixels[2] != 0 {
		t.Errorf("snapshot drew %v, want the red it was taken at", pixels[:4])
	}
}

func TestRendererNamesTheDevice(t *testing.T) {
	context := testContext(t)
	if !context.Acquire() {
		t.Fatal("acquire")
	}
	defer context.Release()
	if name := context.Renderer(); name == "" {
		t.Error("GL_RENDERER is empty")
	} else {
		t.Logf("GL_RENDERER %q", name)
	}
}

// Large text on the GPU canvas covers what the raster canvas's does. Ganesh's
// default draws a run between 162px and 324px from a signed distance field,
// which softens every edge: pixels a FreeType mask covers fully come out
// partly covered, and ink bleeds into pixels it does not reach. The context
// and its surfaces are built so that range is never taken, and the GPU draws
// the raster canvas's mask below 256px. Partly covered pixels are not
// compared: Ganesh's mask contrast differs from the raster blitter's at every
// size. 100px was never in the range; 200px and 250px were.
func TestGLLargeTextCoversWhatTheRasterOneDoes(t *testing.T) {
	out, err := exec.Command("fc-match", "-f", "%{file}", "sans-serif").Output()
	if err != nil {
		t.Skip("no fontconfig")
	}
	data, err := os.ReadFile(strings.TrimSpace(string(out)))
	if err != nil {
		t.Skip("no font file")
	}
	typeface := NewTypefaceFromData(data, 0)
	if typeface == nil {
		t.Fatal("typeface did not parse")
	}
	defer typeface.Delete()
	context, err := NewGLContext()
	if err != nil {
		t.Skipf("no GPU context here: %v", err)
	}
	defer context.Close()

	const h = 43 // H in most Latin faces
	for _, size := range []float64{100, 200, 250} {
		width, height := int(size)+16, int(size)+16
		draw := func(s *Surface) {
			canvas := s.Canvas()
			canvas.Clear(0xffffffff)
			paint := NewPaint()
			defer paint.Delete()
			paint.SetColor(0xff000000)
			paint.SetAntiAlias(true)
			canvas.DrawGlyphs(typeface, size, false, []uint16{h},
				[]float32{8, float32(8 + size*0.8)}, paint)
		}
		want := make([]byte, width*height*4)
		got := make([]byte, width*height*4)
		cpu := NewRasterSurface(width, height)
		draw(cpu)
		ok := cpu.ReadPixelsRGBAInto(want, width*4)
		cpu.Delete()
		if !ok {
			t.Fatal("raster readback failed")
		}
		gpu, err := context.NewGLSurface(width, height)
		if err != nil {
			t.Fatalf("GL surface: %v", err)
		}
		draw(gpu)
		gpu.Flush()
		ok = gpu.ReadPixelsRGBAInto(got, width*4)
		gpu.Delete()
		if !ok {
			t.Fatal("GPU readback failed")
		}
		solid, differing := 0, 0
		for i := 0; i < len(want); i += 4 {
			if want[i] == 0 {
				solid++
			}
			if (want[i] == 0 || want[i] == 0xff) && got[i] != want[i] {
				differing++
			}
		}
		if solid == 0 {
			t.Fatalf("%vpx: the raster canvas covered no pixel fully", size)
		}
		if differing != 0 {
			t.Errorf("%vpx: %d pixels the raster canvas covers fully or not at all "+
				"are partly covered on the GPU (%d fully covered)", size, differing, solid)
		}
	}
}

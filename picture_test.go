package goskia

import "testing"

// A recorded red square replays where it is drawn, clipped by the canvas it
// replays into, and the image it drew survives the wrapper's deletion.
func TestPictureReplaysWhereDrawn(t *testing.T) {
	rec := NewRecorder(16, 16)
	if rec == nil {
		t.Fatal("no recorder")
	}
	red := NewPaint()
	defer red.Delete()
	red.SetColor(0xFFFF0000)
	rec.Canvas().DrawRect(0, 0, 8, 8, red)
	// A 2x2 blue image drawn at (8,8): the picture must hold its own
	// reference, because the wrapper goes away before the replay.
	blue := []byte{0, 0, 255, 255, 0, 0, 255, 255, 0, 0, 255, 255, 0, 0, 255, 255}
	img := NewImageRGBAPremul(blue, 2, 2, 8)
	rec.Canvas().DrawImage(img, 8, 8, nil)
	img.Delete()
	pic := rec.Finish()
	if pic == nil {
		t.Fatal("no picture")
	}
	defer pic.Delete()
	if pic.Bytes() == 0 {
		t.Fatal("a picture with two draws reports zero bytes")
	}

	s := NewRasterSurface(32, 32)
	defer s.Delete()
	c := s.Canvas()
	c.Clear(0xFFFFFFFF)
	depth := c.Save()
	c.ClipRect(0, 0, 14, 32)
	c.DrawPicture(pic, 4, 4)
	c.RestoreToCount(depth)

	pix := make([]byte, 32*32*4)
	if !s.ReadPixelsInto(pix, 32*4) {
		t.Fatal("readback")
	}
	at := func(x, y int) (r, g, b byte) {
		i := (y*32 + x) * 4
		// N32 little-endian BGRA
		return pix[i+2], pix[i+1], pix[i]
	}
	if r, g, b := at(6, 6); r != 255 || g != 0 || b != 0 {
		t.Fatalf("the square did not replay at its translated place: (%d,%d,%d)", r, g, b)
	}
	if r, g, b := at(2, 2); r != 255 || g != 255 || b != 255 {
		t.Fatalf("something drew outside the translated picture: (%d,%d,%d)", r, g, b)
	}
	if r, g, b := at(13, 13); r != 0 || g != 0 || b != 255 {
		t.Fatalf("the image the recording referenced did not replay: (%d,%d,%d)", r, g, b)
	}
	if r, g, b := at(15, 13); r != 255 || g != 255 || b != 255 {
		t.Fatalf("the replay ignored the canvas clip at x=14: (%d,%d,%d)", r, g, b)
	}
}

// A picture shader repeats its tile: a 10x10 tile with a 5x5 red square in its
// corner, filling a 40x40 rect, puts red at (2,2) and (12,12) and none at (7,7).
func TestPictureShaderRepeatsTheTile(t *testing.T) {
	recorder := NewRecorder(10, 10)
	red := NewPaint()
	defer red.Delete()
	red.SetColor(0xFFFF0000)
	recorder.Canvas().DrawRect(0, 0, 5, 5, red)
	picture := recorder.Finish()
	defer picture.Delete()

	shader := picture.Shader(0, 0, 10, 10, nil)
	if shader == nil {
		t.Fatal("no shader")
	}
	defer shader.Delete()
	surface := NewRasterSurface(40, 40)
	defer surface.Delete()
	surface.Canvas().Clear(0xFFFFFFFF)
	fill := NewPaint()
	defer fill.Delete()
	fill.SetShader(shader)
	surface.Canvas().DrawRect(0, 0, 40, 40, fill)
	for _, probe := range []struct {
		x, y int
		red  bool
	}{{2, 2, true}, {12, 12, true}, {32, 22, true}, {7, 7, false}, {17, 2, false}} {
		r, g, _, _ := rgbaAt(t, surface, 40, 40, probe.x, probe.y)
		if got := r == 255 && g == 0; got != probe.red {
			t.Errorf("(%d,%d) red=%v, want %v", probe.x, probe.y, got, probe.red)
		}
	}
}

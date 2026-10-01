package goskia

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// TestDrawRRectReadback proves drawRRect renders: it fills a 64x64 surface with
// an opaque-blue rounded rectangle (covering the whole surface) and asserts the
// center pixel matches the BGRA-8888 readback of opaque blue.
func TestDrawRRectReadback(t *testing.T) {
	t.Parallel()
	const (
		w, h       = 64, 64
		opaqueBlue = 0xFF0000FF // 0xAARRGGBB -> opaque blue (R=0x00,G=0x00,B=0xFF).
	)
	s := NewRasterSurface(w, h)
	if s == nil {
		t.Fatal("NewRasterSurface returned nil")
	}
	defer s.Delete()

	p := NewPaint()
	if p == nil {
		t.Fatal("NewPaint returned nil")
	}
	defer p.Delete()
	p.SetColor(opaqueBlue)
	p.SetStyle(PaintFill)
	p.SetAntiAlias(false)

	c := s.Canvas()
	if c == nil {
		t.Fatal("Canvas returned nil")
	}
	c.DrawRRect(0, 0, float32(w), float32(h), 8, 8, p)

	pixels := s.ReadPixels()
	if pixels == nil {
		t.Fatal("ReadPixels returned nil")
	}

	// Center pixel (32,32): row 32, col 32 -> byte offset (32*w+32)*4 = 8320.
	off := (32*w + 32) * 4
	t.Logf("first 4 bytes: %02x %02x %02x %02x", pixels[0], pixels[1], pixels[2], pixels[3])
	t.Logf("center 4 bytes: %02x %02x %02x %02x", pixels[off], pixels[off+1], pixels[off+2], pixels[off+3])
	// BGRA le: opaque blue (B=0xFF,G=0x00,R=0x00,A=0xFF) reads back FF 00 00 FF.
	want := [4]byte{0xFF, 0x00, 0x00, 0xFF}
	var got [4]byte
	copy(got[:], pixels[off:off+4])
	if got != want {
		t.Fatalf("center pixel bytes: got %02x %02x %02x %02x, want %02x %02x %02x %02x (BGRA le)",
			got[0], got[1], got[2], got[3], want[0], want[1], want[2], want[3])
	}
}

// TestDrawPathFillInsideOutside proves drawPath fills the right region: a green
// triangle is drawn on a 32x32 surface, then an interior pixel is asserted
// green and a corner pixel (outside the triangle) is asserted untouched.
func TestDrawPathFillInsideOutside(t *testing.T) {
	t.Parallel()
	const (
		w, h        = 32, 32
		opaqueGreen = 0xFF00FF00 // 0xAARRGGBB -> opaque green (R=0x00,G=0xFF,B=0x00).
	)
	s := NewRasterSurface(w, h)
	if s == nil {
		t.Fatal("NewRasterSurface returned nil")
	}
	defer s.Delete()

	p := NewPaint()
	if p == nil {
		t.Fatal("NewPaint returned nil")
	}
	defer p.Delete()
	p.SetColor(opaqueGreen)
	p.SetStyle(PaintFill)
	p.SetAntiAlias(false)

	path := NewPath()
	if path == nil {
		t.Fatal("NewPath returned nil")
	}
	defer path.Delete()
	path.MoveTo(16, 4)
	path.LineTo(28, 28)
	path.LineTo(4, 28)
	path.Close()

	c := s.Canvas()
	if c == nil {
		t.Fatal("Canvas returned nil")
	}
	c.DrawPath(path, p)

	pixels := s.ReadPixels()
	if pixels == nil {
		t.Fatal("ReadPixels returned nil")
	}

	// (16,20): well inside the triangle -> opaque green.
	insideOff := (20*w + 16) * 4
	t.Logf("inside pixel: %02x %02x %02x %02x",
		pixels[insideOff], pixels[insideOff+1], pixels[insideOff+2], pixels[insideOff+3])
	wantInside := [4]byte{0x00, 0xFF, 0x00, 0xFF} // BGRA le: green = 00 FF 00 FF
	var gotInside [4]byte
	copy(gotInside[:], pixels[insideOff:insideOff+4])
	if gotInside != wantInside {
		t.Fatalf("inside pixel: got %02x %02x %02x %02x, want %02x %02x %02x %02x",
			gotInside[0], gotInside[1], gotInside[2], gotInside[3],
			wantInside[0], wantInside[1], wantInside[2], wantInside[3])
	}

	// (2,2): top-left corner, outside the triangle -> untouched zero background.
	outsideOff := (2*w + 2) * 4
	t.Logf("outside pixel: %02x %02x %02x %02x",
		pixels[outsideOff], pixels[outsideOff+1], pixels[outsideOff+2], pixels[outsideOff+3])
	wantOutside := [4]byte{0x00, 0x00, 0x00, 0x00}
	var gotOutside [4]byte
	copy(gotOutside[:], pixels[outsideOff:outsideOff+4])
	if gotOutside != wantOutside {
		t.Fatalf("outside pixel: got %02x %02x %02x %02x, want zero background %02x %02x %02x %02x",
			gotOutside[0], gotOutside[1], gotOutside[2], gotOutside[3],
			wantOutside[0], wantOutside[1], wantOutside[2], wantOutside[3])
	}
}

// TestSavePNG proves SavePNG writes a decodable PNG with the right dimensions.
func TestSavePNG(t *testing.T) {
	t.Parallel()
	const (
		w, h      = 16, 16
		opaqueRed = 0xFFFF0000 // 0xAARRGGBB -> opaque red.
	)
	s := NewRasterSurface(w, h)
	if s == nil {
		t.Fatal("NewRasterSurface returned nil")
	}
	defer s.Delete()

	p := NewPaint()
	if p == nil {
		t.Fatal("NewPaint returned nil")
	}
	defer p.Delete()
	p.SetColor(opaqueRed)
	p.SetStyle(PaintFill)

	c := s.Canvas()
	if c == nil {
		t.Fatal("Canvas returned nil")
	}
	c.DrawRect(0, 0, float32(w), float32(h), p)

	outPath := filepath.Join(t.TempDir(), "out.png")
	if err := s.SavePNG(outPath); err != nil {
		t.Fatalf("SavePNG: %v", err)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open saved png: %v", err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode saved png: %v", err)
	}
	b := img.Bounds()
	if got, want := b.Dx(), w; got != want {
		t.Fatalf("decoded width: got %d, want %d", got, want)
	}
	if got, want := b.Dy(), h; got != want {
		t.Fatalf("decoded height: got %d, want %d", got, want)
	}
}

// AddPolygon is MoveTo plus LineTos plus Close: both build the same fill.
func TestAddPolygonMatchesMoveLine(t *testing.T) {
	draw := func(build func(*Path)) []byte {
		s := NewRasterSurface(16, 16)
		defer s.Delete()
		s.Canvas().Clear(0)
		p := NewPath()
		defer p.Delete()
		build(p)
		paint := NewPaint()
		defer paint.Delete()
		paint.SetColor(0xFF00FF00)
		paint.SetAntiAlias(true)
		s.Canvas().DrawPath(p, paint)
		return s.ReadPixels()
	}
	a := draw(func(p *Path) { p.AddPolygon([]float32{1, 1, 14, 2, 8, 15}, true) })
	b := draw(func(p *Path) { p.MoveTo(1, 1); p.LineTo(14, 2); p.LineTo(8, 15); p.Close() })
	if string(a) != string(b) {
		t.Error("AddPolygon drew a different shape from MoveTo/LineTo/Close")
	}
}

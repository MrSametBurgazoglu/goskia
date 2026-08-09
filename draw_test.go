package goskia

import "testing"

// TestFillRectReadback proves the cgo→libskia.a pipeline can RENDER, not just
// link: it fills a surface with opaque red, reads the pixels back, and asserts
// the byte pattern matches the platform's N32 premul layout.
func TestFillRectReadback(t *testing.T) {
	t.Parallel()
	const (
		w, h = 32, 32
		// Opaque red. Skia SkColor is 0xAARRGGBB (see deps/include/core/SkColor.h:
		// SK_ColorRED = SkColorSetARGB(0xFF, 0xFF, 0x00, 0x00)), so 0xFFFF0000.
		// Note: a 0xAARRGGBB literal of 0xFF0000FF would be opaque BLUE, not red.
		opaqueRed = 0xFFFF0000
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
	p.SetAntiAlias(false)

	c := s.Canvas()
	if c == nil {
		t.Fatal("Canvas returned nil")
	}
	c.DrawRect(0, 0, float32(w), float32(h), p)

	// Canvas() must be idempotent (cache), otherwise the wrapper leaks per call.
	if second := s.Canvas(); second != c {
		t.Fatalf("Canvas() returned a different handle on second call: got %p, want %p", second, c)
	}

	pixels := s.ReadPixels()
	if pixels == nil {
		t.Fatal("ReadPixels returned nil")
	}
	if got, want := len(pixels), w*h*4; got != want {
		t.Fatalf("pixel buffer length: got %d, want %d", got, want)
	}

	// m150 N32 premul on linux little-endian yields kBGRA_8888 byte order in
	// memory, so opaque red (R=0xFF, G=0x00, B=0x00, A=0xFF) reads back as
	// bytes {B=0x00, G=0x00, R=0xFF, A=0xFF} = 00 00 FF FF.
	t.Logf("first 4 bytes: %02x %02x %02x %02x", pixels[0], pixels[1], pixels[2], pixels[3])
	want0 := [4]byte{0x00, 0x00, 0xFF, 0xFF}
	var got0 [4]byte
	copy(got0[:], pixels[:4])
	if got0 != want0 {
		t.Fatalf("first pixel bytes: got %02x %02x %02x %02x, want %02x %02x %02x %02x (BGRA le)",
			got0[0], got0[1], got0[2], got0[3], want0[0], want0[1], want0[2], want0[3])
	}

	// Every pixel in the filled rect must equal the first.
	for i := 4; i < len(pixels); i += 4 {
		if pixels[i] != got0[0] || pixels[i+1] != got0[1] ||
			pixels[i+2] != got0[2] || pixels[i+3] != got0[3] {
			t.Fatalf("pixel %d bytes %02x %02x %02x %02x differ from first %02x %02x %02x %02x",
				i/4, pixels[i], pixels[i+1], pixels[i+2], pixels[i+3],
				got0[0], got0[1], got0[2], got0[3])
		}
	}
}

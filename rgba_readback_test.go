package goskia

import "testing"

// TestReadPixelsRGBAIntoMatchesManualConversion pins the new readback to the
// conversion callers were doing by hand: the same bytes, whatever the alpha.
//
// Byte-exactness is the point, not approximate agreement. A caller swapping to
// this is doing so to stop converting the pixels itself, and if Skia rounded
// its unpremultiply even one step differently the swap would change every
// rendered image that has a translucent pixel in it.
func TestReadPixelsRGBAIntoMatchesManualConversion(t *testing.T) {
	s := NewRasterSurface(8, 4)
	if s == nil {
		t.Fatal("NewRasterSurface returned nil")
	}
	defer s.Delete()

	c := s.Canvas()
	c.Clear(0xFFFFFFFF)
	p := NewPaint()
	defer p.Delete()
	// An opaque blue block and a half-transparent red one, so both the fast
	// path (a == 255) and the unpremultiplying one are covered.
	p.SetColor(0xFF0000FF)
	c.DrawRect(0, 0, 4, 4, p)
	p.SetColor(0x80FF0000)
	c.DrawRect(4, 0, 8, 4, p)

	premul := make([]byte, 8*4*4)
	if !s.ReadPixelsInto(premul, 8*4) {
		t.Fatal("ReadPixelsInto failed")
	}
	straight := make([]byte, 8*4*4)
	if !s.ReadPixelsRGBAInto(straight, 8*4) {
		t.Fatal("ReadPixelsRGBAInto failed")
	}

	for i := 0; i+3 < len(premul); i += 4 {
		b, g, r, a := premul[i], premul[i+1], premul[i+2], premul[i+3]
		if a != 0 && a != 255 {
			ar := uint32(a)
			r = uint8(min32((uint32(r)*255+ar/2)/ar, 255))
			g = uint8(min32((uint32(g)*255+ar/2)/ar, 255))
			b = uint8(min32((uint32(b)*255+ar/2)/ar, 255))
		}
		for ch, want := range [4]byte{r, g, b, a} {
			got := straight[i+ch]
			if got != want {
				t.Fatalf("pixel %d channel %d: got %d, manual conversion gives %d",
					i/4, ch, got, want)
			}
		}
	}
}

func min32(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}

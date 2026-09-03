package goskia

import "testing"

// A Display-P3 surface converts an sRGB-declared red into P3 bytes; read
// back into sRGB it is red again; an untagged surface keeps the bytes.
func TestTaggedSurfaceConvertsDeclaredSRGB(t *testing.T) {
	red := NewPaint()
	defer red.Delete()
	red.SetColor(0xFFFF0000)

	p3 := NewRasterSurfaceTagged(4, 4, ColorSpaceDisplayP3)
	if p3 == nil {
		t.Fatal("no P3 surface")
	}
	defer p3.Delete()
	if p3.ColorSpace() != ColorSpaceDisplayP3 {
		t.Fatalf("P3 surface reports colour space %d", p3.ColorSpace())
	}
	p3.Canvas().DrawRect(0, 0, 4, 4, red)
	own := make([]byte, 64)
	if !p3.ReadPixelsRGBAPremulIn(own, 16, ColorSpaceUntagged) {
		t.Fatal("readback")
	}
	// sRGB red inside P3's wider gamut: less than full red, a little green.
	if own[0] == 255 || own[1] == 0 {
		t.Fatalf("P3 surface holds sRGB bytes (%d,%d,%d); the declared colour was not converted", own[0], own[1], own[2])
	}
	back := make([]byte, 64)
	if !p3.ReadPixelsRGBAPremulIn(back, 16, ColorSpaceSRGB) {
		t.Fatal("readback in sRGB")
	}
	if back[0] < 253 || back[1] > 2 || back[2] > 2 {
		t.Fatalf("read back into sRGB is (%d,%d,%d); want red", back[0], back[1], back[2])
	}

	plain := NewRasterSurface(4, 4)
	defer plain.Delete()
	if plain.ColorSpace() != ColorSpaceUntagged {
		t.Fatal("a plain surface is tagged")
	}
	plain.Canvas().DrawRect(0, 0, 4, 4, red)
	raw := make([]byte, 64)
	if !plain.ReadPixelsRGBAPremulIn(raw, 16, ColorSpaceUntagged) {
		t.Fatal("readback")
	}
	if raw[0] != 255 || raw[1] != 0 || raw[2] != 0 {
		t.Fatalf("untagged surface changed the bytes: (%d,%d,%d)", raw[0], raw[1], raw[2])
	}
}

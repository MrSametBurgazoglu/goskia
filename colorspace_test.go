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

// A colour declared Display P3 on a P3 surface keeps its P3 bytes, where the
// same numbers declared sRGB convert into P3's smaller-looking red. Read back
// into sRGB the P3 red clamps to sRGB red — the byte the engine held for it
// before wide colours could cross this seam.
func TestPaintColor4fInWideOnTaggedSurface(t *testing.T) {
	p3 := NewRasterSurfaceTagged(4, 4, ColorSpaceDisplayP3)
	if p3 == nil {
		t.Fatal("no P3 surface")
	}
	defer p3.Delete()

	wide := NewPaint()
	defer wide.Delete()
	wide.SetColor4fIn(1, 0, 0, 1, ColorSpaceDisplayP3)
	p3.Canvas().DrawRect(0, 0, 4, 4, wide)
	own := make([]byte, 64)
	if !p3.ReadPixelsRGBAPremulIn(own, 16, ColorSpaceUntagged) {
		t.Fatal("readback")
	}
	if own[0] != 255 || own[1] != 0 || own[2] != 0 {
		t.Fatalf("P3 red declared P3 on a P3 surface is (%d,%d,%d); want the bytes as declared", own[0], own[1], own[2])
	}
	back := make([]byte, 64)
	if !p3.ReadPixelsRGBAPremulIn(back, 16, ColorSpaceSRGB) {
		t.Fatal("readback in sRGB")
	}
	if back[0] != 255 || back[1] > 2 {
		t.Fatalf("P3 red read back into sRGB is (%d,%d,%d); want it clamped to sRGB red", back[0], back[1], back[2])
	}

	// The same numbers declared sRGB are a different colour on this surface.
	narrow := NewPaint()
	defer narrow.Delete()
	narrow.SetColor4fIn(1, 0, 0, 1, ColorSpaceSRGB)
	p3.Canvas().DrawRect(0, 0, 4, 4, narrow)
	if !p3.ReadPixelsRGBAPremulIn(own, 16, ColorSpaceUntagged) {
		t.Fatal("readback")
	}
	if own[0] == 255 || own[1] == 0 {
		t.Fatalf("sRGB red declared sRGB on a P3 surface is (%d,%d,%d); it should have converted", own[0], own[1], own[2])
	}

	// An untagged surface takes the floats as bytes whatever they declare.
	plain := NewRasterSurface(4, 4)
	defer plain.Delete()
	plain.Canvas().DrawRect(0, 0, 4, 4, wide)
	raw := make([]byte, 64)
	if !plain.ReadPixelsRGBAPremulIn(raw, 16, ColorSpaceUntagged) {
		t.Fatal("readback")
	}
	if raw[0] != 255 || raw[1] != 0 || raw[2] != 0 {
		t.Fatalf("untagged surface changed a P3-declared red to (%d,%d,%d)", raw[0], raw[1], raw[2])
	}
}

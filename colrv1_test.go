package goskia

import (
	"encoding/binary"
	"os"
	"testing"
)

const notoColorEmoji = "/usr/share/fonts/google-noto-color-emoji-fonts/Noto-COLRv1.ttf"

// cmapGlyph finds r's glyph through the face's format-12 cmap: enough for a
// test, without a font parser in this package.
func cmapGlyph(t *testing.T, data []byte, r rune) uint16 {
	t.Helper()
	numTables := int(binary.BigEndian.Uint16(data[4:]))
	for i := 0; i < numTables; i++ {
		rec := data[12+16*i:]
		if string(rec[:4]) != "cmap" {
			continue
		}
		cmap := data[binary.BigEndian.Uint32(rec[8:]):]
		for j := 0; j < int(binary.BigEndian.Uint16(cmap[2:])); j++ {
			sub := cmap[binary.BigEndian.Uint32(cmap[4+8*j+4:]):]
			if binary.BigEndian.Uint16(sub) != 12 {
				continue
			}
			groups := int(binary.BigEndian.Uint32(sub[12:]))
			for g := 0; g < groups; g++ {
				group := sub[16+12*g:]
				start, end := binary.BigEndian.Uint32(group), binary.BigEndian.Uint32(group[4:])
				if uint32(r) >= start && uint32(r) <= end {
					return uint16(binary.BigEndian.Uint32(group[8:]) + uint32(r) - start)
				}
			}
		}
	}
	t.Fatalf("no glyph for %U", r)
	return 0
}

// A COLRv1 glyph -- Noto Color Emoji's fire -- draws in its own colours, not
// the foreground, and the Typeface route this package had before draws it
// blank: the reason ColorFace exists.
func TestColorFaceDrawsCOLRv1InColour(t *testing.T) {
	data, err := os.ReadFile(notoColorEmoji)
	if err != nil {
		t.Skip("no Noto Color Emoji (COLRv1) on this machine")
	}
	gid := cmapGlyph(t, data, 0x1F525)
	face := NewColorFace(data)
	if face == nil {
		t.Fatal("COLRv1 face did not load")
	}
	defer face.Delete()
	if !face.HasGlyph(gid) {
		t.Fatal("fire has no COLRv1 paint graph")
	}
	if face.HasGlyph(0) {
		t.Error(".notdef reported as a colour glyph")
	}
	l, top, r, b, ok := face.GlyphBounds(48, gid)
	if !ok || !(l < r && top < b && top < 0 && r < 80) {
		t.Errorf("clip box at 48px: %v %v %v %v %v", l, top, r, b, ok)
	}

	const w, h = 80, 80
	draw := func(useColorFace bool) (ink, coloured int) {
		surface := NewRasterSurface(w, h)
		defer surface.Delete()
		canvas := surface.Canvas()
		canvas.Clear(0)
		if useColorFace {
			if n := canvas.DrawColorGlyphs(face, 48, []uint16{gid}, []float32{10, 60}, 0xFF000000); n != 1 {
				t.Fatalf("drew %d glyphs, want 1", n)
			}
		} else {
			typeface := NewTypefaceFromData(data, 0)
			defer typeface.Delete()
			paint := NewPaint()
			defer paint.Delete()
			paint.SetColor(0xFF000000)
			paint.SetAntiAlias(true)
			canvas.DrawGlyphs(typeface, 48, false, []uint16{gid}, []float32{10, 60}, paint)
		}
		px := make([]byte, w*h*4)
		if !surface.ReadPixelsRGBAPremulInto(px, w*4) {
			t.Fatal("readback failed")
		}
		for i := 0; i < len(px); i += 4 {
			if px[i+3] > 0 {
				ink++
				if px[i] != px[i+1] || px[i+1] != px[i+2] {
					coloured++
				}
			}
		}
		return ink, coloured
	}
	ink, coloured := draw(true)
	if ink < 500 || coloured < ink/2 {
		t.Errorf("ColorFace fire: %d inked pixels, %d coloured; want a filled colour glyph", ink, coloured)
	}
	if ink, _ := draw(false); ink != 0 {
		t.Logf("the linked Skia now draws COLRv1 itself (%d px): ColorFace may be retired", ink)
	}
}

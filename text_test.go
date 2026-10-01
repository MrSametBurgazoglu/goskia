package goskia

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The canvas glyph draw and the buffer glyph draw are one rasteriser: drawing
// the same run both ways must give the same bytes, or text on the GPU path and
// text rasterised into a texture would disagree.
func TestCanvasDrawGlyphsMatchesBufferDraw(t *testing.T) {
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
	const w, h = 64, 32
	glyphs := []uint16{36, 37, 38} // A B C in most Latin faces
	positions := []float32{2.25, 22, 18.5, 22, 34.75, 22}

	buffer := make([]byte, w*h*4)
	if !typeface.DrawGlyphs(buffer, w, h, w*4, 16, 0xFF000000, false, glyphs, positions) {
		t.Fatal("buffer draw refused")
	}

	surface := NewRasterSurface(w, h)
	defer surface.Delete()
	canvas := surface.Canvas()
	canvas.Clear(0)
	paint := NewPaint()
	defer paint.Delete()
	paint.SetColor(0xFF000000)
	paint.SetAntiAlias(true)
	canvas.DrawGlyphs(typeface, 16, false, glyphs, positions, paint)
	got := make([]byte, w*h*4)
	if !surface.ReadPixelsRGBAPremulInto(got, w*4) {
		t.Fatal("readback failed")
	}
	if bytes.Count(got, []byte{0}) == len(got) {
		t.Fatal("canvas draw drew nothing")
	}
	if !bytes.Equal(got, buffer) {
		t.Error("canvas glyph draw differs from the buffer glyph draw")
	}
}

// A glyph run's bounds are its ink: inside the advance box, above the
// baseline, and moved with the run; a space has none.
func TestGlyphBoundsFollowThePositions(t *testing.T) {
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
	const h, space = 43, 3 // H and the space in most Latin faces
	l, top, r, b, ok := typeface.GlyphBounds(20, false, []uint16{h}, []float32{10, 30})
	if !ok || !(l >= 9 && r > l && r < 30 && top > 10 && top < 30 && b <= 30.5) {
		t.Fatalf("H at (10,30): %v %v %v %v %v", l, top, r, b, ok)
	}
	l2, top2, _, _, _ := typeface.GlyphBounds(20, false, []uint16{h}, []float32{110, 60})
	if l2-l != 100 || top2-top != 30 {
		t.Errorf("moved by (100,30), bounds moved by (%v,%v)", l2-l, top2-top)
	}
	if _, _, _, _, ok := typeface.GlyphBounds(20, false, []uint16{space}, []float32{0, 0}); ok {
		t.Errorf("a space has ink")
	}
}

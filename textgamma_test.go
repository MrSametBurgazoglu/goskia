package goskia

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Text is drawn with Chromium's Linux contrast and gamma, on every surface.
//
// Skia's defaults (contrast 0.5, the sRGB curve) treat light and dark text
// differently from Chromium's (0.2, 1.2): light text on a dark ground comes out
// heavier and dark text on a light ground lighter. The ratio of the two inks,
// for the same glyphs, is what the contrast and gamma decide, so it is what
// this holds: 1.10 at Chromium's values, 1.74 at Skia's.
func TestTextContrastAndGammaAreChromiums(t *testing.T) {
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
	const w, h = 160, 32
	var glyphs []uint16
	var positions []float32
	for i := 0; i < 12; i++ {
		glyphs = append(glyphs, uint16(36+i*3)) // capitals and lower case in most Latin faces
		positions = append(positions, 4+float32(i)*12.3, 22)
	}

	// ink is how far the text moved the ground, summed over the red channel.
	ink := func(s *Surface, fg, bg uint32) int {
		canvas := s.Canvas()
		canvas.Clear(bg)
		paint := NewPaint()
		defer paint.Delete()
		paint.SetColor(fg)
		paint.SetAntiAlias(true)
		canvas.DrawGlyphs(typeface, 13, false, glyphs, positions, paint)
		s.Flush()
		pixels := make([]byte, w*h*4)
		if !s.ReadPixelsRGBAInto(pixels, w*4) {
			t.Fatal("readback failed")
		}
		ground, total := int(bg>>16&0xff), 0
		for i := 0; i < len(pixels); i += 4 {
			d := int(pixels[i]) - ground
			if d < 0 {
				d = -d
			}
			total += d
		}
		if total == 0 {
			t.Fatal("the run drew nothing")
		}
		return total
	}
	check := func(t *testing.T, s *Surface) {
		light := ink(s, 0xffffffff, 0xff000000)
		dark := ink(s, 0xff000000, 0xffffffff)
		ratio := float64(light) / float64(dark)
		if ratio < 1.04 || ratio > 1.16 {
			t.Errorf("light-on-dark ink is %.3f times dark-on-light, want about 1.10 "+
				"(Chromium's contrast 0.2 and gamma 1.2; Skia's defaults give about 1.74)", ratio)
		}
	}

	t.Run("raster", func(t *testing.T) {
		s := NewRasterSurface(w, h)
		if s == nil {
			t.Fatal("raster surface")
		}
		defer s.Delete()
		check(t, s)
	})
	t.Run("gl", func(t *testing.T) {
		context, err := NewGLContext()
		if err != nil {
			t.Skipf("no GPU context here: %v", err)
		}
		defer context.Close()
		s, err := context.NewGLSurface(w, h)
		if err != nil {
			t.Fatalf("GL surface: %v", err)
		}
		defer s.Delete()
		check(t, s)
	})
}

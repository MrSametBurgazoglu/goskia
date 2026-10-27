package goskia

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Slight hinting fits the outlines to the pixel grid vertically: the top and
// bottom of a stem, the bars of an E, land on whole rows. So the run has fewer
// part-covered pixels than it has unhinted, while its horizontal edges, which
// slight hinting leaves alone, stay as they were.
func TestSlightHintingFitsOutlinesVertically(t *testing.T) {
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
	defer SetTextHinting(HintingNone)
	const w, h = 200, 32
	var glyphs []uint16
	var positions []float32
	for i := 0; i < 12; i++ {
		glyphs = append(glyphs, uint16(36+i*3))
		positions = append(positions, 4+float32(i)*15.3, 22.4)
	}
	partial := func(hinting TextHinting) int {
		SetTextHinting(hinting)
		pixels := make([]byte, w*h*4)
		if !typeface.DrawGlyphs(pixels, w, h, w*4, 15, 0xff000000, false, glyphs, positions) {
			t.Fatal("the run did not draw")
		}
		count := 0
		for i := 3; i < len(pixels); i += 4 {
			if a := pixels[i]; a > 0 && a < 255 {
				count++
			}
		}
		return count
	}
	none, slight := partial(HintingNone), partial(HintingSlight)
	if slight >= none {
		t.Errorf("slight hinting left %d part-covered pixels, unhinted %d: want fewer", slight, none)
	}
	if again := partial(HintingNone); again != none {
		t.Errorf("back at none the run has %d part-covered pixels, was %d", again, none)
	}
}

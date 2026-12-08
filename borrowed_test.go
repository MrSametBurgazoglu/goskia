package goskia

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

// mapFile maps a file read-only, the memory a borrowed face is given: not
// the collector's, and there until the test ends.
func mapFile(t *testing.T, path string) []byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Skipf("no font file: %v", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		t.Skip("empty font file")
	}
	data, err := syscall.Mmap(int(f.Fd()), 0, int(info.Size()), syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		t.Skipf("mmap: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Munmap(data) })
	return data
}

// A typeface over borrowed bytes draws what the typeface over its own copy
// draws, at the default instance and at a weight.
func TestBorrowedTypefaceDrawsTheSame(t *testing.T) {
	out, err := exec.Command("fc-match", "-f", "%{file}", "sans-serif").Output()
	if err != nil {
		t.Skip("no fontconfig")
	}
	data := mapFile(t, strings.TrimSpace(string(out)))
	const w, h = 64, 32
	glyphs := []uint16{36, 37, 38}
	positions := []float32{2.25, 22, 18.5, 22, 34.75, 22}
	for _, weight := range []float64{0, 700} {
		draw := func(typeface *Typeface) []byte {
			if typeface == nil {
				t.Fatal("typeface did not parse")
			}
			defer typeface.Delete()
			buffer := make([]byte, w*h*4)
			if !typeface.DrawGlyphs(buffer, w, h, w*4, 16, 0xFF000000, false, glyphs, positions) {
				t.Fatal("draw refused")
			}
			return buffer
		}
		copied := draw(NewTypefaceFromData(data, weight))
		borrowed := draw(NewTypefaceFromBorrowedData(data, weight))
		if bytes.Count(copied, []byte{0}) == len(copied) {
			t.Fatal("the copied typeface drew nothing")
		}
		if !bytes.Equal(copied, borrowed) {
			t.Errorf("weight %v: the borrowed typeface drew differently", weight)
		}
	}
	if NewTypefaceFromBorrowedData(nil, 0) != nil {
		t.Error("no bytes made a typeface")
	}
}

// A colour face over borrowed bytes has the glyphs, the bounds and the
// pixels of the one over its own copy.
func TestBorrowedColorFaceDrawsTheSame(t *testing.T) {
	data := mapFile(t, notoColorEmoji)
	gid := cmapGlyph(t, data, 0x1F525)
	const w, h = 80, 80
	draw := func(face *ColorFace) []byte {
		if face == nil {
			t.Fatal("COLRv1 face did not load")
		}
		defer face.Delete()
		if !face.HasGlyph(gid) {
			t.Fatal("fire has no COLRv1 paint graph")
		}
		surface := NewRasterSurface(w, h)
		defer surface.Delete()
		canvas := surface.Canvas()
		canvas.Clear(0)
		if n := canvas.DrawColorGlyphs(face, 48, []uint16{gid}, []float32{10, 60}, 0xFF000000); n != 1 {
			t.Fatalf("drew %d glyphs, want 1", n)
		}
		px := make([]byte, w*h*4)
		if !surface.ReadPixelsRGBAPremulInto(px, w*4) {
			t.Fatal("readback failed")
		}
		return px
	}
	copied := draw(NewColorFace(data))
	borrowed := draw(NewColorFaceFromBorrowedData(data))
	if bytes.Count(copied, []byte{0}) == len(copied) {
		t.Fatal("the copied face drew nothing")
	}
	if !bytes.Equal(copied, borrowed) {
		t.Error("the borrowed colour face drew differently")
	}
	if NewColorFaceFromBorrowedData(nil) != nil {
		t.Error("no bytes made a colour face")
	}
}

package goskia

import "testing"

// SaveLayerBackdrop copies what is under the layer through the filter. Hard
// black-and-white stripes, a blurred backdrop layer over their middle, and
// the surface reads back greys under the layer and pure stripes outside it.
func TestSaveLayerBackdropFiltersWhatIsUnderneath(t *testing.T) {
	s := NewRasterSurface(64, 64)
	if s == nil {
		t.Fatal("no surface")
	}
	defer s.Delete()
	c := s.Canvas()
	c.Clear(0xFFFFFFFF)
	black := NewPaint()
	defer black.Delete()
	black.SetColor(0xFF000000)
	for y := 0; y < 64; y += 8 {
		c.DrawRect(0, float32(y), 64, float32(y+4), black)
	}
	blur := BlurFilter(3, 3, nil)
	if blur == nil {
		t.Fatal("no blur filter")
	}
	defer blur.Delete()
	depth := c.Save()
	c.ClipRect(16, 16, 48, 48)
	if c.SaveLayerBackdrop(16, 16, 48, 48, nil, blur) == 0 {
		t.Fatal("SaveLayerBackdrop returned 0: the layer was not pushed")
	}
	c.RestoreToCount(depth)

	pix := make([]byte, 64*64*4)
	if !s.ReadPixelsInto(pix, 64*4) {
		t.Fatal("readback failed")
	}
	grey := func(x, y int) bool {
		r := pix[(y*64+x)*4]
		return r > 30 && r < 225
	}
	inside, outside := 0, 0
	for y := 16; y < 48; y++ {
		if grey(32, y) {
			inside++
		}
		if grey(8, y) {
			outside++
		}
	}
	if inside == 0 {
		t.Fatal("no greys under the backdrop layer: the layer did not start from the filtered backdrop")
	}
	if outside != 0 {
		t.Fatalf("%d greys outside the clip: the backdrop copy leaked past the clip in force", outside)
	}
}

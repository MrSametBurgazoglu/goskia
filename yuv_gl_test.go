package goskia

import "testing"

// A frame handed over as NV12 planes draws as the colour it codes, and the
// planes are the caller's again as soon as the image exists.
//
// Pure red in BT.709 studio range is Y=63, U=102, V=240; the 4×4 frame below
// is that everywhere. After the image is made the planes are overwritten
// with a different colour, and the draw must still be red — the upload
// happened at creation, not lazily at draw.
func TestImageFromYUVPlanesDrawsTheCodedColour(t *testing.T) {
	context := testContext(t)
	for _, tc := range []struct {
		name string
		nv12 bool
	}{{"nv12", true}, {"i420", false}} {
		t.Run(tc.name, func(t *testing.T) {
			// Bound here, not around the loop: a subtest is its own
			// goroutine, so a binding taken outside it is on another
			// thread, and Ganesh's uploads go through no context.
			if !context.Acquire() {
				t.Fatal("Acquire failed")
			}
			defer context.Release()
			y := make([]byte, 4*4)
			for i := range y {
				y[i] = 63
			}
			var img *Image
			var u, v []byte
			if tc.nv12 {
				u = make([]byte, 2*2*2)
				for i := 0; i < len(u); i += 2 {
					u[i], u[i+1] = 102, 240
				}
				img = context.ImageFromYUVPlanes(4, 4, true, YUV709Limited, y, 4, u, 4, nil, 0)
			} else {
				u = []byte{102, 102, 102, 102}
				v = []byte{240, 240, 240, 240}
				img = context.ImageFromYUVPlanes(4, 4, false, YUV709Limited, y, 4, u, 2, v, 2)
			}
			if img == nil {
				t.Fatalf("no image: %s", lastGLError())
			}
			defer img.Delete()
			// The planes are free: scribble them.
			for i := range y {
				y[i] = 235
			}
			for i := range u {
				u[i] = 128
			}
			for i := range v {
				v[i] = 128
			}

			surface, err := context.NewGLSurface(4, 4)
			if err != nil {
				t.Fatal(err)
			}
			defer surface.Delete()
			surface.Canvas().Clear(0xFF000000)
			surface.Canvas().DrawImage(img, 0, 0, nil)
			pixels := make([]byte, 4*4*4)
			if !surface.ReadPixelsRGBAPremulIn(pixels, 16, ColorSpaceUntagged) {
				t.Fatal("no pixels read back")
			}
			r, g, b, a := pixels[0], pixels[1], pixels[2], pixels[3]
			if r < 250 || g > 5 || b > 5 || a != 255 {
				t.Fatalf("pixel (0,0) = %d,%d,%d,%d, want red", r, g, b, a)
			}
			r, g, b = pixels[4*(4*3+3)], pixels[4*(4*3+3)+1], pixels[4*(4*3+3)+2]
			if r < 250 || g > 5 || b > 5 {
				t.Fatalf("pixel (3,3) = %d,%d,%d, want red", r, g, b)
			}
		})
	}
}

// A short plane is refused rather than read past.
func TestImageFromYUVPlanesRefusesAShortPlane(t *testing.T) {
	context := testContext(t)
	if !context.Acquire() {
		t.Fatal("Acquire failed")
	}
	defer context.Release()
	y := make([]byte, 15)
	u := make([]byte, 8)
	if img := context.ImageFromYUVPlanes(4, 4, true, YUV601Limited, y, 4, u, 4, nil, 0); img != nil {
		img.Delete()
		t.Fatal("a 15-byte Y plane for a 4×4 frame was accepted")
	}
}

package goskia

import "testing"

// The filter graph nodes, each by the pixels it produces through a filtered
// layer over white.

// throughLayer draws a red 10..20 square into a layer filtered by f on a
// white 40x40 surface and reads the result back.
func throughLayer(t *testing.T, f *ImageFilter) func(x, y int) [4]uint8 {
	t.Helper()
	if f == nil {
		t.Fatal("the filter constructor returned nil")
	}
	defer f.Delete()
	const size = 40
	surface := NewRasterSurface(size, size)
	t.Cleanup(surface.Delete)
	canvas := surface.Canvas()
	canvas.Clear(0xFFFFFFFF)
	layer := NewPaint()
	defer layer.Delete()
	layer.SetImageFilter(f)
	canvas.SaveLayerPaint(0, 0, size, size, layer)
	red := NewPaint()
	defer red.Delete()
	red.SetColor(0xFFFF0000)
	canvas.DrawRect(10, 10, 20, 20, red)
	canvas.Restore()
	buf := make([]byte, size*size*4)
	if !surface.ReadPixelsRGBAInto(buf, size*4) {
		t.Fatal("read pixels failed")
	}
	return func(x, y int) [4]uint8 {
		i := (y*size + x) * 4
		return [4]uint8{buf[i], buf[i+1], buf[i+2], buf[i+3]}
	}
}

var (
	white = [4]uint8{255, 255, 255, 255}
	red   = [4]uint8{255, 0, 0, 255}
	green = [4]uint8{0, 255, 0, 255}
	blue  = [4]uint8{0, 0, 255, 255}
)

func expectPixel(t *testing.T, at func(x, y int) [4]uint8, name string, x, y int, want [4]uint8) {
	t.Helper()
	got := at(x, y)
	for c := range got {
		if d := int(got[c]) - int(want[c]); d > 2 || d < -2 {
			t.Errorf("%s: (%d,%d) = %v, want %v", name, x, y, got, want)
			return
		}
	}
}

func TestOffsetAndCropFilters(t *testing.T) {
	at := throughLayer(t, OffsetFilter(10, 0, nil))
	expectPixel(t, at, "moved here", 25, 15, red)
	expectPixel(t, at, "moved away", 15, 15, white)

	at = throughLayer(t, CropFilter(10, 10, 15, 20, nil))
	expectPixel(t, at, "inside the crop", 12, 15, red)
	expectPixel(t, at, "cropped off", 17, 15, white)
}

func TestFloodBlendAndArithmeticFilters(t *testing.T) {
	flood := FloodFilter(0xFF0000FF)
	// Blue IN the source: blue where the square is, nothing elsewhere.
	at := throughLayer(t, BlendFilter(BlendSrcIn, nil, flood))
	expectPixel(t, at, "blue in the square", 15, 15, blue)
	expectPixel(t, at, "nothing outside", 5, 5, white)
	flood.Delete()

	// k3 = 1 is the background (the source) alone.
	flood = FloodFilter(0xFF0000FF)
	at = throughLayer(t, ArithmeticFilter(0, 0, 1, 0, nil, flood))
	expectPixel(t, at, "the background", 15, 15, red)
	expectPixel(t, at, "transparent outside", 5, 5, white)
	flood.Delete()
}

func TestMergeFilterStacksFirstAtTheBottom(t *testing.T) {
	flood := FloodFilter(0xFF00FF00)
	crop := CropFilter(0, 0, 40, 15, flood)
	at := throughLayer(t, MergeFilter([]*ImageFilter{crop, nil}))
	expectPixel(t, at, "the source on top", 15, 12, red)
	expectPixel(t, at, "the flood under", 5, 5, green)
	expectPixel(t, at, "below both", 5, 30, white)
	flood.Delete()
	crop.Delete()
}

func TestMorphologyFilter(t *testing.T) {
	at := throughLayer(t, MorphologyFilter(true, 3, 3, nil))
	expectPixel(t, at, "dilated past the edge", 8, 15, red)
	at = throughLayer(t, MorphologyFilter(false, 3, 3, nil))
	expectPixel(t, at, "eroded from the edge", 11, 15, white)
	expectPixel(t, at, "the middle survives", 15, 15, red)
}

func TestTileFilterRepeatsTheSource(t *testing.T) {
	at := throughLayer(t, TileFilter([4]float32{10, 10, 20, 20}, [4]float32{0, 0, 40, 40}, nil))
	expectPixel(t, at, "a repeat", 35, 35, red)
}

func TestTableAndGammaFilters(t *testing.T) {
	var identity, zero [256]uint8
	for i := range identity {
		identity[i] = uint8(i)
	}
	// Red looked up in an all-zero table: black.
	at := throughLayer(t, TableFilter(&identity, &zero, &identity, &identity, nil))
	expectPixel(t, at, "red tabled away", 15, 15, [4]uint8{0, 0, 0, 255})

	// Gamma is a no-op at 0 and 255 and moves everything between.
	at = throughLayer(t, GammaFilter(true, nil))
	expectPixel(t, at, "pure red is its own linear", 15, 15, red)
}

func TestNoiseLightingAndDisplacementFilters(t *testing.T) {
	at := throughLayer(t, NoiseFilter(true, 0.1, 0.1, 2, 0, nil))
	if a, b := at(5, 5), at(30, 30); a == b {
		t.Errorf("turbulence is uniform: %v at both corners", a)
	}
	// A distant light straight overhead on a flat surface lights it at kd.
	at = throughLayer(t, LightingFilter(false, Light{Kind: LightDistant, Position: [3]float32{0, 0, 1}},
		0xFF00FF00, 1, 1, 1, nil))
	expectPixel(t, at, "lit flat", 15, 15, green)
	// Scale zero displaces nothing.
	at = throughLayer(t, DisplacementFilter(ChannelR, ChannelG, 0, nil, nil))
	expectPixel(t, at, "undisplaced", 15, 15, red)
}

func TestImageSourceAndEmptyFilters(t *testing.T) {
	pix := make([]byte, 2*2*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i+2], pix[i+3] = 255, 255 // blue
	}
	img := NewImageRGBAPremul(pix, 2, 2, 8)
	if img == nil {
		t.Fatal("no image")
	}
	defer img.Delete()
	at := throughLayer(t, ImageSourceFilter(img, [4]float32{0, 0, 10, 10}))
	expectPixel(t, at, "the image", 5, 5, blue)
	expectPixel(t, at, "not the source", 15, 15, white)

	at = throughLayer(t, EmptyFilter())
	expectPixel(t, at, "nothing", 15, 15, white)
}

// A primitive that reduces to the layer itself is still a node: nil is
// refusal, and a zero blur or a pass-through arithmetic is not refused.
func TestIdentityReductionsAreNodes(t *testing.T) {
	at := throughLayer(t, BlurFilter(0, 0, nil))
	expectPixel(t, at, "zero blur", 15, 15, red)
	at = throughLayer(t, ArithmeticFilter(0, 0, 1, 0, nil, nil))
	expectPixel(t, at, "background only", 15, 15, red)
}

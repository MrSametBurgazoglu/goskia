package goskia

import (
	"bytes"
	"runtime"
	"testing"
)

// A picture drawn as an image gives the pixels of the picture drawn on a
// surface of its own first.
func TestPictureImageMatchesASurface(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	context, err := NewGLContext()
	if err != nil {
		t.Skip(err)
	}
	defer context.Close()
	draw := func(c *Canvas) {
		paint := NewPaint()
		defer paint.Delete()
		paint.SetAntiAlias(true)
		paint.SetColor(0x80c03010)
		c.DrawRect(3.5, 4.25, 40, 30, paint)
		paint.SetColor(0xff1040c0)
		c.DrawRRect(12.3, 12.7, 47.6, 47.3, 17, 17, paint)
	}
	read := func(source *Image) []byte {
		surface, err := context.NewGLSurface(80, 80)
		if err != nil {
			t.Fatal(err)
		}
		defer surface.Delete()
		surface.Canvas().Clear(0xffffffff)
		surface.Canvas().DrawImage(source, 7, 9, nil)
		surface.Flush()
		pixels := make([]byte, 80*80*4)
		if !surface.ReadPixelsRGBAInto(pixels, 80*4) {
			t.Fatal("not read back")
		}
		return pixels
	}
	apart, err := context.NewGLSurface(64, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer apart.Delete()
	apart.Canvas().Clear(0)
	draw(apart.Canvas())
	snapshot := apart.Snapshot()
	defer snapshot.Delete()

	recorder := NewRecorder(64, 64)
	draw(recorder.Canvas())
	picture := recorder.Finish()
	image := picture.Image(64, 64)
	picture.Delete()
	if image == nil {
		t.Fatal("no image")
	}
	defer image.Delete()
	want, got := read(snapshot), read(image)
	if !bytes.Equal(want, got) {
		t.Fatal("the picture's image differs from the surface's")
	}
	if bytes.Count(got, []byte{0xff}) == len(got) {
		t.Fatal("nothing drawn")
	}
}

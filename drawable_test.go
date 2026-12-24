package goskia

import "testing"

// A recording finished as a drawable replays what was drawn into it and
// calls its callback drawable again each time, where it was recorded: under
// the translation and inside the clip and the layer that were open there.
func TestARecordedDrawableCallsItsLivePartOnEachReplay(t *testing.T) {
	rec := NewRecorder(32, 32)
	if rec == nil {
		t.Fatal("no recorder")
	}
	red := NewPaint()
	defer red.Delete()
	red.SetColor(0xFFFF0000)
	colour := uint32(0xFF00FF00)
	calls := 0
	live := NewCallbackDrawable(0, 0, 8, 8, func(c *Canvas) {
		calls++
		p := NewPaint()
		defer p.Delete()
		p.SetColor(colour)
		// Larger than the clip it was recorded under.
		c.DrawRect(0, 0, 32, 32, p)
	})
	if live == nil {
		t.Fatal("no callback drawable")
	}
	c := rec.Canvas()
	c.DrawRect(0, 0, 32, 32, red)
	depth := c.Save()
	c.Translate(10, 12)
	c.ClipRect(0, 0, 8, 8)
	c.DrawDrawable(live)
	c.RestoreToCount(depth)
	white := NewPaint()
	defer white.Delete()
	white.SetColor(0xFFFFFFFF)
	// Drawn after the live part: over it.
	c.DrawRect(14, 12, 16, 20, white)
	recorded := rec.FinishDrawable()
	if recorded == nil {
		t.Fatal("no recording")
	}
	if calls != 0 {
		t.Fatalf("recording called the live part %d times", calls)
	}

	s := NewRasterSurface(32, 32)
	defer s.Delete()
	at := func(x, y int) [4]byte {
		pix := make([]byte, 32*32*4)
		if !s.ReadPixelsRGBAInto(pix, 32*4) {
			t.Fatal("read failed")
		}
		i := (y*32 + x) * 4
		return [4]byte{pix[i], pix[i+1], pix[i+2], pix[i+3]}
	}
	for round, want := range [][4]byte{{0, 255, 0, 255}, {0, 0, 255, 255}} {
		if round == 1 {
			colour = 0xFF0000FF
		}
		s.Canvas().Clear(0xFF000000)
		s.Canvas().DrawDrawable(recorded)
		if calls != round+1 {
			t.Fatalf("replay %d: the live part has been called %d times", round+1, calls)
		}
		if got := at(11, 13); got != want {
			t.Errorf("replay %d: the live part at (11,13) is %v, want %v", round+1, got, want)
		}
		if got := at(15, 15); got != [4]byte{255, 255, 255, 255} {
			t.Errorf("replay %d: what was drawn after the live part is %v at (15,15), want white", round+1, got)
		}
		if got := at(19, 15); got != [4]byte{255, 0, 0, 255} {
			t.Errorf("replay %d: outside the live part's clip is %v at (19,15), want the red before it", round+1, got)
		}
		if got := at(2, 2); got != [4]byte{255, 0, 0, 255} {
			t.Errorf("replay %d: the recorded background is %v at (2,2), want red", round+1, got)
		}
	}
	recorded.Delete()
	live.Delete()
}

// Played into a recording, a recorded drawable leaves its calls there and
// its callback drawable is called at once: the picture is fixed, and needs
// neither afterwards.
func TestPlayDrawableCopiesARecordingIntoARecording(t *testing.T) {
	inner := NewRecorder(32, 32)
	red, green := NewPaint(), NewPaint()
	defer red.Delete()
	defer green.Delete()
	red.SetColor(0xFFFF0000)
	green.SetColor(0xFF00FF00)
	calls := 0
	live := NewCallbackDrawable(0, 0, 32, 32, func(c *Canvas) {
		calls++
		c.DrawRect(0, 0, 8, 8, green)
	})
	inner.Canvas().DrawRect(0, 0, 32, 32, red)
	inner.Canvas().DrawDrawable(live)
	recorded := inner.FinishDrawable()

	outer := NewRecorder(32, 32)
	outer.Canvas().PlayDrawable(recorded)
	if calls != 1 {
		t.Fatalf("the live part was called %d times while played", calls)
	}
	recorded.Delete()
	live.Delete()
	picture := outer.Finish()
	defer picture.Delete()

	s := NewRasterSurface(32, 32)
	defer s.Delete()
	s.Canvas().DrawPicture(picture, 0, 0)
	if calls != 1 {
		t.Errorf("drawing the picture called the live part")
	}
	pix := make([]byte, 32*32*4)
	if !s.ReadPixelsRGBAInto(pix, 32*4) {
		t.Fatal("read failed")
	}
	if in, out := pix[(4*32+4)*4+1], pix[(20*32+20)*4]; in != 255 || out != 255 {
		t.Errorf("green %d in the live part, red %d outside it", in, out)
	}
}

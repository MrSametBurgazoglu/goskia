package goskia

import "testing"

func TestNewRasterSurfaceLinks(t *testing.T) {
	s := NewRasterSurface(64, 64)
	if s == nil {
		t.Fatal("NewRasterSurface returned nil — link ok but surface creation failed")
	}
	t.Logf("surface created at 64x64 — cgo→libskia.a pipeline proven")
	s.Delete()
}

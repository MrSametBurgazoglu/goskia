//go:build !gl

package goskia

import "errors"

// DMABuf is a GL surface's pixels as a compositor imports them. Without the
// gl tag there is no GL surface, so there is nothing to export.
type DMABuf struct {
	FD       int
	Stride   int
	Offset   int
	Width    int
	Height   int
	Fourcc   uint32
	Modifier uint64
}

// ImageFromTexture answers the absence: this build has no GL context.
func (c *GLContext) ImageFromTexture(texture uint32, width, height int) *Image { return nil }

// IsGPU is false on a build without GL.
func (s *Surface) IsGPU() bool { return false }

// ExportDMABuf answers the absence: this build has no GL surfaces.
func (s *Surface) ExportDMABuf() (DMABuf, error) {
	return DMABuf{}, errors.New("goskia: built without gl")
}

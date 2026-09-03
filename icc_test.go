package goskia

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// A matrix/TRC display profile with the given D50-adapted primaries and a
// gamma-2.2 curve. Built by hand: the point is a profile that is certainly
// not sRGB, so the conversion has something visible to do.
func matrixTRCProfile(r, g, b [3]float64) []byte {
	s15 := func(v float64) []byte {
		var out [4]byte
		binary.BigEndian.PutUint32(out[:], uint32(int32(v*65536+0.5)))
		return out[:]
	}
	xyz := func(v [3]float64) []byte {
		out := []byte("XYZ \x00\x00\x00\x00")
		for _, c := range v {
			out = append(out, s15(c)...)
		}
		return out
	}
	curv := []byte("curv\x00\x00\x00\x00\x00\x00\x00\x01\x02\x33") // count 1, u8Fixed8 2.2
	tags := []struct {
		sig  string
		data []byte
	}{
		{"rXYZ", xyz(r)}, {"gXYZ", xyz(g)}, {"bXYZ", xyz(b)},
		{"wtpt", xyz([3]float64{0.9642, 1.0, 0.8249})},
		{"rTRC", curv}, {"gTRC", curv}, {"bTRC", curv},
	}
	header := make([]byte, 128)
	copy(header[4:], "none")
	binary.BigEndian.PutUint32(header[8:], 0x02100000)
	copy(header[12:], "mntr")
	copy(header[16:], "RGB ")
	copy(header[20:], "XYZ ")
	copy(header[36:], "acsp")
	copy(header[68:], s15(0.9642))
	copy(header[72:], s15(1.0))
	copy(header[76:], s15(0.8249))
	table := new(bytes.Buffer)
	_ = binary.Write(table, binary.BigEndian, uint32(len(tags)))
	offset := 128 + 4 + 12*len(tags)
	body := new(bytes.Buffer)
	for _, tag := range tags {
		table.WriteString(tag.sig)
		_ = binary.Write(table, binary.BigEndian, uint32(offset+body.Len()))
		_ = binary.Write(table, binary.BigEndian, uint32(len(tag.data)))
		body.Write(tag.data)
		for body.Len()%4 != 0 {
			body.WriteByte(0)
		}
	}
	out := make([]byte, 0, len(header)+table.Len()+body.Len())
	out = append(out, header...)
	out = append(out, table.Bytes()...)
	out = append(out, body.Bytes()...)
	binary.BigEndian.PutUint32(out[0:], uint32(len(out)))
	return out
}

var (
	srgbRed   = [3]float64{0.4360, 0.2225, 0.0139}
	srgbGreen = [3]float64{0.3851, 0.7169, 0.0971}
	srgbBlue  = [3]float64{0.1431, 0.0606, 0.7141}
)

func TestICCToSRGBSwapsPrimaries(t *testing.T) {
	// The "red" channel of this profile is sRGB's blue primary and vice
	// versa: a pixel stored as (255,0,0) is, in that space, sRGB blue.
	swapped := matrixTRCProfile(srgbBlue, srgbGreen, srgbRed)
	src := []byte{255, 0, 0, 255, 0, 0, 255, 128}
	dst := make([]byte, len(src))
	if got := ICCToSRGB(swapped, src, dst); got != ICCConverted {
		t.Fatalf("ICCToSRGB = %d, want converted", got)
	}
	if dst[0] > 40 || dst[2] < 215 || dst[3] != 255 {
		t.Fatalf("stored red converted to %v; the swapped profile should have made it sRGB blue", dst[:4])
	}
	if dst[4] < 215 || dst[6] > 40 || dst[7] != 128 {
		t.Fatalf("stored blue converted to %v (alpha must ride through unchanged)", dst[4:])
	}
}

func TestICCToSRGBLeavesSRGBAlone(t *testing.T) {
	srgb := matrixTRCProfile(srgbRed, srgbGreen, srgbBlue)
	src := []byte{200, 100, 50, 255}
	dst := make([]byte, 4)
	got := ICCToSRGB(srgb, src, dst)
	// A hand-built gamma-2.2 sRGB is either "approximately sRGB" (untouched)
	// or converted to within a level or two of itself; both are correct.
	if got == ICCUnparseable {
		t.Fatal("a valid matrix/TRC profile did not parse")
	}
	if got == ICCConverted {
		for i := 0; i < 3; i++ {
			if d := int(dst[i]) - int(src[i]); d > 6 || d < -6 {
				t.Fatalf("an sRGB-shaped profile moved %v to %v", src, dst)
			}
		}
	}
	if ICCToSRGB([]byte("not a profile"), src, dst) != ICCUnparseable {
		t.Fatal("garbage parsed as a profile")
	}
}

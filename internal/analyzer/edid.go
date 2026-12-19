package analyzer

import (
	"encoding/base64"
	"strings"
)

// EDID is what HardCheck needs from a monitor's EDID base block.
type EDID struct {
	Manufacturer string // three-letter PNP id, e.g. GSM
	Name         string // from the 0xFC descriptor
	MinV, MaxV   int    // vertical refresh range from the 0xFD descriptor, Hz
	NativeW      int    // preferred timing (first detailed timing descriptor)
	NativeH      int
	NativeHz     int
}

// ParseEDID decodes a base64 EDID base block (128 bytes). It returns false
// for anything that is not a valid EDID header.
func ParseEDID(b64 string) (EDID, bool) {
	b64 = strings.TrimSpace(b64)
	if b64 == "" {
		return EDID{}, false
	}
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		if b, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(b64, "=")); err != nil {
			return EDID{}, false
		}
	}
	if len(b) < 128 || b[0] != 0 || b[1] != 0xFF || b[7] != 0 {
		return EDID{}, false
	}

	e := EDID{Manufacturer: string([]byte{
		((b[8] >> 2) & 31) + 64,
		(((b[8] & 3) << 3) | (b[9] >> 5)) + 64,
		(b[9] & 31) + 64,
	})}
	for _, o := range []int{54, 72, 90, 108} {
		d := b[o : o+18]
		if d[0] != 0 || d[1] != 0 { // detailed timing descriptor
			if e.NativeW != 0 {
				continue
			}
			pixelClock := (int(d[0]) | int(d[1])<<8) * 10_000
			ha := int(d[2]) | int(d[4]&0xF0)<<4
			hb := int(d[3]) | int(d[4]&0x0F)<<8
			va := int(d[5]) | int(d[7]&0xF0)<<4
			vb := int(d[6]) | int(d[7]&0x0F)<<8
			if ha > 0 && va > 0 {
				e.NativeW, e.NativeH = ha, va
				e.NativeHz = int(float64(pixelClock)/float64((ha+hb)*(va+vb)) + 0.5)
			}
			continue
		}
		switch d[3] {
		case 0xFC: // monitor name
			name := d[5:18]
			if i := strings.IndexByte(string(name), 0x0A); i >= 0 {
				name = name[:i]
			}
			e.Name = strings.TrimSpace(string(name))
		case 0xFD: // range limits; byte 4 holds +255 offsets for high rates
			e.MinV, e.MaxV = int(d[5]), int(d[6])
			if d[4]&3 == 3 {
				e.MinV += 255
			}
			if d[4]&2 != 0 {
				e.MaxV += 255
			}
		}
	}
	return e, true
}

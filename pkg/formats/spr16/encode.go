package spr16

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/formats/pal"
)

// EncodeA writes the leading palette when present and splits runs at the count limit.
func EncodeA(s *SpriteA) ([]byte, error) {
	if s == nil {
		return nil, fmt.Errorf("spr16: nil sheet")
	}
	if len(s.Frames) > maxFrameCount {
		return nil, fmt.Errorf("spr16: %d frames exceed %d", len(s.Frames), maxFrameCount)
	}
	if len(s.Palette) > pal.EntryCount {
		return nil, fmt.Errorf("spr16: %d colours exceed %d", len(s.Palette), pal.EntryCount)
	}
	var out []byte
	if s.Palette != nil {
		out = pal.EncodeEntries(s.Palette)
	}
	le := binary.LittleEndian
	for i, f := range s.Frames {
		if f.Width < 0 || f.Width > maxDimension || f.Height < 0 || f.Height > maxDimension || len(f.Pixels) != f.Width*f.Height {
			return nil, fmt.Errorf("spr16: frame %d has %d pixels for %dx%d", i, len(f.Pixels), f.Width, f.Height)
		}
		out = le.AppendUint32(out, uint32(f.Width))
		out = le.AppendUint32(out, uint32(f.Height))
		at := len(out)
		out = le.AppendUint32(out, 0)
		for rest := f.Pixels; len(rest) > 0; {
			n := 1
			for n < len(rest) && n < countMaskA && rest[n].Painted == rest[0].Painted {
				n++
			}
			if !rest[0].Painted {
				out = le.AppendUint16(out, opSkipA<<opShiftA|uint16(n))
			} else {
				out = le.AppendUint16(out, uint16(n))
				for _, p := range rest[:n] {
					if p.Level >= levels {
						return nil, fmt.Errorf("spr16: frame %d level %d exceeds %d", i, p.Level, levels-1)
					}
					out = le.AppendUint16(out, uint16(p.Index)<<1|uint16(p.Level)<<9)
				}
			}
			rest = rest[n:]
		}
		size := len(out) - at - 4
		if size > maxDataSize {
			return nil, fmt.Errorf("spr16: frame %d block of %d bytes exceeds %d", i, size, maxDataSize)
		}
		le.PutUint32(out[at:], uint32(size))
		if len(out)+trailerSize > maxStreamSize {
			return nil, fmt.Errorf("spr16: %d bytes exceed %d", len(out)+trailerSize, maxStreamSize)
		}
	}
	return le.AppendUint32(out, uint32(len(s.Frames))), nil
}

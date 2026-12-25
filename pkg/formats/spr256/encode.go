package spr256

import (
	"encoding/binary"
	"fmt"
	"math"
)

// paletteEntrySize is the bytes one palette entry occupies: [B, G, R, 0].
// maxPaletteEntries is how many entries fit the fixed 1024-byte block.
const (
	paletteEntrySize  = 4
	maxPaletteEntries = paletteSize / paletteEntrySize
)

// Encode writes s as the .256 stream Decode reads: the optional leading
// 1024-byte palette, one frame record per frame, and the 4-byte trailer. The
// palette is written only when s.HasPalette is set, with [B, G, R, 0] entries
// and every entry past len(s.Palette) zero. The trailer carries the frame
// count and bit 31 iff HasPalette. Malformed input yields an error and no
// bytes, never a panic.
func Encode(s *Sprite) ([]byte, error) {
	if s == nil {
		return nil, fmt.Errorf("spr256: nil sprite")
	}
	if len(s.Palette) > maxPaletteEntries {
		return nil, fmt.Errorf("spr256: palette has %d entries, want at most %d", len(s.Palette), maxPaletteEntries)
	}
	if uint64(len(s.Frames)) > frameCountMask {
		return nil, fmt.Errorf("spr256: %d frames do not fit the 31-bit frame count", len(s.Frames))
	}
	for i, f := range s.Frames {
		if err := validateFrame(i, f); err != nil {
			return nil, err
		}
	}

	trailer := uint32(len(s.Frames))
	var out []byte
	if s.HasPalette {
		palette := make([]byte, paletteSize)
		for i, c := range s.Palette {
			e := palette[i*paletteEntrySize:]
			e[0], e[1], e[2] = c.B, c.G, c.R
			// e[3] is the entry's reserved byte and stays zero.
		}
		out = append(out, palette...)
		trailer |= hasPaletteBit
	}
	for i, f := range s.Frames {
		block := rle256(f)
		if uint64(len(block)) > math.MaxUint32 {
			return nil, fmt.Errorf("spr256: frame %d %dx%d packs to %d bytes, more than the %d a frame record can state", i, f.Width, f.Height, len(block), uint32(math.MaxUint32))
		}
		out = binary.LittleEndian.AppendUint32(out, uint32(f.Width))
		out = binary.LittleEndian.AppendUint32(out, uint32(f.Height))
		out = binary.LittleEndian.AppendUint32(out, uint32(len(block)))
		out = append(out, block...)
	}
	return binary.LittleEndian.AppendUint32(out, trailer), nil
}

// validateFrame refuses a frame Encode cannot write: a negative or u32-sized
// dimension, an unaddressable pixel count, or a non-nil Pixels whose length
// disagrees with the grid. A nil Pixels is the wholly transparent grid.
func validateFrame(i int, f Frame) error {
	if f.Width < 0 || f.Height < 0 {
		return fmt.Errorf("spr256: frame %d is %dx%d; dimensions cannot be negative", i, f.Width, f.Height)
	}
	if uint64(f.Width) > 0xFFFFFFFF || uint64(f.Height) > 0xFFFFFFFF {
		return fmt.Errorf("spr256: frame %d is %dx%d; dimensions do not fit u32", i, f.Width, f.Height)
	}
	count := uint64(f.Width) * uint64(f.Height)
	if count > uint64(maxInt) {
		return fmt.Errorf("spr256: frame %d %dx%d exceeds the addressable pixel limit", i, f.Width, f.Height)
	}
	if f.Pixels != nil && uint64(len(f.Pixels)) != count {
		return fmt.Errorf("spr256: frame %d carries %d pixels, want %d for a %dx%d grid", i, len(f.Pixels), count, f.Width, f.Height)
	}
	return nil
}

// rle256 encodes one frame's grid as the RLE program the format defines.
//
// Two choices are this encoder's, both legal under the grammar: a row that is
// wholly transparent joins its neighbours in one blank-rows token (0x40); and a
// row's trailing transparent pixels are emitted as a transparent skip rather
// than dropped, because a row's tokens must sum to exactly width. A run longer
// than 63 is split across several controls, since the count is six bits.
//
// An empty grid still closes its rows: no rows encode as no bytes, while zero
// width with some rows encodes one blank-rows token covering them, because the
// program must yield exactly height rows and a row of no pixels is transparent.
func rle256(f Frame) []byte {
	if f.Height <= 0 {
		return nil
	}

	var out []byte
	for row := 0; row < f.Height; {
		if !blankRow256(f, row) {
			out = append(out, rleRow256(f, row)...)
			row++
			continue
		}
		n := 1
		for row+n < f.Height && blankRow256(f, row+n) {
			n++
		}
		row += n
		for n > 0 {
			k := min(n, rleCountMask)
			out = append(out, rleBlankRows|byte(k))
			n -= k
		}
	}
	return out
}

// rleRow256 encodes one row as alternating opaque and transparent runs, each
// split to fit a control byte's six-bit count.
func rleRow256(f Frame, row int) []byte {
	var out []byte
	for col := 0; col < f.Width; {
		opaque := pixel256(f, row, col).Opaque
		n := 1
		for col+n < f.Width && pixel256(f, row, col+n).Opaque == opaque {
			n++
		}
		for n > 0 {
			k := min(n, rleCountMask)
			if opaque {
				out = append(out, rleLiteral|byte(k))
				for i := 0; i < k; i++ {
					out = append(out, pixel256(f, row, col+i).Index)
				}
			} else {
				out = append(out, rleTransparent|byte(k))
			}
			col += k
			n -= k
		}
	}
	return out
}

// blankRow256 reports whether every pixel of a row is transparent.
func blankRow256(f Frame, row int) bool {
	for col := 0; col < f.Width; col++ {
		if pixel256(f, row, col).Opaque {
			return false
		}
	}
	return true
}

// pixel256 reads one grid cell; a nil Pixels is the wholly transparent grid.
func pixel256(f Frame, row, col int) Pixel {
	if f.Pixels == nil {
		return Pixel{}
	}
	return f.Pixels[row*f.Width+col]
}

// OpaquePixel is an opaque cell painted with palette index idx; index 0 is a
// legitimate opaque pixel, transparency being structural.
func OpaquePixel(idx uint8) Pixel { return Pixel{Index: idx, Opaque: true} }

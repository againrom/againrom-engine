package spr256

import (
	"encoding/binary"
	"fmt"
	"io"

	"againrom/pkg/formats/pal"
)

// Layout constants for the ROM1 .256 sprite (little-endian). See the package doc
// and docs/story/1_100/0002-sprites-256/spec.md for the byte-level format.
const (
	trailerSize     = 4    // [31-bit frameCount][bit31 = has-palette]
	paletteSize     = 1024 // 256 entries x 4 bytes [B, G, R, reserved]
	frameHeaderSize = 12   // [u32 width][u32 height][u32 dataSize]

	frameCountMask = 0x7FFFFFFF // trailer & this == frame count
	hasPaletteBit  = 0x80000000 // trailer & this == has-palette flag

	// RLE control byte: [2-bit class | 6-bit count].
	rleClassMask   = 0xC0
	rleCountMask   = 0x3F
	rleLiteral     = 0x00 // next N bytes are opaque palette indices
	rleBlankRows   = 0x40 // N fully-transparent rows (row boundary only)
	rleTransparent = 0x80 // N transparent pixels (0xC0 aliases this)
)

// maxInt is the largest value representable by an int on this platform. A frame
// pixel count exceeding it cannot be allocated and is rejected before any make,
// so a crafted near-2^32 width/height pair is an atomic error, not a panic.
const maxInt = int(^uint(0) >> 1)

// Color is one palette entry: pal.Color, the one reading of the
// [B, G, R, reserved] layout.
type Color = pal.Color

// Pixel is one decoded grid cell. A transparent cell is the zero value
// (Opaque == false); Index is meaningful only when Opaque is true. Transparency
// is structural — carried by the RLE opcodes, not by palette index 0 — so an
// opaque pixel may legitimately carry index 0.
type Pixel struct {
	Index  uint8
	Opaque bool
}

// Frame is one decoded image: a Width x Height grid in row-major order. Pixels
// has exactly Width*Height elements (empty for a zero-area frame).
type Frame struct {
	Width  int
	Height int
	Pixels []Pixel
}

// Sprite is a decoded .256 stream: its frames in stream order, and its palette
// when the stream carries one. HasPalette reflects the trailer's bit 31; Palette
// holds 256 RGB colors when HasPalette is true and is nil otherwise. Palette
// entry 0 is the reserved transparent/background key, returned verbatim.
type Sprite struct {
	HasPalette bool
	Palette    []Color
	Frames     []Frame
}

// Sheet is a .256 stream whose frames are found but not decoded: the palette
// and the place of each frame, read from the headers alone.
type Sheet struct {
	HasPalette bool
	Palette    []Color

	src    source
	places []place
}

// source is a stream: its bytes in memory, or a reader of its parts.
type source struct {
	data []byte
	r    io.ReaderAt
	size int64
}

// part is the n bytes at at, which the caller only reads: a slice of the
// stream in memory, or a new one read for the call.
func (s source) part(at int64, n int) ([]byte, error) {
	if s.r == nil {
		return s.data[at : at+int64(n)], nil
	}
	b := make([]byte, n)
	if got, err := s.r.ReadAt(b, at); got < n {
		if err == nil || err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return b, nil
}

// place is one frame's header and where its RLE block stands in the stream.
type place struct {
	width, height uint32
	start, size   int
}

// Open is OpenAt of a stream in memory. The sheet keeps data, which must not
// change after.
func Open(data []byte) (*Sheet, error) {
	return open(source{data: data, size: int64(len(data))})
}

// OpenAt finds the frames of the .256 sprite stream of size bytes under r. It
// reads the 4-byte trailer, takes frameCount = trailer & 0x7FFFFFFF and
// hasPalette = trailer & 0x80000000, reads the leading 1024-byte palette iff
// hasPalette, and exactly frameCount frame headers from the frame region
// (offset 1024 with a palette, else 0). It reads nothing else; the sheet keeps
// r and reads a frame's block when the frame is asked for.
func OpenAt(r io.ReaderAt, size int64) (*Sheet, error) {
	return open(source{r: r, size: size})
}

func open(src source) (*Sheet, error) {
	if src.size < trailerSize {
		return nil, fmt.Errorf("spr256: stream too small: %d bytes", src.size)
	}

	// The trailer is the last 4 bytes (the loader seeks to it first). Its low 31
	// bits are the frame count; bit 31 is the has-palette flag.
	tail, err := src.part(src.size-trailerSize, trailerSize)
	if err != nil {
		return nil, fmt.Errorf("spr256: trailer: %w", err)
	}
	trailer := binary.LittleEndian.Uint32(tail)
	frameCount := int(trailer & frameCountMask)
	s := &Sheet{HasPalette: trailer&hasPaletteBit != 0, src: src}

	// Frame region: [cursor, trailerStart). The palette, when present, occupies
	// the leading 1024 bytes.
	cursor := 0
	if s.HasPalette {
		if src.size < paletteSize+trailerSize {
			return nil, fmt.Errorf("spr256: has-palette stream too small: %d bytes", src.size)
		}
		table, err := src.part(0, paletteSize)
		if err != nil {
			return nil, fmt.Errorf("spr256: palette: %w", err)
		}
		s.Palette = pal.Entries(table)
		cursor = paletteSize
	}
	trailerStart := int(src.size) - trailerSize

	// Read exactly frameCount records. A standard sprite's last record ends at
	// trailerStart; a Bucket-B sprite leaves an appended section between the last
	// frame and the trailer, which is intentionally left unread. Every record
	// holds a header, so a count the frame region cannot seat is refused before
	// any slice is sized from it.
	if frameCount > (trailerStart-cursor)/frameHeaderSize {
		return nil, fmt.Errorf("spr256: %d frames do not fit the %d-byte frame region", frameCount, trailerStart-cursor)
	}
	s.places = make([]place, 0, frameCount)
	for i := 0; i < frameCount; i++ {
		if int64(cursor)+frameHeaderSize > int64(trailerStart) {
			return nil, fmt.Errorf("spr256: frame %d header does not fit before the trailer", i)
		}
		header, err := src.part(int64(cursor), frameHeaderSize)
		if err != nil {
			return nil, fmt.Errorf("spr256: frame %d header: %w", i, err)
		}
		p := place{width: binary.LittleEndian.Uint32(header), height: binary.LittleEndian.Uint32(header[4:]), start: cursor + frameHeaderSize}
		dataSize := binary.LittleEndian.Uint32(header[8:])
		if int64(p.start)+int64(dataSize) > int64(trailerStart) {
			return nil, fmt.Errorf("spr256: frame %d block (%d bytes) does not fit before the trailer", i, dataSize)
		}
		p.size = int(dataSize)
		s.places = append(s.places, p)
		cursor = p.start + p.size
	}
	return s, nil
}

// Len is the number of frames.
func (s *Sheet) Len() int { return len(s.places) }

// Size is the width and height frame i's header states.
func (s *Sheet) Size(i int) (width, height int) {
	return int(s.places[i].width), int(s.places[i].height)
}

// Frame reads and decodes frame i onto its width x height grid.
func (s *Sheet) Frame(i int) (Frame, error) {
	p := s.places[i]
	block, err := s.src.part(int64(p.start), p.size)
	if err != nil {
		return Frame{}, fmt.Errorf("spr256: frame %d: %w", i, err)
	}
	frame, err := decodeFrame(p.width, p.height, block)
	if err != nil {
		return Frame{}, fmt.Errorf("spr256: frame %d: %w", i, err)
	}
	return frame, nil
}

// Decode opens a .256 sprite stream and decodes every frame. Malformed input
// yields a non-nil error and a nil *Sprite, never a panic or a partial result.
func Decode(data []byte) (*Sprite, error) {
	s, err := Open(data)
	if err != nil {
		return nil, err
	}
	frames := make([]Frame, s.Len())
	for i := range frames {
		if frames[i], err = s.Frame(i); err != nil {
			return nil, err
		}
	}
	return &Sprite{HasPalette: s.HasPalette, Palette: s.Palette, Frames: frames}, nil
}

// decodeFrame decodes one RLE block onto a width x height grid. The cursor moves
// left->right and wraps to the next row when the column reaches width; the grid
// starts fully transparent (the Pixel zero value), so only literal runs write.
// The block must tile the grid exactly (every row filled to width, exactly
// height rows, no leftover byte); any deviation is an atomic error.
func decodeFrame(width, height uint32, block []byte) (Frame, error) {
	// width*height cannot overflow uint64 (two uint32 factors). A count that does
	// not fit an int cannot be allocated, so reject it before make (never panic).
	w := uint64(width)
	pixelCount := w * uint64(height)
	if pixelCount > uint64(maxInt) {
		return Frame{}, fmt.Errorf("frame %dx%d exceeds the addressable pixel limit", width, height)
	}
	grid := make([]Pixel, int(pixelCount))

	var pos, col, rows uint64 // linear cursor, current column, completed rows
	bi := 0
	for bi < len(block) {
		c := block[bi]
		bi++
		count := uint64(c & rleCountMask)
		switch c & rleClassMask {
		case rleLiteral:
			// The next count bytes are opaque palette indices, one pixel each.
			if bi+int(count) > len(block) {
				return Frame{}, fmt.Errorf("literal run of %d overruns its %d-byte block", count, len(block))
			}
			for k := uint64(0); k < count; k++ {
				if w == 0 || pos >= pixelCount {
					return Frame{}, fmt.Errorf("literal pixel advances the cursor past the %dx%d grid", width, height)
				}
				grid[pos] = Pixel{Index: block[bi], Opaque: true}
				bi++
				pos++
				col++
				if col == w {
					col = 0
					rows++
				}
			}
		case rleBlankRows:
			if count == 0 {
				continue // no-op
			}
			// N fully-transparent rows, emitted whole at a row boundary.
			if col != 0 {
				return Frame{}, fmt.Errorf("blank-row op not at a row boundary (column %d)", col)
			}
			if rows+count > uint64(height) {
				return Frame{}, fmt.Errorf("blank-row op overruns the %d-row grid", height)
			}
			rows += count
			pos += count * w // == rows*width; stays within pixelCount
		default:
			// 0x80 and 0xC0 alike: a transparent skip of N pixels (0xC0 is a
			// decode-time alias of 0x80 in the shipped loader's shared branch).
			for k := uint64(0); k < count; k++ {
				if w == 0 || pos >= pixelCount {
					return Frame{}, fmt.Errorf("transparent skip advances the cursor past the %dx%d grid", width, height)
				}
				pos++
				col++
				if col == w {
					col = 0
					rows++
				}
			}
		}
	}

	// Exact tiling: every row filled to width (col back to 0) and exactly height
	// rows produced. These force pos == pixelCount.
	if col != 0 || rows != uint64(height) {
		return Frame{}, fmt.Errorf("RLE block does not tile the %dx%d grid (%d rows, column %d)", width, height, rows, col)
	}

	return Frame{Width: int(width), Height: int(height), Pixels: grid}, nil
}

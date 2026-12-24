package mod

import (
	"bytes"
	"image"
	"image/png"
)

// maxInflate is the most bytes one byte of a PNG's packed pixels unpacks to.
const maxInflate = 1032

// DecodePNG is the one reader of a PNG a mod carries. A small file can state a
// size that takes all memory, so it refuses in words a file too short to hold
// the pixels it states, which no reader could open; any other error says that
// b is no PNG.
func DecodePNG(b []byte) (image.Image, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	// The header DecodeConfig accepted states the bits of a sample and the
	// colour type at these places; each row has a filter byte before it.
	samples := [7]int64{0: 1, 2: 3, 3: 1, 4: 2, 6: 4}
	row := (int64(cfg.Width)*int64(b[24])*samples[b[25]]+7)/8 + 1
	if row > int64(len(b))*maxInflate/int64(cfg.Height) {
		return nil, refuseWords("picturelarge", "the picture is %dx%d pixels and the file is too small to hold them", cfg.Width, cfg.Height)
	}
	return png.Decode(bytes.NewReader(b))
}

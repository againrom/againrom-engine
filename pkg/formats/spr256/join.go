package spr256

import (
	"fmt"
	"math"
	"slices"

	"againrom/pkg/formats/pal"
)

// AppendFrames is the .256 stream sheet with the frames of the stream body
// from the first-th on after its own, each pixel's index i written as index[i].
// A sheet of another count than own, or a body without those frames, is
// refused.
func AppendFrames(sheet []byte, own int, body []byte, first int, index [pal.EntryCount]uint8) ([]byte, error) {
	s, err := Decode(sheet)
	if err != nil {
		return nil, err
	}
	b, err := Decode(body)
	if err != nil {
		return nil, err
	}
	if len(s.Frames) != own || first < 0 || first >= len(b.Frames) {
		return nil, fmt.Errorf("spr256: %d frames, want %d, and frames from %d of %d", len(s.Frames), own, first, len(b.Frames))
	}
	for _, f := range b.Frames[first:] {
		f.Pixels = slices.Clone(f.Pixels)
		for i := range f.Pixels {
			f.Pixels[i].Index = index[f.Pixels[i].Index]
		}
		s.Frames = append(s.Frames, f)
	}
	return Encode(s)
}

// NearestEntries is for each entry of from the entry of to nearest to it, the
// lowest of equals.
func NearestEntries(from, to pal.Table) (near [pal.EntryCount]uint8) {
	for i, a := range from {
		best := math.MaxInt
		for k, b := range to {
			r, g, bl := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
			if d := r*r + g*g + bl*bl; d < best {
				near[i], best = uint8(k), d
			}
		}
	}
	return near
}

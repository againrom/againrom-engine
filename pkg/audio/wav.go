package audio

import (
	"encoding/binary"
	"math"
)

// Sample is decoded mono PCM at a stated rate: the playable form of one slot
// (spec Terms). PCM holds one signed 16-bit value per frame regardless of the
// bit depth or channel count the source file carried — the decoder is the only
// place that width and channel count are visible at all, so everything past
// it in this package, and everything in pkg/ui and pkg/game beyond it,
// handles one shape.
type Sample struct {
	Rate int
	PCM  []int16
}

// DecodeWAV is DecodeTrackWAV with the two channels of each frame averaged into
// mono signed-16 PCM.
func DecodeWAV(b []byte, rate int) (Sample, error) {
	t, err := DecodeTrackWAV(b, rate)
	if err != nil {
		return Sample{}, err
	}
	pcm := make([]int16, t.Frames())
	for i := range pcm {
		l := int16(binary.LittleEndian.Uint16(t.StereoPCM[4*i:]))
		r := int16(binary.LittleEndian.Uint16(t.StereoPCM[4*i+2:]))
		pcm[i] = int16((int32(l) + int32(r)) / 2)
	}
	return Sample{Rate: rate, PCM: pcm}, nil
}

// resampledFrames is the output length for n input frames, in int64.
func resampledFrames(n, from, to int) int64 {
	if int64(n) > math.MaxInt64/int64(to) {
		return -1
	}
	return int64(n) * int64(to) / int64(from)
}

// sourceFrame is the input frame output frame i takes, in int64.
func sourceFrame(i, from, to int) int {
	return int(int64(i) * int64(from) / int64(to))
}

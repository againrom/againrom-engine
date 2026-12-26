package audio

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/formats/wav"
)

// Track is decoded, device-rate stereo PCM. StereoPCM is interleaved signed
// 16-bit little-endian data: left, right, left, right. Unlike Sample, Track
// preserves the two source channels. Music is streamed through a retained
// player and has no positional down-mix.
type Track struct {
	Rate      int
	StereoPCM []byte
}

// Frames reports the number of complete stereo frames in the track.
func (t Track) Frames() int { return len(t.StereoPCM) / 4 }

// DecodeTrackWAV decodes an uncompressed mono or stereo PCM WAV through
// wav.Parse into interleaved 16-bit stereo at rate, the caller's device rate.
// Mono is duplicated; stereo keeps left and right distinct; a partial final
// frame is not decoded. Resampling is nearest neighbour in exact integer
// arithmetic. A non-positive rate is refused.
func DecodeTrackWAV(b []byte, rate int) (Track, error) {
	if rate <= 0 {
		return Track{}, fmt.Errorf("audio: target rate %d, want a positive rate", rate)
	}
	p, err := wav.Parse(b)
	if err != nil {
		return Track{}, err
	}
	frames := p.Frames()
	const maxStereoBytes = 256 << 20
	count := resampledFrames(frames, p.Rate, rate)
	if count == 0 {
		return Track{}, fmt.Errorf("audio: no complete frame at %d Hz", rate)
	}
	if count < 0 || count > maxStereoBytes/4 {
		return Track{}, fmt.Errorf("audio: decoded track exceeds %d bytes at %d Hz", maxStereoBytes, rate)
	}
	if p.Channels == 2 && p.BitsPerSample == 16 && p.Rate == rate {
		// The shipped MUSIC.RES population takes this identity path. Retaining
		// the data slice avoids a second roughly track-sized allocation.
		return Track{Rate: rate, StereoPCM: p.Data[:frames*4]}, nil
	}
	outFrames := int(count)
	out := make([]byte, outFrames*4)
	for i := 0; i < outFrames; i++ {
		from := sourceFrame(i, p.Rate, rate)
		binary.LittleEndian.PutUint16(out[4*i:], uint16(p.Sample(from, 0)))
		binary.LittleEndian.PutUint16(out[4*i+2:], uint16(p.Sample(from, 1)))
	}
	return Track{Rate: rate, StereoPCM: out}, nil
}

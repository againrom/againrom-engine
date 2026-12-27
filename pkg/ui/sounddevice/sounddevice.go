// Package sounddevice opens the system's sound device: the one place that does,
// for the game's output and for the starter's click. The library allows one
// device to a process.
package sounddevice

import (
	"github.com/ebitengine/oto/v3"

	"againrom/pkg/audio"
)

// Device is the open device. Its streams are 16-bit stereo at audio.DeviceRate.
type Device struct{ *oto.Context }

// Open opens the device and waits until it is ready, so a caller opens it
// beside its window. The zero Device means that nothing was opened.
func Open() (Device, error) {
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate: audio.DeviceRate, ChannelCount: 2, Format: oto.FormatSignedInt16LE})
	if err != nil {
		return Device{}, err
	}
	<-ready
	return Device{ctx}, ctx.Err()
}

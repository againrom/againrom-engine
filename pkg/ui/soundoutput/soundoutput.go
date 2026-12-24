// Package soundoutput asks the system whether it lists a device to play sound
// on. It imports no window or audio library, so each platform's reading builds
// and vets on its own.
package soundoutput

// Present reports whether the system lists an output device: Windows its wave
// devices, macOS its default output. Another platform, or a system that does
// not answer, reads as present.
func Present() bool { return present() }

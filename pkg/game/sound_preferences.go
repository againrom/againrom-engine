package game

import "againrom/pkg/audio"

// These local master controls are authored preferences, not ROM1 registry
// names. Independent channel percentages are stored by sound_channels.go.
const soundEnabledKey = "SoundEnabled"

var (
	soundEnabledOption = optionInt{soundEnabledKey, 0, 1}
	masterVolumeOption = optionInt{"MasterVolume", 0, audio.MasterUnit}
)

// SoundOptions overlays valid saved values on the caller's defaults. Reading
// never creates or repairs a file. A malformed field leaves its own default
// intact without discarding the other field.
func (s OptionsStore) SoundOptions(fallback SoundOptions) (SoundOptions, error) {
	m, err := s.readAll()
	if err != nil {
		return fallback, err
	}
	switch m[soundEnabledKey] {
	case "0":
		fallback.Enabled = false
	case "1":
		fallback.Enabled = true
	}
	if volume, ok := masterVolumeOption.read(m); ok {
		fallback.Volume = volume
	}
	return fallback, nil
}

// SetSoundOptions writes both fields together and retains every other key.
// An unreadable existing store is an error, not permission to replace its
// other preferences with an empty map.
func (s OptionsStore) SetSoundOptions(sound SoundOptions) error {
	return s.setInts(soundEnabledOption.at(boolOption(sound.Enabled)), masterVolumeOption.at(sound.Volume))
}

package game

import (
	"fmt"

	"againrom/pkg/audio"
	"againrom/pkg/ui"
)

var soundChannelOptions = [...]optionInt{
	{"MusicVolume", 0, audio.MasterUnit}, {"EffectsVolume", 0, audio.MasterUnit}, {"SpeechVolume", 0, audio.MasterUnit}}
var soundChannelVolumes = startChannelVolumes()

// startChannelVolumes are the three channels of a profile that stores none:
// -700 hundredths of a decibel (VIDEO-SFX-060, ANIM-128, MENU-308,
// R2-ENGINE-339) as a share of full amplitude.
func startChannelVolumes() audio.ChannelVolumes {
	const start = 45 // 10^(-7/20) of audio.MasterUnit
	return audio.ChannelVolumes{start, start, start}
}

// SetSoundChannelVolumes supplies startup preferences before devices open,
// just like SetSoundOptions supplies the master settings.
func SetSoundChannelVolumes(volumes audio.ChannelVolumes) {
	if volumes.Valid() {
		soundChannelVolumes = volumes
	}
}

func (s OptionsStore) SoundChannelVolumes() (audio.ChannelVolumes, error) {
	volumes := startChannelVolumes()
	values, err := s.readAll()
	if err != nil {
		return volumes, err
	}
	for channel, option := range soundChannelOptions {
		if volume, ok := option.read(values); ok {
			volumes[channel] = volume
		}
	}
	return volumes, nil
}

func (s OptionsStore) SetSoundChannelVolumes(volumes audio.ChannelVolumes) error {
	var set [len(soundChannelOptions)]optionValue
	for channel, option := range soundChannelOptions {
		set[channel] = option.at(volumes[channel])
	}
	return s.setInts(set[:]...)
}

func (f *FrontEnd) setSoundChannel(channel audio.Channel, volume int) error {
	if channel >= audio.ChannelCount || volume < 0 || volume > audio.MasterUnit {
		return fmt.Errorf("invalid sound channel %d volume %d", channel, volume)
	}
	volumes := f.SoundChannels
	volumes[channel] = volume
	if f.Options.Path != "" {
		if err := f.Options.SetSoundChannelVolumes(volumes); err != nil {
			return err
		}
	}
	f.SoundChannels = volumes
	f.applySoundSettings()
	return nil
}

func (f *FrontEnd) applySoundSettings() {
	master := audio.Settings{Master: f.Sound.Volume, Muted: !f.Sound.Enabled}
	if setter, ok := f.SoundPlayer.(gameMenuAudioSetter); ok {
		setter.SetSettings(f.SoundChannels.Settings(audio.EffectsChannel, master))
	}
	if setter, ok := f.speech.player.(gameMenuAudioSetter); ok {
		setter.SetSettings(f.SoundChannels.Settings(audio.SpeechChannel, master))
	}
	if f.MusicPlayer != nil {
		f.MusicPlayer.SetSettings(f.SoundChannels.Settings(audio.MusicChannel, master))
	}
	if f.AmbientPlayer != nil {
		f.AmbientPlayer.SetSettings(f.SoundChannels.Settings(audio.EffectsChannel, master))
	}
	if f.CutsceneAudioPlayer != nil {
		f.CutsceneAudioPlayer.SetSettings(master)
	}
}

func (f *FrontEnd) wireSoundOptions(a *ui.App) {
	controls := ui.SoundOptionControls{
		Read: func() audio.ChannelVolumes { return f.SoundChannels }, Write: f.setSoundChannel,
		ReadAcknowledgments: func() bool { return !f.speech.acknowledgmentsOff }, WriteAcknowledgments: f.setAcknowledgments,
		Words: ui.DefaultSoundOptionWords(),
	}
	if f.Archives != nil {
		table := LoadTextTable(f.Archives.Containers, DialogsTextPath, f.textCode())
		table.Overlay(map[int]*string{7: &controls.Words.Title, 0: &controls.Words.OK,
			16: &controls.Words.Labels[audio.MusicChannel], 17: &controls.Words.Labels[audio.EffectsChannel],
			18: &controls.Words.Labels[audio.SpeechChannel], 165: &controls.Words.Acknowledgments,
			143: &controls.Words.Tracks, 9: &controls.Words.RandomOrder, 12: &controls.Words.Play, 14: &controls.Words.Stop})
	}
	f.wireMusicPreferences(&controls)
	a.SetSoundOptionControls(controls)
}

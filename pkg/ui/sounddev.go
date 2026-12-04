package ui

import (
	"fmt"
	"sync"
	"testing"

	ebitenaudio "github.com/hajimehoshi/ebiten/v2/audio"

	"againrom/pkg/audio"
)

// Ebitengine permits one context per process. All independently adjustable
// devices share that context, but retain their own settings and voices.
var (
	audioContextOnce sync.Once
	audioContext     deviceOutput
	audioContextErr  error
)

type soundVoicePlayer interface {
	Play()
	IsPlaying() bool
	SetVolume(float64)
	Volume() float64
	Close() error
}

// deviceShell is what every retained output device keeps: the process-wide
// context, one lock and the settings. The stream each device plays is its own.
type deviceShell struct {
	ctx deviceOutput
	mu  sync.Mutex
	st  audio.Settings
}

// attach takes the process-wide context, which opens once.
func (s *deviceShell) attach() error {
	ctx, err := openAudioContext()
	if err != nil {
		return err
	}
	s.ctx = ctx
	return nil
}

// open attaches the context and stores the settings.
func (s *deviceShell) open(st audio.Settings) error {
	if err := s.attach(); err != nil {
		return err
	}
	s.st = st
	return nil
}

// gain is the volume the settings give a retained stream.
func (s *deviceShell) gain() float64 { return musicVolume(s.st) }

// retune stores the settings and lets the device apply them to its own
// streams, all under the device lock.
func (s *deviceShell) retune(st audio.Settings, apply func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st = st
	apply()
}

type device struct {
	deviceShell
	newPlayer func([]byte) soundVoicePlayer
	voices    map[*deviceVoice]struct{}
}

// SetSettings updates current voices without restarting or seeking them.
func (d *device) SetSettings(st audio.Settings) {
	if d == nil {
		return
	}
	d.retune(st, func() {
		d.pruneLocked()
		for voice := range d.voices {
			voice.player.SetVolume(d.gain())
		}
	})
}

func OpenAudio(st audio.Settings) (audio.Player, error) {
	d := &device{}
	if err := d.open(st); err != nil {
		return nil, err
	}
	d.newPlayer = func(buf []byte) soundVoicePlayer {
		return newDevicePlayer(d.ctx.NewPlayerFromBytes(buf))
	}
	return d, nil
}

// readingDeviceSelected reports whether the process reads its players with
// the reading device: only a test process that plays silently. A shipped
// program is never a test process and always opens the Ebitengine context.
func readingDeviceSelected(testProcess bool, level float64) bool {
	return testProcess && level == 0
}

func openAudioContext() (deviceOutput, error) {
	audioContextOnce.Do(func() {
		if readingDeviceSelected(testing.Testing(), deviceOutputLevel) {
			audioContext = newReadingDevice(audio.DeviceRate)
			return
		}
		defer func() {
			if r := recover(); r != nil {
				audioContextErr = fmt.Errorf("audio: opening the device: %v", r)
			}
		}()
		audioContext = ebitenOutput{ctx: ebitenaudio.NewContext(audio.DeviceRate)}
	})
	if audioContextErr != nil {
		return nil, audioContextErr
	}
	if audioContext == nil {
		return nil, fmt.Errorf("audio: opening the device returned no context")
	}
	return audioContext, nil
}

func (d *device) Play(sample audio.Sample, placement audio.Placement) {
	_ = d.StartVoice(sample, placement)
}

// Placement is mixed once at full gain. Device gain remains adjustable on the
// retained player. Muted voices keep their playback position, as music does.
func (d *device) StartVoice(sample audio.Sample, placement audio.Placement) audio.Voice {
	if d == nil || d.newPlayer == nil {
		return nil
	}
	buf := audio.Stereo(sample, placement, audio.DefaultSettings)
	if len(buf) == 0 {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pruneLocked()
	player := d.newPlayer(buf)
	if player == nil {
		return nil
	}
	player.SetVolume(d.gain())
	player.Play()
	voice := &deviceVoice{device: d, player: player}
	if d.voices == nil {
		d.voices = make(map[*deviceVoice]struct{})
	}
	d.voices[voice] = struct{}{}
	return voice
}

func (d *device) pruneLocked() {
	for voice := range d.voices {
		if voice.player == nil || !voice.player.IsPlaying() {
			voice.stopLocked()
		}
	}
}

type deviceVoice struct {
	device *device
	player soundVoicePlayer
}

func (v *deviceVoice) Playing() bool {
	v.device.mu.Lock()
	defer v.device.mu.Unlock()
	return v.player != nil && v.player.IsPlaying()
}

func (v *deviceVoice) Stop() {
	v.device.mu.Lock()
	defer v.device.mu.Unlock()
	v.stopLocked()
}

func (v *deviceVoice) stopLocked() {
	if v.player != nil {
		_ = v.player.Close()
		v.player = nil
	}
	delete(v.device.voices, v)
}

// SoundDeviceState reads actual retained player gains for executable witnesses.
// It never creates a player, changes playback or estimates an audible result.
func SoundDeviceState(player audio.Player) (audio.Settings, []float64, bool) {
	if p, ok := player.(*deliveryPlayer); ok && p != nil {
		return sharedDeviceState(p.scope.shared, p.group)
	}
	d, ok := player.(*device)
	if !ok || d == nil {
		return audio.Settings{}, nil, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var gains []float64
	for voice := range d.voices {
		if voice.player != nil && voice.player.IsPlaying() {
			gains = append(gains, voice.player.Volume())
		}
	}
	return d.st, gains, true
}

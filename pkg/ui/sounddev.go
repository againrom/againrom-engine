package ui

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"againrom/pkg/audio"
	"againrom/pkg/ui/soundoutput"
)

// The sound library permits one device per process. All independently adjustable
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

// readingDeviceSelected reports whether the process reads its players with
// the reading device: only a test process that plays silently. A shipped
// program is never a test process and always opens the sound device.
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
		// The library may play into nothing on a system without a device and
		// say no word of it.
		out := newGuardedOutput(audio.DeviceRate, soundoutput.Present)
		if !out.present() {
			out.lose(time.Now(), errNoSoundDevice)
		}
		audioContext = out
		soundOutput.Store(out)
		if gameLoopRuns.Load() {
			out.start()
		}
	})
	if audioContextErr != nil {
		return nil, audioContextErr
	}
	if audioContext == nil {
		return nil, fmt.Errorf("audio: opening the device returned no context")
	}
	return audioContext, nil
}

// errNoSoundDevice is a system that lists no output device.
var errNoSoundDevice = errors.New("audio: the system has no output device")

// SoundFault is why this process has no sound output, nil when it has one. A
// listed device that does not open is reported later (tellSoundLoss).
func SoundFault() error {
	ctx, err := openAudioContext()
	if out, ok := ctx.(*guardedOutput); ok && out.gone.Load() && !out.opened.Load() {
		return errNoSoundDevice
	}
	return err
}

// SoundDeviceState reads actual retained player gains for executable witnesses.
// It never creates a player, changes playback or estimates an audible result.
func SoundDeviceState(player audio.Player) (audio.Settings, []float64, bool) {
	if p, ok := player.(*deliveryPlayer); ok && p != nil {
		return sharedDeviceState(p.scope.shared, p.group)
	}
	return audio.Settings{}, nil, false
}

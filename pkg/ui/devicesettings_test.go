package ui

import (
	"io"
	"sync"
	"testing"
	"time"

	"againrom/internal/devicefake"
	"againrom/pkg/audio"
)

// settingsStream is the one device fake with the two stream methods it lacks.
type settingsStream struct{ *devicefake.Player }

func (s settingsStream) PauseAndStopReading()        { s.Pause() }
func (s settingsStream) SetBufferSize(time.Duration) {}

// settingsOutput is a fake process-wide output that keeps every stream it opens.
type settingsOutput struct {
	mu      sync.Mutex
	streams []settingsStream
}

func (o *settingsOutput) open() settingsStream {
	o.mu.Lock()
	defer o.mu.Unlock()
	s := settingsStream{&devicefake.Player{}}
	o.streams = append(o.streams, s)
	return s
}

func (o *settingsOutput) NewPlayer(io.Reader) (deviceStream, error) { return o.open(), nil }
func (o *settingsOutput) NewPlayerFromBytes([]byte) deviceStream    { return o.open() }

// Every device, the delivery groups included, hands each stream it retains the
// gain musicVolume gives the settings SetSettings last stored.
func TestEveryDeviceRetunesItsStreamsToTheSettingsGain(t *testing.T) {
	_, _ = openAudioContext()
	out := &settingsOutput{}
	savedContext, savedErr, savedLevel := audioContext, audioContextErr, deviceOutputLevel
	audioContext, audioContextErr, deviceOutputLevel = out, nil, 1
	t.Cleanup(func() { audioContext, audioContextErr, deviceOutputLevel = savedContext, savedErr, savedLevel })

	quiet := audio.Settings{Master: audio.MasterUnit / 4}
	louder := audio.Settings{Master: audio.MasterUnit / 2}
	sample := audio.Sample{Rate: audio.DeviceRate, PCM: make([]int16, audio.DeviceRate)}
	centre := audio.Placement{Left: audio.GainUnit, Right: audio.GainUnit}

	sound, err := OpenAudio(quiet)
	if err != nil {
		t.Fatal(err)
	}
	sound.(*device).StartVoice(sample, centre)
	music, _ := OpenMusic(quiet)
	music.Start(audio.Track{Rate: audio.DeviceRate, StereoPCM: make([]byte, 4*len(sample.PCM))})
	ambient, _ := OpenAmbient(quiet)
	ambient.StartLoop(AmbientRiver, sample, centre)
	cutscene, _ := OpenCutsceneAudio(quiet)
	cutscene.Start(audio.DeviceRate, 2)
	<-cutscene.(*cutsceneAudioDevice).s.played
	shared, err := OpenSharedAudio(quiet, quiet)
	if err != nil {
		t.Fatal(err)
	}
	defer shared.Service.Close()
	scope := shared.NewScope()
	for _, group := range []audio.Channel{audio.EffectsChannel, audio.SpeechChannel} {
		if audio.Dispatch(scope.Player(group), sample, audio.FixedRequest("fixed", "object", group, 128, true, centre)) == nil {
			t.Fatalf("group %v refused the request", group)
		}
	}

	check := func(when string, st audio.Settings) {
		t.Helper()
		out.mu.Lock()
		defer out.mu.Unlock()
		if len(out.streams) != 6 {
			t.Fatalf("%s: %d streams, want 6", when, len(out.streams))
		}
		for i, s := range out.streams {
			if got := s.Volume(); got != musicVolume(st) {
				t.Errorf("%s: stream %d gain = %v, want %v", when, i, got, musicVolume(st))
			}
		}
	}
	check("opened", quiet)
	for _, d := range []any{sound, music, ambient, cutscene, scope.Player(audio.EffectsChannel), scope.Player(audio.SpeechChannel)} {
		d.(interface{ SetSettings(audio.Settings) }).SetSettings(louder)
	}
	check("after SetSettings", louder)
	for _, d := range []any{music, ambient, cutscene} {
		if st, _, ok := AudioDeviceState(d); !ok || st != louder {
			t.Errorf("AudioDeviceState(%T) settings = %+v, want %+v", d, st, louder)
		}
	}
	cutscene.Stop()
	scope.Destroy()
}

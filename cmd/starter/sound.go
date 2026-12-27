package main

import (
	"bytes"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"againrom/pkg/audio"
	"againrom/pkg/installpath"
	"againrom/pkg/launch"
	"againrom/pkg/ui/sounddevice"
	"againrom/pkg/vfs"
)

// The click of an install is the sound of its screens' OK button, one name in
// both games.
const (
	clickArchive = "sfx.res"
	clickMember  = "sfx/click_ok.wav"
)

// clickLate is how long after a press its click may still begin: one that
// waited longer for the device is not played.
const clickLate = 300 * time.Millisecond

// soundOf is the volume of the starter's click, 0 for silence, and the folder
// whose click it is.
func (a *app) soundOf() (root string, volume int) {
	if a.s.Sound == launch.SoundOff {
		return "", 0
	}
	root, _ = a.selectedRoot()
	volume, err := strconv.Atoi(strings.TrimSpace(a.s.Volume))
	if err != nil {
		volume = launch.MaxVolume
	}
	return root, max(0, min(volume, launch.MaxVolume))
}

// sound is the click of a press.
func (a *app) sound() {
	if root, volume := a.soundOf(); volume > 0 && a.deps.click != nil {
		a.deps.click(root, volume, true)
	}
}

// warmSound opens the device and reads the click before the first press.
func (a *app) warmSound() {
	if root, volume := a.soundOf(); volume > 0 && a.deps.click != nil {
		a.deps.click(root, volume, false)
	}
}

// clickAsk is one call of the click: read it, and play it when play is set.
type clickAsk struct {
	root   string
	volume int
	play   bool
	at     time.Time
}

// newClicker is the click of the window: the device is opened and the install
// read beside it, and a call never waits. A failed device is silence.
func newClicker() func(root string, volume int, play bool) {
	asks := make(chan clickAsk, 4)
	var once sync.Once
	return func(root string, volume int, play bool) {
		once.Do(func() { go clicks(asks) })
		select {
		case asks <- clickAsk{root, volume, play, time.Now()}:
		default:
		}
	}
}

// clicks serves the asks with the one device.
func clicks(asks <-chan clickAsk) {
	device, err := sounddevice.Open()
	if err != nil || device.Context == nil {
		for range asks {
		}
		return
	}
	var (
		root   string
		sample audio.Sample
		last   interface{ Pause() }
	)
	for ask := range asks {
		if sample.PCM == nil || ask.root != root {
			root, sample = ask.root, clickOf(ask.root)
		}
		if !ask.play || time.Since(ask.at) > clickLate || device.Err() != nil {
			continue
		}
		pcm := audio.Stereo(sample, audio.Placement{Left: audio.GainUnit, Right: audio.GainUnit}, audio.Settings{Master: ask.volume})
		if pcm == nil {
			continue
		}
		if last != nil {
			last.Pause()
		}
		player := device.NewPlayer(bytes.NewReader(pcm))
		player.Play()
		last = player
	}
}

// clickOf is the click of the install at root, else the starter's own.
func clickOf(root string) audio.Sample {
	if s, ok := installClick(root); ok {
		return s
	}
	return ownClick()
}

func installClick(root string) (audio.Sample, bool) {
	if root == "" {
		return audio.Sample{}, false
	}
	path, err := installpath.New(root).Path(clickArchive)
	if err != nil {
		return audio.Sample{}, false
	}
	src, err := vfs.OpenFileBacked([]string{path}, nil)
	if err != nil {
		return audio.Sample{}, false
	}
	raw, err := src.ReadFile(clickMember)
	if err != nil {
		return audio.Sample{}, false
	}
	s, err := audio.DecodeWAV(raw, audio.DeviceRate)
	return s, err == nil && len(s.PCM) > 0
}

// ownClick is a short soft click the starter makes itself: two tones that die
// away in a thirtieth of a second.
func ownClick() audio.Sample {
	const length = audio.DeviceRate / 30
	pcm := make([]int16, length)
	for i := range pcm {
		t := float64(i) / audio.DeviceRate
		// Half a millisecond to come in, so it does not crack.
		in := min(t/0.0005, 1)
		tone := math.Sin(2*math.Pi*1500*t) + 0.5*math.Sin(2*math.Pi*620*t)
		pcm[i] = int16(6000 * in * math.Exp(-t/0.006) * tone)
	}
	return audio.Sample{Rate: audio.DeviceRate, PCM: pcm}
}

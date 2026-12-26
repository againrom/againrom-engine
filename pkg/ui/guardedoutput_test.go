package ui

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"time"

	"againrom/internal/devicefake"
	"againrom/pkg/audio"
)

// lossyDevice is a sound device that hands out players and can fail for good.
type lossyDevice struct {
	err       error
	suspended bool
	players   []*lossyPlayer
}

func (d *lossyDevice) NewPlayer(src io.Reader) soundPlayer {
	p := &lossyPlayer{devicefake.Player{Reader: src.(io.ReadSeeker)}}
	d.players = append(d.players, p)
	return p
}
func (d *lossyDevice) Suspend() error { d.suspended = true; return nil }
func (d *lossyDevice) Resume() error  { d.suspended = false; return nil }
func (d *lossyDevice) Err() error     { return d.err }

// lossyPlayer reads nothing by itself, as the player of a device that is gone,
// and seeks in bytes, as the library does.
type lossyPlayer struct{ devicefake.Player }

func (p *lossyPlayer) PauseAndStopReading() { p.Pause() }
func (p *lossyPlayer) SetBufferSize(int)    {}
func (p *lossyPlayer) BufferedSize() int    { return 0 }
func (p *lossyPlayer) Seek(offset int64, whence int) (int64, error) {
	return p.Reader.Seek(offset, whence)
}

func TestSoundDeviceAppearsAfterStartup(t *testing.T) {
	there := false
	o := newGuardedOutput(audio.DeviceRate, func() bool { return there })
	device := &lossyDevice{}
	opens := 0
	o.open = func() (soundDevice, error) {
		opens++
		return device, nil
	}
	now := time.Now()
	o.watch(now)
	stream := o.NewPlayerFromBytes(make([]byte, audio.DeviceRate*4*10))
	defer stream.PauseAndStopReading()
	stream.SetVolume(0.25)
	stream.Play()
	now = now.Add(soundLossWait + soundLookEvery)
	o.watch(now)
	if lost, opened := o.lost(now); !lost || opened || opens != 0 || !stream.IsPlaying() {
		t.Fatal("no output at startup must leave the stream running and the device unopened")
	}
	there = true
	o.watch(now.Add(soundLookEvery))
	o.watch(now.Add(2 * soundLookEvery))
	if opens != 1 || o.gone.Load() || len(device.players) != 1 || !device.players[0].Playing || device.players[0].Gain != 0.25 {
		t.Fatal("the first device did not take over the playing stream at its current volume")
	}
}

// The sound device goes away while the game runs. The game goes on: a stream
// is heard again when the device is back, ends in silence when it is lost for
// good, and the map says nothing of the loss.
func TestALostSoundDeviceLeavesTheGameRunning(t *testing.T) {
	device, there := &lossyDevice{}, true
	o := newGuardedOutput(audio.DeviceRate, func() bool { return there })
	o.arrive(device)
	saved := soundOutput.Swap(o)
	t.Cleanup(func() { soundOutput.Store(saved) })

	s := o.NewPlayerFromBytes(make([]byte, audio.DeviceRate/50*4))
	s.SetVolume(0.5)
	s.Play()
	now := time.Now()
	o.watch(now)
	if len(device.players) != 1 || !device.players[0].Playing || !s.IsPlaying() {
		t.Fatal("the stream does not play on the device")
	}

	// A long stream goes on where it stands: silent, then on the device again.
	long := o.NewPlayerFromBytes(make([]byte, audio.DeviceRate*60*4))
	long.SetVolume(0.5)
	long.Play()
	there = false
	now = now.Add(soundLookEvery)
	o.watch(now)
	if !device.suspended || device.players[1].Playing || !long.IsPlaying() {
		t.Fatalf("no device: suspended %v, on the device %v, playing %v", device.suspended, device.players[1].Playing, long.IsPlaying())
	}
	deadline := time.Now().Add(5 * time.Second)
	for s.IsPlaying() && time.Now().Before(deadline) {
		time.Sleep(readingTick)
	}
	if s.IsPlaying() || long.Position() <= 0 {
		t.Fatalf("the silent streams stand still: playing %v, position %v", s.IsPlaying(), long.Position())
	}
	there = true
	now = now.Add(soundLookEvery)
	o.watch(now)
	heard := 0
	for _, p := range device.players[2:] {
		if p.Playing && p.Gain == 0.5 {
			heard++
		}
	}
	if device.suspended || heard != 1 || !long.IsPlaying() {
		t.Fatalf("the device came back: suspended %v, %d streams heard, want the long one", device.suspended, heard)
	}

	a, seam := noticeApp(t)
	device.err = errors.New("no device")
	o.watch(now)
	a.step(appInput{}, now)
	if _, _, open := seam.v.NoticeState(); open {
		t.Error("a short silence was told at once")
	}
	now = now.Add(soundLossWait)
	o.watch(now)
	ticks := seam.ticks
	for range 3 {
		a.step(appInput{}, now)
	}
	if text, _, open := seam.v.NoticeState(); open {
		t.Errorf("the loss is told: %q", text)
	}
	if seam.ticks <= ticks || !long.IsPlaying() {
		t.Errorf("after the loss: ticks %d after %d, stream playing %v", seam.ticks, ticks, long.IsPlaying())
	}
	// A film's stream cannot go back and plays on all the same.
	film, _ := o.NewPlayer(io.MultiReader(bytes.NewReader(make([]byte, 4096))))
	film.Play()
	if !film.IsPlaying() {
		t.Error("a stream begun in the silence does not run")
	}
}

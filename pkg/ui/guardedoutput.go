package ui

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/oto/v3"

	"againrom/pkg/audio"
)

// soundDevice is the sound library's device: the part guardedOutput drives.
type soundDevice interface {
	NewPlayer(io.Reader) soundPlayer
	Suspend() error
	Resume() error
	Err() error
}

// soundPlayer is one stream of a soundDevice, counted in bytes.
type soundPlayer interface {
	Play()
	Pause()
	PauseAndStopReading()
	IsPlaying() bool
	Volume() float64
	SetVolume(float64)
	SetBufferSize(int)
	BufferedSize() int
	Seek(int64, int) (int64, error)
}

type otoDevice struct{ *oto.Context }

func (d otoDevice) NewPlayer(src io.Reader) soundPlayer { return d.Context.NewPlayer(src) }

const (
	// soundLookEvery is how often the system is asked for its devices.
	soundLookEvery = 250 * time.Millisecond
	// soundLossWait is how long the silence lasts before a device that never
	// opened is reported: a change of the device takes less.
	soundLossWait = 2 * time.Second
	soundFrame    = 4 // bytes of one stereo sample
)

var (
	// soundOutput is the output the program opened, nil before and without one.
	soundOutput atomic.Pointer[guardedOutput]
	// gameLoopRuns is set once a window's loop starts. A program without one
	// opens no device.
	gameLoopRuns atomic.Bool
)

// guardedOutput is the process-wide output over the library's device. The
// library allows one device per process, and an error of it is final. The
// output keeps that error to itself: until the device is open, while the
// system has none, and for good after an error, every stream is read at the
// device rate and not heard, so that sounds, music and films end when they
// would.
type guardedOutput struct {
	present func() bool
	open    func() (soundDevice, error)
	reading *readingDevice
	opening sync.Once
	device  soundDevice // set before silent first falls
	silent  atomic.Bool
	gone    atomic.Bool // silent for want of a device that opened or stayed
	opened  atomic.Bool
	lostAt  atomic.Int64

	mu      sync.Mutex
	playing map[*guardedStream]struct{}

	// The watch's own state.
	dead   bool
	looked time.Time
}

func newGuardedOutput(rate int, present func() bool) *guardedOutput {
	o := &guardedOutput{present: present, open: openSoundDevice, reading: newReadingDevice(rate), playing: make(map[*guardedStream]struct{})}
	o.silent.Store(true)
	return o
}

// startSoundDevice opens the sound device of a program whose window's loop
// starts.
func startSoundDevice() {
	gameLoopRuns.Store(true)
	if o := soundOutput.Load(); o != nil {
		o.start()
	}
}

// start opens the device beside the game, which does not wait for it.
func (o *guardedOutput) start() {
	o.opening.Do(func() {
		go func() {
			for {
				o.watch(time.Now())
				time.Sleep(readingTick)
			}
		}()
	})
}

func openSoundDevice() (soundDevice, error) {
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate: audio.DeviceRate, ChannelCount: 2, Format: oto.FormatSignedInt16LE})
	if err != nil {
		return nil, err
	}
	<-ready
	return otoDevice{ctx}, ctx.Err()
}

// arrive gives the output its open device.
func (o *guardedOutput) arrive(device soundDevice) {
	o.device = device
	o.opened.Store(true)
	o.gone.Store(false)
	o.silent.Store(false)
}

// watch looks after the device and the playing streams. A device that is gone
// is suspended, which keeps the library from giving up on it, and resumed once
// the system has one again.
func (o *guardedOutput) watch(now time.Time) {
	if !o.dead && o.device != nil {
		if err := o.device.Err(); err != nil {
			o.dead = true
			o.lose(now, err)
		}
	}
	if !o.dead && cadence(soundLookEvery).step(&o.looked, now) {
		switch there := o.present(); {
		case !there && !o.gone.Load():
			if o.device != nil {
				_ = o.device.Suspend()
			}
			o.lose(now, errNoSoundDevice)
		case there && o.device == nil:
			device, err := o.open()
			if err != nil {
				o.dead = true
				o.lose(now, err)
			} else {
				o.arrive(device)
			}
		case there && o.silent.Load() && o.device.Resume() == nil:
			o.gone.Store(false)
			o.silent.Store(false)
		}
	}
	o.mu.Lock()
	streams := make([]*guardedStream, 0, len(o.playing))
	for s := range o.playing {
		streams = append(streams, s)
	}
	o.mu.Unlock()
	for _, s := range streams {
		s.step()
	}
}

func (o *guardedOutput) lose(now time.Time, err error) {
	fmt.Fprintln(os.Stderr, "sound: no device, the game goes on in silence:", err)
	if !o.gone.Load() {
		o.lostAt.Store(now.UnixNano())
		o.gone.Store(true)
	}
	o.silent.Store(true)
}

// lost reports a silence long enough to report, and whether the device had
// been open before it.
func (o *guardedOutput) lost(now time.Time) (lost, opened bool) {
	if o == nil || !o.gone.Load() || !cadence(soundLossWait).due(time.Unix(0, o.lostAt.Load()), now) {
		return false, false
	}
	return true, o.opened.Load()
}

// NewPlayer takes a source that stands at its start.
func (o *guardedOutput) NewPlayer(src io.Reader) (deviceStream, error) {
	return &guardedStream{out: o, src: &countedSource{src: src}, volume: 1}, nil
}

func (o *guardedOutput) NewPlayerFromBytes(src []byte) deviceStream {
	s, _ := o.NewPlayer(bytes.NewReader(src))
	return s
}

// countedSource counts the bytes read of a source.
type countedSource struct {
	src io.Reader
	pos atomic.Int64
}

func (c *countedSource) Read(p []byte) (int, error) {
	n, err := c.src.Read(p)
	c.pos.Add(int64(n))
	return n, err
}

func (c *countedSource) Seek(offset int64, whence int) (int64, error) {
	seeker, ok := c.src.(io.Seeker)
	if !ok {
		return 0, errors.New("audio: the source is not seekable")
	}
	pos, err := seeker.Seek(offset, whence)
	if err == nil {
		c.pos.Store(pos)
	}
	return pos, err
}

// guardedStream is one stream of the output. It plays on the device or, in
// the silence, on the reading device, and changes over where it stands. The
// output holds it while it plays: the library drops a player nobody holds.
type guardedStream struct {
	out *guardedOutput
	src *countedSource

	mu     sync.Mutex
	track  *deviceTrack
	unseen *readingStream
	volume float64
	buffer time.Duration
}

// back is the stream's present player, changed over when the output fell
// silent or is heard again since the last call. The caller holds mu.
func (s *guardedStream) back() deviceStream {
	silent := s.out.silent.Load()
	playing, held := false, int64(0)
	switch {
	case s.track != nil:
		if !silent {
			return s.track
		}
		playing = s.track.IsPlaying()
		s.track.PauseAndStopReading()
		held = int64(s.track.BufferedSize())
	case s.unseen != nil:
		if silent {
			return s.unseen
		}
		playing = s.unseen.IsPlaying()
		s.unseen.PauseAndStopReading()
		held = int64(s.unseen.BufferedSize())
	}
	// What the old player had read and not played is read again; a source that
	// cannot go back loses it.
	if held > 0 {
		_, _ = s.src.Seek(s.src.pos.Load()-held, io.SeekStart)
	}
	var next deviceStream
	if silent {
		stream, _ := s.out.reading.NewPlayer(s.src)
		s.track, s.unseen = nil, stream.(*readingStream)
		s.unseen.offset = s.src.pos.Load()
		next = s.unseen
	} else {
		s.unseen, s.track = nil, &deviceTrack{soundPlayer: s.out.device.NewPlayer(s.src), src: s.src,
			rate: s.out.reading.bytesPerSecond, last: time.Now()}
		next = s.track
	}
	if s.buffer > 0 {
		next.SetBufferSize(s.buffer)
	}
	next.SetVolume(s.volume)
	if playing {
		next.Play()
	}
	return next
}

// step keeps a playing stream on its device and its position in time, and lets
// go of one that ended.
func (s *guardedStream) step() {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.back()
	b.Position()
	if !b.IsPlaying() {
		s.hold(false)
	}
}

func (s *guardedStream) hold(playing bool) {
	s.out.mu.Lock()
	defer s.out.mu.Unlock()
	if playing {
		s.out.playing[s] = struct{}{}
	} else {
		delete(s.out.playing, s)
	}
}

func (s *guardedStream) Play() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.back().Play()
	s.hold(true)
}

func (s *guardedStream) Pause() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.back().Pause()
	s.hold(false)
}

func (s *guardedStream) PauseAndStopReading() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.back().PauseAndStopReading()
	s.hold(false)
}

func (s *guardedStream) IsPlaying() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.back().IsPlaying()
}

func (s *guardedStream) Position() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.back().Position()
}

func (s *guardedStream) Seek(at time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.back().Seek(at)
}

func (s *guardedStream) Volume() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.volume
}

func (s *guardedStream) SetVolume(volume float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.volume = volume
	s.back().SetVolume(volume)
}

func (s *guardedStream) SetBufferSize(size time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buffer = size
	s.back().SetBufferSize(size)
}

func (s *guardedStream) BufferedSize() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.back().BufferedSize()
}

// deviceTrack gives a library player's stream in time. The device takes
// samples in blocks, so between two blocks the position goes on by the clock.
// guardedStream's lock covers it.
type deviceTrack struct {
	soundPlayer
	src   *countedSource
	rate  int64 // bytes per second
	at    int64
	since time.Duration
	last  time.Time
}

func (t *deviceTrack) Position() time.Duration {
	now, at := time.Now(), t.src.pos.Load()-int64(t.BufferedSize())
	if at != t.at {
		t.at, t.since = at, 0
	} else if t.IsPlaying() {
		t.since += now.Sub(t.last)
	}
	t.last = now
	return audioPosition(at/soundFrame*soundFrame, t.rate) + t.since
}

// Split whole seconds before multiplying. At 88200 bytes per second,
// the nanosecond product overflows after about 29 hours.
func audioPosition(n, rate int64) time.Duration {
	return time.Duration(n/rate)*time.Second + time.Duration(n%rate)*time.Second/time.Duration(rate)
}

func audioUnits(at time.Duration, rate int64) int64 {
	return int64(at/time.Second)*rate + int64(at%time.Second)*rate/int64(time.Second)
}

func (t *deviceTrack) Play() {
	t.Position()
	t.soundPlayer.Play()
}

func (t *deviceTrack) Pause() {
	t.Position()
	t.soundPlayer.Pause()
}

func (t *deviceTrack) Seek(at time.Duration) error {
	_, err := t.soundPlayer.Seek(t.bytes(at), io.SeekStart)
	t.at, t.since, t.last = t.src.pos.Load(), 0, time.Now()
	return err
}

// SetBufferSize gives the player a buffer of size; the zero is its default.
func (t *deviceTrack) SetBufferSize(size time.Duration) {
	t.soundPlayer.SetBufferSize(int(t.bytes(max(size, 0))))
}

func (t *deviceTrack) bytes(at time.Duration) int64 {
	return audioUnits(at, t.rate) / soundFrame * soundFrame
}

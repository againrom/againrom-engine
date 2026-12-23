package video

import (
	"sync/atomic"
	"time"
)

// SoundClock reports how many bytes of a movie's own audio (in the movie's
// own sample format, before any channel duplication) the output device has
// played. Ok is false while no device session runs for the movie.
type SoundClock interface {
	PlayedBytes() (played int64, ok bool)
}

// soundSource carries the clock from the UI, which owns the output device, to
// the decoder goroutine that paces the frames. Until a clock is attached, and
// whenever the clock reports no session, frames are paced by the timer wait.
type soundSource struct {
	clock atomic.Pointer[SoundClock]
}

func (s *soundSource) set(c SoundClock) {
	if c == nil {
		s.clock.Store(nil)
		return
	}
	s.clock.Store(&c)
}

func (s *soundSource) played() (int64, bool) {
	if s == nil {
		return 0, false
	}
	c := s.clock.Load()
	if c == nil {
		return 0, false
	}
	return (*c).PlayedBytes()
}

// SetSoundClock attaches the sound position that paces this movie's frames
// while its audio plays (VIDEO-081). A nil clock, or a clock with no session,
// leaves the timer wait in charge. A stream not made by StartSmackerDecoder
// ignores it.
func (p *Player) SetSoundClock(c SoundClock) {
	if p == nil || p.sound == nil {
		return
	}
	p.sound.set(c)
}

const (
	// soundSlack is the margin the decoder wait allows between the byte target
	// and the played position (VIDEO-073: ready once target <= position + 8).
	soundSlack = 8
	// soundPoll is how often a sound wait re-reads the position, in 10
	// microsecond units (2 ms).
	soundPoll = 200
)

// soundStallLimit ends sound pacing for the rest of a movie when the played
// position has not moved for this long while a frame waits. The original holds
// without bound (VIDEO-081); this keeps a stopped output device from freezing
// the movie.
var soundStallLimit = 2 * time.Second

// soundPacing derives the byte target a frame waits for.
type soundPacing struct {
	// target(k) = k * bytesPerSecond * interval / 100000, the interval being in
	// units of 10 microseconds.
	bytesPerSecond int64
	interval       int64
	lost           bool
}

func newSoundPacing(info Info, interval uint32) *soundPacing {
	if !info.HasAudio() {
		return nil
	}
	return &soundPacing{
		bytesPerSecond: int64(info.AudioRate) * int64(info.audioFrameBytes()),
		interval:       int64(interval),
	}
}

// target is the played-byte count that frame k waits for: k frame intervals of
// audio, so the frame shown is the one whose audio has just played.
func (s *soundPacing) target(k int) int64 {
	return int64(k) * s.bytesPerSecond * s.interval / 100000
}

// late reports that the sound is half a second or more past frame k's target,
// so the frame's picture is skipped (VIDEO-114).
func (s *soundPacing) late(snd *soundSource, k int) bool {
	if s == nil || s.lost {
		return false
	}
	pos, ok := snd.played()
	return ok && pos >= s.target(k)+s.bytesPerSecond/2
}

// soundFrame is the output device's played position as a frame clock
// (VIDEO-081): frame k waits until the played bytes reach its target within
// soundSlack. A position that does not move for soundStallLimit ends sound
// pacing and the timer clock takes over; a movie with no sound track, no
// attached clock or no device session is on the timer at once.
type soundFrame struct {
	snd      *soundSource
	sp       *soundPacing
	lastPos  int64
	lastMove time.Time
	timer    timerFrame
}

func (s *soundFrame) next(k int) (bool, uint32) {
	if s.sp == nil || s.sp.lost {
		return s.timer.next(k)
	}
	pos, ok := s.snd.played()
	if !ok {
		return s.timer.next(k)
	}
	if pos+soundSlack >= s.sp.target(k) {
		return true, 0
	}
	now := time.Now()
	if pos != s.lastPos {
		s.lastPos, s.lastMove = pos, now
	} else if now.Sub(s.lastMove) >= soundStallLimit {
		s.sp.lost = true
		return s.timer.next(k)
	}
	return false, soundPoll
}

// waitFrameSynced blocks until frame k may be delivered. While a sound clock
// reports a session, the frame waits until the played bytes reach its target;
// otherwise the timer wait paces it. False means the stop signal fired first.
func waitFrameSynced(p *timerPacer, c pacerClock, snd *soundSource, sp *soundPacing, k int) bool {
	timer := timerFrame{p: p, clock: c, sp: sp}
	w := framePacer{
		frame: &soundFrame{snd: snd, sp: sp, lastPos: -1, timer: timer},
		clock: c,
	}
	return w.wait(k)
}

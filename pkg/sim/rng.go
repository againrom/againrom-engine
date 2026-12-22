package sim

import "againrom/pkg/random"

// rng is the world's single pseudo-random source, owned by the world and
// carried whole in its byte form. A seeded stream is SplitMix64 over all eight
// bytes, the engine's own choice (DIV-027); a value pinned for it is a pin on
// engine code. An original stream is the original's CRT rand() recurrence
// (AI-RAND-058) over the low four bytes, drawn through the original's range
// wrapper (MAGIC-284). Both generators live in pkg/random.
type rng struct {
	state uint64
	// original runs the stream on the original's MSVC recurrence over the low
	// 32 bits of state, with the original's range wrapper as uniform.
	original bool
	// scripted, when set, answers every bounded draw in place of the stream.
	// Only tests set it, to state a rule's draws call by call; no byte form or
	// digest carries it.
	scripted drawScript
}

// drawScript answers one bounded draw of width n, a value in [0, n].
type drawScript interface{ draw(n int32) int32 }

// RandomState returns the complete current native generator state without
// consuming a draw. It is not the original engine's RNG or a SAV field.
func (w *World) RandomState() uint64 { return w.rng.state }

// RandomMode answers which generator the world's stream runs on.
func (w *World) RandomMode() random.Mode {
	if w.rng.original {
		return random.Original
	}
	return random.Seeded
}

// SetRandom installs a stream in mode at state. An original stream keeps the
// low 32 bits.
func (w *World) SetRandom(mode random.Mode, state uint64) {
	w.rng.original = mode == random.Original
	if w.rng.original {
		state = uint64(uint32(state))
	}
	w.rng.state = state
}

// OriginalRand is one raw rand() draw of an original stream, 0..32767. A
// seeded stream answers the top 15 bits of one draw.
func (w *World) OriginalRand() int32 { return w.rng.raw() }

// raw is one draw of 0..32767: the original's rand() on an original stream,
// the top 15 bits of one draw on a seeded stream.
func (r *rng) raw() int32 {
	if !r.original {
		return int32(r.next() >> 49)
	}
	m := random.MSVC{State: uint32(r.state)}
	v := m.Rand()
	r.state = uint64(m.State)
	return v
}

// aiRange is the AI module's range idiom, n*rand()/AImgr[0] with AImgr[0] =
// 0x8000 (AI-RANGE-102, MAGIC-285): one raw draw whatever n is, answered in
// [0, n). Every AI family site draws through it in both modes; only the raw
// draw's source differs. n stays at or below 0x10000, where the original's
// 32-bit product cannot wrap.
func (r *rng) aiRange(n int32) int32 { return int32(int64(r.raw()) * int64(n) / 0x8000) }

// next advances a seeded stream and returns its next 64-bit value.
func (r *rng) next() uint64 {
	g := random.SplitMix64{State: r.state}
	v := g.Next()
	r.state = g.State
	return v
}

// uniform returns a value in [0, n], both ends included, and is the ONE place a
// bounded draw is taken: the original's range helper over one 15-bit output,
// output*(n+1) >> 15 (MAGIC-284, R2-ENGINE-1150). An original stream draws
// nothing at n = 0. A seeded stream always draws, whatever n is, so the draw
// count never follows a value.
func (r *rng) uniform(n int32) int32 {
	if r.scripted != nil {
		return r.scripted.draw(n)
	}
	if r.original {
		m := random.MSVC{State: uint32(r.state)}
		v := m.Range(n)
		r.state = uint64(m.State)
		return v
	}
	raw := r.raw()
	if n == 0 {
		return 0
	}
	return random.RangeOf(raw, n)
}

// uniform is the World's bounded draw.
func (w *World) uniform(n int32) int32 { return w.rng.uniform(n) }

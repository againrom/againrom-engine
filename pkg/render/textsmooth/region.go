package textsmooth

import (
	"encoding/binary"
	"image"
	"image/color"
	"unsafe"

	"againrom/pkg/render/text"
)

// Settled is a frame's calls with the outcome and hash of each.
type Settled struct {
	Calls  []text.DrawCall
	Out    []Outcome
	Hashes []uint64
}

// Judge settles calls against frame as Settle does, leaving frame as it is.
func Judge(frame *image.RGBA, calls []text.DrawCall) (Settled, []text.DrawCall) {
	out, _ := Explain(calls, frame.Bounds(), cellsOf(frame))
	s := Settled{Calls: calls, Out: out}
	return s, s.Kept()
}

func cellsOf(frame *image.RGBA) Oracle {
	return Oracle{Cell: func(x, y int, want color.RGBA) Verdict {
		if frame.RGBAAt(x, y) == want {
			return Matches
		}
		return Differs
	}}
}

// Kept is the calls the overlay redraws, in call order.
func (s Settled) Kept() []text.DrawCall {
	kept := make([]text.DrawCall, 0, len(s.Out))
	for _, o := range s.Out {
		if o.Fate == Kept {
			kept = append(kept, o.Call)
		}
	}
	return kept
}

// Extent is the rectangle of the frame a call can have painted: its glyph's
// cells inside its clip. It is empty for a call that paints nothing.
func Extent(c text.DrawCall) image.Rectangle {
	g := c.Glyph
	if g == nil || g.Width <= 0 || len(g.Pixels) == 0 {
		return image.Rectangle{}
	}
	k := c.Times()
	r := image.Rect(c.X, c.Y, c.X+g.Width*k, c.Y+len(g.Pixels)/g.Width*k)
	if !c.Clip.Empty() {
		r = r.Intersect(c.Clip)
	}
	return r
}

// Hashes is a hash of each call over every field that settles or draws it.
func Hashes(calls []text.DrawCall) []uint64 {
	out := make([]uint64, len(calls))
	for i := range calls {
		out[i] = hashCall(&calls[i])
	}
	return out
}

const (
	hashSeed  = 14695981039346656037
	hashPrime = 1099511628211
)

func mix(h, v uint64) uint64 { return (h ^ v) * hashPrime }

func mixColours(h uint64, cs []color.RGBA) uint64 {
	h = mix(h, uint64(len(cs)))
	if len(cs) == 0 {
		return h
	}
	b := unsafe.Slice((*byte)(unsafe.Pointer(&cs[0])), len(cs)*int(unsafe.Sizeof(cs[0])))
	for len(b) >= 8 {
		h = mix(h, binary.LittleEndian.Uint64(b))
		b = b[8:]
	}
	for _, v := range b {
		h = mix(h, uint64(v))
	}
	return h
}

func hashCall(c *text.DrawCall) uint64 {
	h := uint64(hashSeed)
	var g uint64
	if c.Glyph != nil {
		g = uint64(uintptr(unsafe.Pointer(c.Glyph)))
	}
	h = mix(h, g)
	h = mix(h, uint64(int64(c.X)))
	h = mix(h, uint64(int64(c.Y)))
	h = mix(h, uint64(c.Color.R)|uint64(c.Color.G)<<8|uint64(c.Color.B)<<16|uint64(c.Color.A)<<24)
	h = mix(h, uint64(c.Tint.R)|uint64(c.Tint.G)<<8|uint64(c.Tint.B)<<16|uint64(c.Tint.A)<<24)
	var flags uint64
	if c.Flat {
		flags |= 1
	}
	if c.Erased {
		flags |= 2
	}
	if c.SourceOver {
		flags |= 4
	}
	h = mix(h, flags|uint64(c.Times())<<8)
	h = mix(h, uint64(int64(c.Clip.Min.X))<<32|uint64(uint32(int32(c.Clip.Min.Y))))
	h = mix(h, uint64(int64(c.Clip.Max.X))<<32|uint64(uint32(int32(c.Clip.Max.Y))))
	h = mixColours(h, c.Under)
	h = mixColours(h, c.RasterColors)
	h = mix(h, uint64(len(c.Mask)))
	for i, m := range c.Mask {
		if m {
			h = mix(h, uint64(i)+1)
		}
	}
	return h
}

// Grow answers the region in which calls settle differently from was.Calls,
// given region, the pixels known to differ: it adds the extent of each call
// and cover in one list only, then of each call straddling the region. It answers
// false when the calls outside differ, so the frame is settled whole.
func Grow(was Settled, calls []text.DrawCall, region image.Rectangle) (image.Rectangle, []uint64, bool) {
	hashes := Hashes(calls)
	region, ok := GrowHashed(was, calls, hashes, region)
	return region, hashes, ok
}

// Whole is region grown until no call's glyph crosses its edge, so the calls
// that reach into it can be drawn again there without touching a cell outside.
func Whole(calls []text.DrawCall, region image.Rectangle) image.Rectangle {
	for grown := true; grown; {
		grown = false
		for i := range calls {
			if e := Extent(calls[i]); !e.Empty() && e.Overlaps(region) && !e.In(region) {
				region, grown = region.Union(e), true
			}
		}
	}
	return region
}

// changed is what a call in one list only can settle differently: its extent,
// or all a cover covers and the glyphs beside it.
func changed(c text.DrawCall) image.Rectangle {
	if c.Covers() {
		return c.Clip.Inset(-1)
	}
	return Extent(c)
}

// GrowHashed is Grow for calls whose Hashes are known.
func GrowHashed(was Settled, calls []text.DrawCall, hashes []uint64, region image.Rectangle) (image.Rectangle, bool) {
	if len(was.Hashes) != len(was.Calls) {
		return region, false
	}
	count := make(map[uint64]int, len(calls))
	for _, h := range was.Hashes {
		count[h]++
	}
	for _, h := range hashes {
		count[h]--
	}
	add := func(r image.Rectangle) {
		if !r.Empty() {
			region = region.Union(r)
		}
	}
	for i, h := range was.Hashes {
		if count[h] > 0 {
			count[h]--
			add(changed(was.Calls[i]))
		}
	}
	for i, h := range hashes {
		if count[h] < 0 {
			count[h]++
			add(changed(calls[i]))
		}
	}
	for grown := true; grown; {
		grown = false
		for i := range calls {
			if e := Extent(calls[i]); !e.Empty() && e.Overlaps(region) && !e.In(region) {
				region, grown = region.Union(e), true
			}
		}
		for i := range was.Calls {
			if e := Extent(was.Calls[i]); !e.Empty() && e.Overlaps(region) && !e.In(region) {
				region, grown = region.Union(e), true
			}
		}
	}
	// A call with no extent paints nothing and no position places it, so it
	// is never matched by order: a view redrawn alone may clip a different
	// number of them.
	outside := func(c text.DrawCall) bool {
		e := Extent(c)
		return !e.Empty() && !e.Overlaps(region)
	}
	i, j := 0, 0
	for {
		for i < len(was.Calls) && !outside(was.Calls[i]) {
			i++
		}
		for j < len(calls) && !outside(calls[j]) {
			j++
		}
		if i == len(was.Calls) || j == len(calls) {
			return region, i == len(was.Calls) && j == len(calls)
		}
		if was.Hashes[i] != hashes[j] {
			return region, false
		}
		i, j = i+1, j+1
	}
}

// Resettle settles calls against frame inside region, which Grow answered;
// a call outside keeps its outcome. It answers the kept calls inside.
func Resettle(was Settled, calls []text.DrawCall, hashes []uint64, frame *image.RGBA, region image.Rectangle) (Settled, []text.DrawCall) {
	inside := func(c text.DrawCall) bool {
		e := Extent(c)
		return e.Empty() || e.Overlaps(region)
	}
	var sub []text.DrawCall
	for _, c := range calls {
		if inside(c) {
			sub = append(sub, c)
		}
	}
	subOut, _ := Explain(sub, region, cellsOf(frame))
	out := make([]Outcome, len(calls))
	var within []text.DrawCall
	i, k := 0, 0
	for j, c := range calls {
		if inside(c) {
			out[j] = subOut[k]
			if out[j].Fate == Kept {
				within = append(within, out[j].Call)
			}
			k++
			continue
		}
		for inside(was.Calls[i]) {
			i++
		}
		out[j] = was.Out[i]
		i++
	}
	return Settled{Calls: calls, Out: out, Hashes: hashes}, within
}

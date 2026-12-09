package mapedit

import "math/bits"

// FillMode names how a tile stroke chooses the word of a cell whose four
// corners all show the painted class: the centre of the brush. The words that
// join the painted class to its neighbours (edges, corners, tips) are chosen
// by the stroke's transition rules and ignore the fill.
type FillMode uint8

const (
	FillPattern FillMode = iota // the cell's position picks among the class's look-alike words
	FillVariant                 // every centre cell takes one look-alike word, Fill.Variant
	FillRandom                  // each centre cell takes a look-alike word Fill.Draw picks
)

// Fill is the centre fill of a tile stroke. Variant indexes Variants(class)
// and is clamped to it. Draw is the random source of FillRandom: it answers a
// number in 0..n-1. The caller owns the source and makes a fresh one for each
// stroke, so one source gives one interior; a random fill without a source is
// the pattern. Pool bit i lets FillRandom draw word i; a Pool that marks none
// of the words draws from all of them.
type Fill struct {
	Mode    FillMode
	Variant int
	Draw    func(n int) int
	Pool    uint64
}

// drawn is the index of the word a random fill picks among n: one draw over
// the words Pool marks, or over all n when it marks none.
func (f Fill) drawn(n int) int {
	marked := f.Pool
	if n < 64 {
		marked &= 1<<n - 1
	}
	k := bits.OnesCount64(marked)
	if k == 0 {
		return max(0, min(f.Draw(n), n-1))
	}
	for d := max(0, min(f.Draw(k), k-1)); d > 0; d-- {
		marked &= marked - 1
	}
	return bits.TrailingZeros64(marked)
}

// Variants lists the look-alike words a pure cell of class c can show, in the
// order the editor numbers them; nil for a class with none. A blending mod
// group's class (GroupClass) shows its strip's primary words, in the water
// layout for a water group of blends.
func Variants(c uint8, blends ...GroupBlend) []uint16 {
	r, err := ruleOf(blends)
	if err != nil {
		return nil
	}
	group, ws := r.pureWords(c)
	out := make([]uint16, len(ws))
	for i, w := range ws {
		out[i] = compose(group, w)
	}
	return out
}

// fillWord is the word a centre cell of class c takes under fill; ok is
// false for the pattern, which leaves the choice to the stroke's own rules.
func (f *TileFix) fillWord(c uint8) (uint16, bool) {
	return Brush{Value: int(c), Fill: f.Fill, Blends: f.rule.of}.FillWord(0, 0)
}

// FillWord is the one choice of the word a centre cell (x, y) of a tile
// brush takes: from b.Words for a mod group, else from the class's Variants
// (a blending group's brush value reads its group's class). A variant or a
// drawn pick is held inside the list. ok is false when the
// brush has no words, and for a class under the pattern or a random fill
// with no source, which leave the choice to the stroke's own rules; a group
// under those takes the position pattern's word.
func (b Brush) FillWord(x, y int) (uint16, bool) {
	ws := b.Words
	if len(ws) == 0 {
		c := uint8(b.Value)
		if g, ok := BrushGroup(b.Value); ok {
			c = GroupClass(g)
		}
		ws = Variants(c, b.Blends...)
	}
	n := len(ws)
	if n == 0 {
		return 0, false
	}
	switch {
	case b.Fill.Mode == FillVariant:
		return ws[max(0, min(b.Fill.Variant, n-1))], true
	case b.Fill.Mode == FillRandom && b.Fill.Draw != nil:
		return ws[b.Fill.drawn(n)], true
	case len(b.Words) > 0:
		return ws[patternIndex(n, x, y)], true
	}
	return 0, false
}

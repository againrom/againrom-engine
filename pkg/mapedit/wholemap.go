package mapedit

import (
	"fmt"

	"againrom/pkg/formats/alm"
)

// The two whole-map commands. Each is one edit over one plane, and each
// takes the caller's random source, Draw answering a number in 0..n-1, so one
// seed on one map gives one result.

// lookalikes lists the words that show what tile word w shows: its strip
// group and the corner state of the corner rule's table, every look-alike of
// that state in table order; nil for a word outside the table, a word of a
// mod group the rule holds no strip of (whose low bits read as an install
// group) or a state with one word.
func (r *cornerRule) lookalikes(w uint16) []uint16 {
	fg, in, water := wordGroup(w)
	g := fg
	if water {
		g = w & alm.TileIndexMask >> 6
	}
	f, known := r.groupFamily(fg)
	st, ok := stateOfWord[shapeKey{f.water, in}]
	if !ok || !known {
		return nil
	}
	k := 0
	if f.water {
		k = 1
	}
	ws := stateWords[k][st]
	if len(ws) < 2 {
		return nil
	}
	out := make([]uint16, len(ws))
	for n, x := range ws {
		out[n] = w&^alm.TileIndexMask | compose(g, x)
	}
	return out
}

// draw is one answer of the caller's source, held inside 0..n-1.
func draw(src func(int) int, n int) int { return max(0, min(src(n), n-1)) }

// RandomizeTerrain draws every cell's tile word anew among the words that
// show the same corners in the same strip group, as the original's whole-map
// randomizing does (TERR-248): no cell changes its terrain, so no transition
// moves. Cells are drawn column by column, x outer and y inner, one draw per
// cell that has more than one look-alike; bit 13 and the word's other high
// bits stay. The plane then takes the save normalisation (tileEdit). Units,
// structures, objects and heights are not touched. It reports whether a byte
// changed. A format with a tile classifier draws among the tiles of one class
// and blend instead, inside its band. A cell of a mod group of blends draws
// among its group's words of the same corners, as an install strip's does.
func (e *Editor) RandomizeTerrain(src func(n int) int, blends []GroupBlend) (bool, error) {
	if src == nil {
		return false, fmt.Errorf("mapedit: random terrain needs a random source")
	}
	rule, err := ruleOf(blends)
	if err != nil {
		return false, err
	}
	f := e.locate()
	w, h := e.GridSize()
	span := f.required(alm.TypeTiles)
	old := e.tileWords(span, w*h)
	next := append([]uint16(nil), old...)
	for x := range w {
		for y := range h {
			i := y*w + x
			if ws := e.tileLookalikes(rule, old[i], x, y, w, h); ws != nil {
				next[i] = ws[draw(src, len(ws))]
			}
		}
	}
	ed := e.tileEdit(f, w, old, next, nil)
	if len(ed) == 0 {
		return false, nil
	}
	e.apply(ed)
	return true, nil
}

// RandomizeHeights lays a random relief over the whole height plane as r
// says (the zero value is DefaultRelief): for each r.Cells cells, at least
// once, one height stroke at a drawn cell, with a drawn radius and a drawn
// change up or down, each through the height brush's own rule (heights:
// fall-off, clamp 0..127, row step 31). The draws per stroke are x, y,
// radius, change, sign. The format's edge ring (Band), tiles, objects and
// every record are not touched; r.Noise is noiseHeights and r.Jitter
// jitterHeights instead. It reports whether a byte changed.
func (e *Editor) RandomizeHeights(src func(n int) int, r Relief) (bool, error) {
	if src == nil {
		return false, fmt.Errorf("mapedit: random heights need a random source")
	}
	if r == (Relief{}) {
		r = DefaultRelief()
	}
	if err := r.Check(); err != nil {
		return false, err
	}
	f := e.locate()
	w, h := e.GridSize()
	span := f.required(alm.TypeAltitude)
	old := append([]byte(nil), e.data[span.payloadOff:span.payloadOff+w*h]...)
	if r.Noise {
		return e.applyHeights(span, old, noiseHeights(src, old))
	}
	if r.Jitter {
		return e.applyHeights(span, old, jitterHeights(src, old, w, h))
	}
	band := e.Band(PlaneHeight)
	inside := func(next []byte, to func(byte) byte) {
		for y := band; y < h-band; y++ {
			for x := band; x < w-band; x++ {
				next[y*w+x] = to(next[y*w+x])
			}
		}
	}
	next := append([]byte(nil), old...)
	if r.FromEven {
		inside(next, func(byte) byte { return byte(r.Even) })
	}
	falloff := FalloffCosine
	if r.Step {
		falloff = FalloffNone
	}
	hollow, of := hollowOdds(r.Hollows)
	for range max(1, w*h/r.Cells) {
		c := Cell{X: draw(src, w), Y: draw(src, h)}
		b := Brush{Plane: PlaneHeight, Radius: r.SizeFrom + draw(src, r.SizeTo-r.SizeFrom+1), Falloff: falloff, Band: band}
		b.Value = r.HeightFrom + draw(src, r.HeightTo-r.HeightFrom+1)
		if draw(src, of) < hollow {
			b.Value = -b.Value
		}
		next = b.heights(next, []Cell{c}, w, h)
	}
	if r.Low > 0 || r.High < alm.MaxHeight {
		inside(next, func(v byte) byte { return byte(min(max(int(v), r.Low), r.High)) })
	}
	return e.applyHeights(span, old, next)
}

// applyHeights makes one edit of the height plane's changed bytes.
func (e *Editor) applyHeights(sp span, old, next []byte) (bool, error) {
	ed := byteRuns(sp, old, next)
	if len(ed) == 0 {
		return false, nil
	}
	e.apply(ed)
	return true, nil
}

// jitterEdge is the ring jitterHeights leaves, jitterReach how many cells up
// and down a change bounds the row step.
const (
	jitterEdge  = 8
	jitterReach = 5
)

// jitterHeights is the original editor's whole-map command (ALM-409): column
// by column every height outside the ring takes r/2730 - 6 of a draw r below
// 32768, a result outside 1..126 leaves the cell, and each change bounds the
// row step in its column.
func jitterHeights(src func(n int) int, old []byte, w, h int) []byte {
	next := append([]byte(nil), old...)
	for x := jitterEdge; x < w-jitterEdge; x++ {
		for y := jitterEdge; y < h-jitterEdge; y++ {
			i := y*w + x
			v := int(next[i]) + draw(src, 32768)/2730 - 6
			if v < 1 || v > alm.MaxHeight-1 {
				continue
			}
			next[i] = byte(v)
			for k := i - w; k >= max(0, i-jitterReach*w); k -= w {
				if int(next[k+w])-int(next[k]) > rowStep {
					next[k] = next[k+w] - rowStep
				}
			}
			for k := i + w; k < len(next) && k <= i+jitterReach*w; k += w {
				if int(next[k])-int(next[k-w]) > rowStep {
					next[k] = next[k-w] + rowStep
				}
			}
		}
	}
	return next
}

// noiseHeights steps every height of 7..120, edge ring included, by
// r/2730 - 6 of a draw r below 32768 (R2-ASSET-470).
func noiseHeights(src func(n int) int, old []byte) []byte {
	next := append([]byte(nil), old...)
	for i, v := range old {
		if v >= 7 && v <= 120 {
			next[i] = byte(int(v) + draw(src, 32768)/2730 - 6)
		}
	}
	return next
}

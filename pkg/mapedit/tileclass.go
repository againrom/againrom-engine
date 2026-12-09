package mapedit

import "againrom/pkg/formats/alm"

// tileClassifier is a format's tile classifier as row data: the weight of a
// tile by its corner state, and the class pair of a strip group. A format
// that has one draws the random fill from the tiles that share a class, a
// blend and a closing state, not from the first game's corner table.
type tileClassifier struct {
	// weights are the blend weights 1..5 by the tile's mid bits and low
	// nibble; a low nibble of 14 and above has none.
	weights [4][14]uint8
	// pairs are the class pair of each strip group; a zero pair has none.
	pairs [16][2]uint8
	// A tile whose index under waterMask equals waterRange is of the water
	// range, which closes its cell; waterLow is the first low nibble of that
	// range that has no class.
	waterMask, waterRange, waterLow uint16
	// band is the width of the edge ring the random fill leaves alone.
	band int
	// likes are the tile indexes sharing one key, filled by build.
	likes map[tileLike][]uint16
}

// build fills likes from the tiles of every index.
func (c *tileClassifier) build() *tileClassifier {
	c.likes = map[tileLike][]uint16{}
	for i := range uint16(alm.TileIndexMask + 1) {
		if k, ok := c.like(i); ok {
			c.likes[k] = append(c.likes[k], i)
		}
	}
	return c
}

// tileLike is what a look-alike shares: the class, the two classes and the
// weight that blend the terrain byte, and whether the tile closes its cell.
type tileLike struct {
	class, c0, c1, weight uint8
	closed                bool
}

// like returns the key of tile index i (0..1023) and whether it has one.
func (c *tileClassifier) like(i uint16) (tileLike, bool) {
	low := i & 15
	if i&c.waterMask == c.waterRange {
		if low >= c.waterLow {
			return tileLike{}, false
		}
		class := uint8(9)
		if low == 4 && i>>4&3 == 1 {
			class = 1
		}
		return tileLike{class: class, closed: true}, true
	}
	pair := c.pairs[i>>6&15]
	if low >= 14 || pair == [2]uint8{} {
		return tileLike{}, false
	}
	w := c.weights[i>>4&3][low]
	class := pair[1]
	if w > 2 {
		class = pair[0]
	}
	return tileLike{class: class, c0: pair[0], c1: pair[1], weight: w}, true
}

// words lists the tile indexes that share the key of tile word w, in index
// order; nil for a word with no key or no other tile.
func (c *tileClassifier) words(w uint16) []uint16 {
	k, ok := c.like(w & alm.TileIndexMask)
	if !ok || len(c.likes[k]) < 2 {
		return nil
	}
	out := make([]uint16, len(c.likes[k]))
	for n, i := range c.likes[k] {
		out[n] = w&^alm.TileIndexMask | i
	}
	return out
}

// tileLookalikes are the words the random fill may draw for word tile at cell
// (x, y) of a w by h map on this map's format, a mod group's by the corner
// rule r. A classifier format draws only inside its band, so the edge ring
// keeps its tiles and the first-game save rule that copies the top rows from
// the last cell never runs.
func (e *Editor) tileLookalikes(r *cornerRule, tile uint16, x, y, w, h int) []uint16 {
	c := formatRows[e.format].tiles
	if c == nil {
		return r.lookalikes(tile)
	}
	if x < c.band || y < c.band || x >= w-c.band || y >= h-c.band {
		return nil
	}
	if g, _, _ := wordGroup(tile); g >= firstModGroup {
		return r.lookalikes(tile)
	}
	return c.words(tile)
}

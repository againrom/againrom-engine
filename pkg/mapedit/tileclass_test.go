package mapedit_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"againrom/pkg/mapedit"
)

// classOf is the tile classifier written out from its statement: the class
// of a tile index, whether its cell closes, and its terrain byte under the
// cost vector cost (index 1 to 10 by class).
func classOf(tile uint16, cost [11]int) (class int, closes bool, terrain int, ok bool) {
	weights := [4][14]int{
		{2, 3, 2, 4, 3, 4, 2, 2, 2, 2, 4, 4, 4, 4},
		{3, 5, 3, 3, 1, 3, 2, 4, 2, 2, 4, 2, 4, 4},
		{2, 3, 2, 4, 3, 4, 2, 4, 2, 2, 4, 2, 4, 4},
		{5, 5, 5, 5, 5, 5, 2, 2, 2, 2, 4, 4, 4, 4},
	}
	pairs := map[int][2]int{0: {2, 1}, 1: {5, 1}, 2: {4, 1}, 3: {7, 1}, 4: {6, 1}, 5: {5, 6}, 6: {3, 7}, 7: {8, 6}, 12: {10, 1}}
	t := int(tile & 0x3ff)
	low, sub := t&15, t>>4&3
	if t&0x300 == 0x200 {
		if low >= 8 {
			return 0, true, 0, false
		}
		if low == 4 && sub == 1 {
			return 1, true, 8, true
		}
		return 9, true, 8, true
	}
	pair, has := pairs[t>>6&15]
	if low >= 14 || !has {
		return 0, false, 0, false
	}
	w := weights[sub][low]
	c0, c1 := pair[0], pair[1]
	class = c1
	if w > 2 {
		class = c0
	}
	switch w {
	case 1:
		terrain = cost[c1]
	case 2:
		terrain = (cost[c0] + 3*cost[c1]) >> 2
	case 3:
		terrain = (cost[c0] + cost[c1]) >> 1
	case 4:
		terrain = (3*cost[c0] + cost[c1]) >> 2
	default:
		terrain = cost[c0]
	}
	return class, class == 8, terrain, true
}

// A second-game map's random terrain draws among tiles of the same class and
// blend: no cell changes class, closing state or terrain byte under any
// cost vector, a tile with no class stays, the edge ring stays, and the map
// changes.
func TestSecondMapRandomTerrainKeepsTheClass(t *testing.T) {
	const side = 24
	raw := secondPlanesMap()
	// The file header, the 660-byte type-0 record and the type-1 header
	// come first.
	const tiles = 20 + 20 + 660 + 20
	for i := range side * side {
		binary.LittleEndian.PutUint16(raw[tiles+2*i:], uint16(i*7%1024)|uint16(i%3)<<13)
	}
	costs := [][11]int{{255, 8, 8, 9, 14, 6, 12, 11, 16, 8, 6}, {255, 1, 2, 4, 8, 16, 32, 64, 3, 5, 7}, {255, 8, 8, 8, 11, 6, 10, 8, 14, 8, 6}}
	moved := 0
	for seed := int64(1); seed <= 3; seed++ {
		e, err := mapedit.New(raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.RandomizeTerrain(source(seed), nil); err != nil {
			t.Fatal(err)
		}
		after := e.Bytes()
		end := tiles + 2*side*side
		if len(after) != len(raw) || !bytes.Equal(raw[end:], after[end:]) {
			t.Fatal("random terrain wrote outside the tile plane")
		}
		for i := range side * side {
			was := binary.LittleEndian.Uint16(raw[tiles+2*i:])
			now := binary.LittleEndian.Uint16(after[tiles+2*i:])
			if was == now {
				continue
			}
			moved++
			x, y := i%side, i/side
			if x < 8 || y < 8 || x >= side-8 || y >= side-8 {
				t.Fatalf("cell %d,%d of the edge ring changed", x, y)
			}
			if was&^0x3ff != now&^0x3ff {
				t.Fatalf("cell %d: high bits %#x became %#x", i, was, now)
			}
			for _, c := range costs {
				c1, k1, b1, ok1 := classOf(was, c)
				c2, k2, b2, ok2 := classOf(now, c)
				if !ok1 || !ok2 || c1 != c2 || k1 != k2 || b1 != b2 {
					t.Fatalf("cell %d: tile %#x (class %d, closes %v, byte %d, %v) became %#x (class %d, closes %v, byte %d, %v)",
						i, was&0x3ff, c1, k1, b1, ok1, now&0x3ff, c2, k2, b2, ok2)
				}
			}
		}
	}
	if moved == 0 {
		t.Fatal("random terrain changed no cell of a second-game map")
	}
}

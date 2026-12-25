package secondshop

import (
	"testing"

	"againrom/pkg/random"
)

// A random sack never holds bare hands, the ring or the amulet, whatever price
// it asks for; the first shield can lie in it (R2-ENGINE-6882).
func TestSackItemStartsAtTheFirstRealRow(t *testing.T) {
	tb := sortTables()
	word := []byte{1 << 1, 0}
	tb.Weapons = fixtureRows{n: 3, params: map[int][]int32{1: equipmentRow(70, 1, 1), 2: equipmentRow(20, 1, 1)},
		raw: map[int][]byte{1: word, 2: word}}
	tb.Armors = fixtureRows{n: 4, params: map[int][]int32{1: equipmentRow(71, 3, 1), 2: equipmentRow(71, 3, 1), 3: equipmentRow(30, 3, 1)},
		raw: map[int][]byte{1: word, 2: word, 3: word}}
	for _, tc := range []struct {
		name               string
		share, asks, price int
	}{{"weapon", 0, 70, 20}, {"armour", 16000, 71, 30}, {"shield", 24000, 50, 50}} {
		g, drawn := &random.MSVC{State: 1}, false
		it, ok := tb.SackItem(int32(tc.asks), int32(tc.asks), func() int {
			if !drawn {
				drawn = true
				return tc.share
			}
			return int(g.Rand())
		})
		if !ok || int(it.Price) != tc.price {
			t.Errorf("%s asked at %d: price %d, %v, want %d", tc.name, tc.asks, it.Price, ok, tc.price)
		}
	}
}

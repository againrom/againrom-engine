package sim

import "testing"

// A ground sack is worth its gold plus the unit price of each stack, so equal
// pieces count once (ITEM-137, R2-ENGINE-7490).
func TestGroundSackValueCountsAStackOnce(t *testing.T) {
	w := mustWorld(t, 7, Bounds{Width: 4, Height: 4}, []Entity{{ID: 1}})
	potion, other := PlainItem(3), PlainItem(5)
	potion.Price, other.Price = 50, 7
	sack := Sack{X: 1, Y: 2, Gold: 4, ItemInstances: []ItemInstance{potion, potion, other, potion}}
	if err := w.ReplaceGroundSacks([]Sack{sack}); err != nil {
		t.Fatal(err)
	}
	if got, ok := w.SackValue(1, 2); !ok || got != 61 {
		t.Fatalf("sack value = %d/%v, want 61", got, ok)
	}
}

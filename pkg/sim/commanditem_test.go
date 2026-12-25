package sim

import "testing"

// Of two equal stacks an order names the one it was given for, wherever that
// one lies by then, and a repeated order does not fall on the other.
func TestAnOrderNamesItsStackBesideAnEqualOne(t *testing.T) {
	potion := ItemInstance{Code: 0xe01, Kind: 3, Price: 10}
	stack := func(id SavedObjectID, count uint32) ItemStack {
		s := StackItem(potion, count)
		s.ObjectID = id
		return s
	}
	many, few := stack(5, 20), stack(6, 2)
	order := DropCarriedStack(1, 1, CellPoint{X: 3, Y: 3}).ForItem(few.Instance())
	w := &World{entities: []Entity{{ID: 1}}}
	for _, c := range []struct {
		name  string
		pack  []ItemStack
		found bool
		place uint16
	}{
		{"both as shown", []ItemStack{many, few}, true, 1},
		{"moved to the front", []ItemStack{few, many}, true, 0},
		{"gone with the first order", []ItemStack{many}, false, 0},
	} {
		w.carried = [][]ItemStack{c.pack}
		got := order
		if found := w.findCommandItem(0, &got); found != c.found || found && got.Spell != c.place {
			t.Errorf("%s: found %v at place %d, want %v at %d", c.name, found, got.Spell, c.found, c.place)
		}
	}
}

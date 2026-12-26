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
	orders := []Command{DropCarriedStack(1, 1, CellPoint{X: 3, Y: 3}), RearrangeCarried(1, 1, 0, true), Equip(1, 1, 1), UsePotion(1, 1)}
	for _, c := range []struct {
		name  string
		pack  []ItemStack
		found bool
		place int
	}{
		{"both as shown", []ItemStack{many, few}, true, 1},
		{"moved to the front", []ItemStack{few, many}, true, 0},
		{"gone with the first order", []ItemStack{many}, false, 0},
	} {
		for _, order := range orders {
			got := order.ForItem(few.Instance())
			if found := got.FindItemIn(c.pack); found != c.found || found && got.ItemPlace() != c.place {
				t.Errorf("%s: kind %d found %v at place %d, want %v at %d", c.name, order.Kind, found, got.ItemPlace(), c.found, c.place)
			}
		}
	}
}

package sim

import (
	"bytes"
	"slices"
	"testing"
)

func TestPackElementsKeepsRunsInTheirFirstCompatibleCell(t *testing.T) {
	a := testPotion(ItemEffect{Kind: 2, Operand: 1})
	a.Price = 10
	free, b := a.Clone(), a.Clone()
	free.Price, b.Price = 0, 20
	items := []ItemInstance{free, free, a, a, b, b, free, free}
	items[1].LoadedWord, items[6].LoadedWord = 17, 29
	for _, second := range []bool{false, true} {
		game := bookFirstGame
		if second {
			game = bookSecondGame
		}
		got := PackElements(items, game)
		if len(got) != 2 || len(got[0]) != 6 || len(got[1]) != 2 {
			t.Fatal("the unstated price joined different prices or split a run")
		}
		flat := slices.Concat(got...)
		for i, want := range []int{0, 1, 2, 3, 6, 7, 4, 5} {
			item := items[want]
			if item.Price == 0 {
				item.Price = 10
			}
			if !SameUnit(flat[i], item, UnitStack) || flat[i].LoadedWord != item.LoadedWord {
				t.Fatalf("unit %d no longer has the state of input %d", i, want)
			}
		}
		got[0][0].Price = 30
		if items[0].Price != 0 {
			t.Fatal("a pack cell aliases its input")
		}
		plain := testPotion()
		plain.Price = 10
		dear := plain.Clone()
		dear.Price = 20
		cells := PackElements([]ItemInstance{PlainItem(plain.Code), plain, plain, dear, dear}, game)
		if len(cells) != 2 || len(cells[0]) != 3 || len(cells[1]) != 2 || cells[0][0].Price != 0 || cells[0][2].Price != 10 || cells[1][1].Price != 20 {
			t.Fatalf("game %v: a bare code joined different prices", game)
		}
	}
}

// The acts that enter a pack, one after another: an equip stores its element's
// place and returns the other hand's item, then the displaced one, there; an
// add goes there and leaves the index; a take-off goes to the first shown
// place and leaves it too; a death adds the second hand, the weapon and the
// worn slots there (UNIT-362, ITEM-256). The index is hashed and saved.
func TestEveryAddEntersThePackAtItsInsertIndex(t *testing.T) {
	const sword, axe, shield, coat = 0x0102, 0x0103, 0x0201, 0x0311
	stock := Stock{ID: 1, Items: []uint16{0x0e01, axe, 0x0e02}}
	stock.Equipped[0], stock.Equipped[1], stock.Equipped[2] = sword, shield, coat
	w := mustStockedWorld(t, 5, []Entity{{ID: 1, X: 4, Y: 4, HP: 9, MaxHP: 9}}, []Stock{stock})
	step := func(name string, index PackIndex, want []uint16, act func()) {
		t.Helper()
		act()
		if got, _ := w.Carried(1); !slices.Equal(got, want) || w.PackIndex(1) != index {
			t.Fatalf("%s: pack %x index %d, want %x index %d", name, got, w.PackIndex(1), want, index)
		}
	}
	add := func(code uint16) func() {
		return func() {
			if !w.addCarried(0, StackItem(PlainItem(code), 1)) {
				t.Fatalf("the pack refuses %x", code)
			}
		}
	}
	order := func(c Command) func() { return func() { Step(w, []Command{c}) } }

	step("a new pack", 0, []uint16{0x0e01, axe, 0x0e02, 0x0e05}, add(0x0e05))
	step("equip", 2, []uint16{0x0e01, sword, shield, 0x0e02, 0x0e05}, order(EquipDisplacing(1, 1, 1, 2)))
	step("add", 2, []uint16{0x0e01, 0x0e03, sword, shield, 0x0e02, 0x0e05}, add(0x0e03))
	step("take off", 2, []uint16{coat, 0x0e01, 0x0e03, sword, shield, 0x0e02, 0x0e05}, order(UnequipAt(1, 3, 0)))
	step("add again", 2, []uint16{coat, 0x0e04, 0x0e01, 0x0e03, sword, shield, 0x0e02, 0x0e05}, add(0x0e04))

	form, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var back World
	if err := back.UnmarshalBinary(form); err != nil {
		t.Fatal(err)
	}
	again, _ := back.MarshalBinary()
	if !bytes.Equal(form, again) || back.Hash() != w.Hash() || back.PackIndex(1) != 2 {
		t.Fatalf("the World's form lost the insert index: %d", back.PackIndex(1))
	}
	if back.entities[0].PackIndex = 0; back.Hash() == w.Hash() {
		t.Fatal("the insert index is not hashed")
	}

	step("shield on", 6, []uint16{coat, 0x0e04, 0x0e01, 0x0e03, sword, 0x0e02, 0x0e05}, order(Equip(1, 5, 2)))
	step("coat on", 1, []uint16{0x0e04, 0x0e01, 0x0e03, sword, 0x0e02, 0x0e05}, order(Equip(1, 0, 3)))
	step("death", 0, nil, order(TerminalKill(1)))
	want := []uint16{coat, axe, shield, 0x0e04, 0x0e01, 0x0e03, sword, 0x0e02, 0x0e05}
	if sacks := w.Sacks(); len(sacks) != 1 || !slices.Equal(sacks[0].Items, want) {
		t.Fatalf("the death sack is %+v, want %x", sacks, want)
	}
}

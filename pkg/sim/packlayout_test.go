package sim

import (
	"bytes"
	"slices"
	"testing"
)

// A death sack adopts the pack's insert index and a later drop enters there;
// the index is hashed, saved and written over the units a record lists. A
// page's layout moves pack elements and leaves those it does not show. Scrolls
// of one ID and two prices are one stack in the second game only.
func TestPlacesHoldInSacksPagesAndStacks(t *testing.T) {
	const sword, axe, shield, coat = 0x0102, 0x0103, 0x0201, 0x0311
	w := mustStockedWorld(t, 5,
		[]Entity{{ID: 1, X: 4, Y: 4, HP: 9, MaxHP: 9}, {ID: 2, X: 7, Y: 7, HP: 9, MaxHP: 9}},
		[]Stock{{ID: 1, Items: []uint16{0x0e01, 0x0e01, axe, sword}}, {ID: 2, Items: []uint16{sword, axe, shield, coat}}})

	w.storeInsertIndex(0, 1)
	Step(w, []Command{TerminalKill(1)})
	sack := func(name string, want []uint16) Sack {
		t.Helper()
		sacks := w.Sacks()
		if len(sacks) != 1 || !slices.Equal(sacks[0].Items, want) || sacks[0].Index != 2 {
			t.Fatalf("%s: %+v, want %x at index 2", name, sacks, want)
		}
		return sacks[0]
	}
	sack("death", []uint16{0x0e01, 0x0e01, axe, sword})
	w.pourSack(4, 4, 0, []ItemInstance{PlainItem(shield), PlainItem(0x0e01)})
	s := sack("drop", []uint16{0x0e01, 0x0e01, 0x0e01, shield, axe, sword})
	if field := w.SackRecordIndex(s); field != 3 || SackUnitIndex(PackIndexOf(field), rawPlainItems(s.Items), w.SpellGame()) != 2 {
		t.Fatalf("a record of single units holds index %d, want 3", field)
	}
	form, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var back World
	if err := back.UnmarshalBinary(form); err != nil {
		t.Fatal(err)
	}
	if again, _ := back.MarshalBinary(); !bytes.Equal(form, again) || back.Sacks()[0].Index != 2 {
		t.Fatal("the World's form lost the sack's insert index")
	}
	if back.sacks[0].Index = 0; back.Hash() == w.Hash() {
		t.Fatal("the sack's insert index is not hashed")
	}

	// The untouched pack of a computer player's unit leaves its sack index 0,
	// a human player's its own.
	for owner, want := range map[uint32]PackIndex{SelfSlot: 0, SelfSlot + 1: PackIndexOf(0)} {
		w.entities[1].Owner = owner
		if got := w.deathSackIndex(1); got != want {
			t.Fatalf("player %d's unit leaves a sack index %d, want %d", owner, got, want)
		}
	}

	// The page shows coat, sword and shield, and hides the axe.
	w.layPack(2, &PackLayout{Elements: []ItemInstance{PlainItem(coat), PlainItem(sword), PlainItem(shield)}, Index: 2})
	if got, _ := w.Carried(2); !slices.Equal(got, []uint16{coat, axe, sword, shield}) || w.PackIndex(2) != 3 {
		t.Fatalf("the page's layout left %x at index %d", got, w.PackIndex(2))
	}

	scroll := ItemInstance{Code: 0x0e06, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: 3}}}
	dear := scroll.Clone()
	dear.Price = 70
	if CanMergeItemValues(scroll, dear, bookFirstGame) || !CanMergeItemValues(scroll, dear, bookSecondGame) {
		t.Fatal("two prices of one scroll: want two stacks in the first game and one in the second")
	}
}

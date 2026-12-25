package sim

import (
	"bytes"
	"testing"
)

// The English Inn raises a worn piece within the piece's own capacity, the
// Russian one within a new item's less its effects, which it stores in the
// piece, and lowers the copy's (R2-ENGINE-3890). The World's byte form carries the capacity.
func TestInnEnchantCountsWithThePiecesOwnCapacity(t *testing.T) {
	w, _, _ := innVisitWorld(t)
	w.innMap.Enchant = InnEnchantData{
		Capacity: func(ItemInstance) int32 { return 1000 },
		Row:      func(uint8) (int32, int32, bool) { return 2, 100, true },
	}
	plain := ItemInstance{Code: 0x1001, Kind: 2, Effects: []ItemEffect{{Kind: 0x14, Operand: 10}}}
	own := func(word uint16) ItemInstance {
		piece := plain.Clone()
		piece.LoadedWord = piece.LoadedWord.WithCapacity(word)
		return piece
	}
	for _, c := range []struct {
		name    string
		worn    ItemInstance
		english bool
		raised  bool
		value   uint32
		word    uint16
		held    bool
	}{
		{"English, a new item's", plain, true, true, 15, 0, false},
		{"English, own 6", own(6), true, true, 13, 6, true},
		{"English, own 1", own(1), true, false, 0, 0, false},
		{"English, own -10", own(0xfff6), true, false, 0, 0, false},
		{"Russian, own 6", own(6), false, true, 15, 970, true},
	} {
		w.build.InnEnchantOvershoot = c.english
		w.equipment[0][0] = c.worn
		piece, _, ok := w.innEnchantCopy(0, 8000000, 51)
		if ok != c.raised {
			t.Errorf("%s: raised %v, want %v", c.name, ok, c.raised)
			continue
		}
		if !ok {
			continue
		}
		if word, _ := w.equipment[0][0].LoadedWord.Capacity(); !c.english && word != 980 {
			t.Errorf("%s: the worn piece holds capacity %d, want the counted 980", c.name, word)
		}
		if word, held := piece.LoadedWord.Capacity(); piece.Effects[0].Operand != c.value || word != c.word || held != c.held {
			t.Errorf("%s: value %d capacity %d held %v, want %d %d %v", c.name, piece.Effects[0].Operand, word, held, c.value, c.word, c.held)
		}
	}

	form := mustWorld(t, 7, Bounds{Width: 8, Height: 8}, []Entity{{ID: 1, X: 2, Y: 2}})
	form.equipment[0][0] = own(0)
	form.equipment[0][0].LoadedWord |= 0x6c0005
	raw, err := form.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var back World
	if err := back.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	again, err := back.MarshalBinary()
	if err != nil || !bytes.Equal(again, raw) || back.equipment[0][0].LoadedWord != form.equipment[0][0].LoadedWord {
		t.Fatalf("the World form holds %x, want %x (%v)", back.equipment[0][0].LoadedWord, form.equipment[0][0].LoadedWord, err)
	}
}

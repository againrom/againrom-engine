package data_test

import (
	"testing"

	"againrom/pkg/data"
)

func TestItemFamilyByClass(t *testing.T) {
	for b := 0; b < 16; b++ {
		want := data.ItemOther
		switch {
		case b == 1:
			want = data.ItemWeapon
		case b == 2:
			want = data.ItemShield
		case b >= 3 && b <= 13: // ITEM-CODE-029
			want = data.ItemArmour
		case b == data.ItemClassCarried:
			want = data.ItemCarried
		}
		if got := data.ComposeItemCode(5, b, 3, 7).Family(); got != want {
			t.Errorf("class %d family %d, want %d", b, got, want)
		}
	}
}
